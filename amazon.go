package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type amazonItem struct {
	ID               string          `json:"id"`
	ListID           string          `json:"listId"`
	Value            string          `json:"value"`
	EncryptedValue   string          `json:"encryptedValue"`
	UpdatedDateTime  int64           `json:"updatedDateTime"`
	CreatedDateTime  int64           `json:"createdDateTime"`
	CategoryValue    string          `json:"categoryValue"`
	CustomerID       string          `json:"customerId"`
	Version          int             `json:"version"`
	Completed        bool            `json:"completed"`
	ItemType         string          `json:"itemType"`
	ListItemMetadata json.RawMessage `json:"listItemMetadata"`
	MergedListID     string          `json:"mergedListId"`
}

type amazonListData struct {
	ListItems []amazonItem `json:"listItems"`
}

// defaultAmazonHeaders mirrors the headers a vanilla Chrome-on-Windows session
// sends. Chosen because that's the single most common desktop fingerprint, so
// it's the least suspicious default. Overridable via config (and overridden
// automatically by CDP extraction or cURL import).
var defaultAmazonHeaders = map[string]string{
	"Accept":                     "application/json",
	"Accept-Language":            "en-GB,en;q=0.9",
	"Cache-Control":              "no-cache",
	"Content-Type":               "application/json",
	"Origin":                     "https://www.amazon.co.uk",
	"Pragma":                     "no-cache",
	"Priority":                   "u=1, i",
	"Sec-Ch-Ua":                  `"Google Chrome";v="131", "Chromium";v="131", "Not_A Brand";v="24"`,
	"Sec-Ch-Ua-Mobile":           "?0",
	"Sec-Ch-Ua-Platform":         `"Windows"`,
	"Sec-Ch-Ua-Platform-Version": `"15.0.0"`,
	"Sec-Fetch-Dest":             "empty",
	"Sec-Fetch-Mode":             "cors",
	"Sec-Fetch-Site":             "same-origin",
	"User-Agent":                 "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
}

// effectiveAmazonHeaders returns defaultAmazonHeaders merged with any
// overrides stored in config. Config values win on conflict.
func (c *Config) effectiveAmazonHeaders() map[string]string {
	merged := make(map[string]string, len(defaultAmazonHeaders))
	for k, v := range defaultAmazonHeaders {
		merged[k] = v
	}
	for k, v := range c.AmazonHeaders {
		merged[k] = v
	}
	return merged
}

// applyAmazonHeaders sets all effective headers on r, plus the Cookie and
// Referer headers which are always derived from config.
func applyAmazonHeaders(r *http.Request, cfg *Config) {
	for k, v := range cfg.effectiveAmazonHeaders() {
		r.Header.Set(k, v)
	}
	r.Header.Set("Referer", cfg.AmazonURL+"/gp/alexa-shopping-list")

	var cookies []string
	for name, value := range cfg.Cookies {
		cookies = append(cookies, name+"="+value)
	}
	r.Header.Set("Cookie", strings.Join(cookies, "; "))
}

var amazonHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func amazonRequest(method, url string, cfg *Config, body *strings.Reader) (*http.Response, error) {
	var req *http.Request
	var err error
	var bodyBytes []byte
	if body != nil {
		bodyBytes, err = io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		req, err = http.NewRequest(method, url, bytes.NewReader(bodyBytes))
	} else {
		req, err = http.NewRequest(method, url, nil)
	}
	if err != nil {
		return nil, err
	}
	applyAmazonHeaders(req, cfg)

	slog.Debug("Amazon request", "method", method, "url", url, "body", string(bodyBytes))
	resp, err := amazonHTTPClient.Do(req)
	if err != nil {
		slog.Debug("Amazon request error", "method", method, "url", url, "error", err.Error())
		return nil, err
	}
	if slog.Default().Enabled(req.Context(), slog.LevelDebug) {
		respBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(respBytes))
		snippet := respBytes
		if len(snippet) > 4096 {
			snippet = snippet[:4096]
		}
		slog.Debug("Amazon response",
			"method", method,
			"url", url,
			"status", resp.StatusCode,
			"content_type", resp.Header.Get("Content-Type"),
			"body", string(snippet),
			"body_truncated", len(respBytes) > len(snippet),
		)
	}
	if resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		return nil, fmt.Errorf("amazon auth expired (status %d)", resp.StatusCode)
	}
	return resp, nil
}

// GetShoppingList returns all active (non-completed) items from the Alexa
// shopping list, along with the list ID needed for write operations.
func GetShoppingList(cfg *Config) (items []amazonItem, listID string, err error) {
	url := cfg.AmazonURL + "/alexashoppinglists/api/getlistitems"
	resp, err := amazonRequest("GET", url, cfg, nil)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("amazon API returned %d", resp.StatusCode)
	}

	var result map[string]amazonListData
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, "", fmt.Errorf("decode response: %w", err)
	}

	for key, listData := range result {
		if listID == "" {
			listID = key
		}
		for _, item := range listData.ListItems {
			if item.Completed {
				continue
			}
			if item.ListID == "" {
				item.ListID = key
			}
			if item.MergedListID == "" {
				item.MergedListID = key
			}
			items = append(items, item)
		}
	}
	return items, listID, nil
}

// AddAmazonItem adds an item to the Alexa shopping list.
func AddAmazonItem(cfg *Config, listID, value string) error {
	url := cfg.AmazonURL + "/alexashoppinglists/api/addlistitem/" + listID
	body, err := json.Marshal(map[string]any{"value": value, "listItemMetadata": []any{}})
	if err != nil {
		return err
	}
	resp, err := amazonRequest("POST", url, cfg, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("amazon add item returned %d", resp.StatusCode)
	}
	return nil
}

// DeleteAmazonItem deletes an item from the Alexa shopping list. The full
// item object (as returned by GetShoppingList) must be passed back verbatim.
func DeleteAmazonItem(cfg *Config, item amazonItem) error {
	url := cfg.AmazonURL + "/alexashoppinglists/api/deletelistitem"
	body, err := json.Marshal(item)
	if err != nil {
		return err
	}
	resp, err := amazonRequest("DELETE", url, cfg, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("amazon delete item returned %d", resp.StatusCode)
	}
	return nil
}
