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

type HAItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Complete bool   `json:"complete"`
}

var haHTTPClient = &http.Client{Timeout: 10 * time.Second}

func haRequest(cfg *Config, method, path string, body any) (*http.Response, error) {
	var reqBody io.Reader
	var bodyBytes []byte
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyBytes = buf
		reqBody = bytes.NewReader(buf)
	}
	url := cfg.HAUrl + path
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.HAToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	slog.Debug("HA request", "method", method, "url", url, "body", string(bodyBytes))
	resp, err := haHTTPClient.Do(req)
	if err != nil {
		slog.Debug("HA request error", "method", method, "url", url, "error", err.Error())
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
		slog.Debug("HA response",
			"method", method,
			"url", url,
			"status", resp.StatusCode,
			"content_type", resp.Header.Get("Content-Type"),
			"body", string(snippet),
			"body_truncated", len(respBytes) > len(snippet),
		)
	}
	return resp, nil
}

// todoItem is the shape of items returned by the todo.get_items service.
type todoItem struct {
	UID     string `json:"uid"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
}

type todoListData struct {
	Items []todoItem `json:"items"`
}

// haError reads the response body and returns a descriptive error.
func haError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if len(body) > 0 {
		return fmt.Errorf("HA returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Errorf("HA returned %d", resp.StatusCode)
}

// HAGetList fetches all items from the configured todo entity.
// Requires Home Assistant 2023.11+ with the todo integration.
func HAGetList(cfg *Config) ([]HAItem, error) {
	// ?return_response is required for services that yield data (HA 2023.7+).
	resp, err := haRequest(cfg, "POST", "/api/services/todo/get_items?return_response=true", map[string]any{
		"entity_id": cfg.HAList,
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, haError(resp)
	}

	var result struct {
		ServiceResponse map[string]todoListData `json:"service_response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	listData, ok := result.ServiceResponse[cfg.HAList]
	if !ok {
		return nil, fmt.Errorf("list %q not found in response", cfg.HAList)
	}

	items := make([]HAItem, 0, len(listData.Items))
	for _, item := range listData.Items {
		items = append(items, HAItem{
			ID:       item.UID,
			Name:     item.Summary,
			Complete: item.Status == "completed",
		})
	}
	return items, nil
}

// HAAddItem adds an item to the configured todo entity.
func HAAddItem(cfg *Config, name string) error {
	resp, err := haRequest(cfg, "POST", "/api/services/todo/add_item", map[string]any{
		"entity_id": cfg.HAList,
		"item":      name,
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return haError(resp)
	}
	return nil
}

// HACompleteItem marks an item complete by its UID in the configured todo entity.
func HACompleteItem(cfg *Config, uid string) error {
	resp, err := haRequest(cfg, "POST", "/api/services/todo/update_item", map[string]any{
		"entity_id": cfg.HAList,
		"item":      uid,
		"status":    "completed",
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return haError(resp)
	}
	return nil
}

// HAGetTodoEntities returns all todo entity IDs available in Home Assistant.
func HAGetTodoEntities(cfg *Config) ([]string, error) {
	resp, err := haRequest(cfg, "GET", "/api/states", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HA returned %d", resp.StatusCode)
	}

	var states []struct {
		EntityID string `json:"entity_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&states); err != nil {
		return nil, fmt.Errorf("decode states: %w", err)
	}

	var entities []string
	for _, s := range states {
		if strings.HasPrefix(s.EntityID, "todo.") {
			entities = append(entities, s.EntityID)
		}
	}
	slog.Debug("HA todo entities", "total_states", len(states), "todo_count", len(entities), "entities", entities)
	return entities, nil
}

func HASendNotification(cfg *Config, title, message string) error {
	body := map[string]string{"title": title, "message": message}
	resp, err := haRequest(cfg, "POST", "/api/services/persistent_notification/create", body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
