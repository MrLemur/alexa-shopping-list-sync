package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type cdpTab struct {
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	URL                  string `json:"url"`
}

type cdpCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
}

// cdpUAHints mirrors the result of navigator.userAgentData.getHighEntropyValues.
type cdpUAHints struct {
	Brands []struct {
		Brand   string `json:"brand"`
		Version string `json:"version"`
	} `json:"brands"`
	FullVersionList []struct {
		Brand   string `json:"brand"`
		Version string `json:"version"`
	} `json:"fullVersionList"`
	Mobile          bool   `json:"mobile"`
	Platform        string `json:"platform"`
	PlatformVersion string `json:"platformVersion"`
}

func ExtractCookies(cdpURL string) (map[string]string, map[string]string, error) {
	resp, err := http.Get(cdpURL + "/json")
	if err != nil {
		return nil, nil, fmt.Errorf("connect to CDP: %w", err)
	}
	defer resp.Body.Close()

	var tabs []cdpTab
	if err := json.NewDecoder(resp.Body).Decode(&tabs); err != nil {
		return nil, nil, fmt.Errorf("parse CDP tab list: %w", err)
	}
	if len(tabs) == 0 {
		return nil, nil, fmt.Errorf("no tabs found at %s", cdpURL)
	}

	wsURL := tabs[0].WebSocketDebuggerURL

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to tab WebSocket: %w", err)
	}
	defer conn.Close()

	cookies, err := cdpGetCookies(conn)
	if err != nil {
		return nil, nil, err
	}
	headers := cdpGetHeaders(conn)
	return cookies, headers, nil
}

func cdpGetCookies(conn *websocket.Conn) (map[string]string, error) {
	if err := conn.WriteJSON(map[string]any{
		"id":     1,
		"method": "Network.getAllCookies",
	}); err != nil {
		return nil, fmt.Errorf("send Network.getAllCookies: %w", err)
	}
	var result struct {
		ID     int `json:"id"`
		Result struct {
			Cookies []cdpCookie `json:"cookies"`
		} `json:"result"`
	}
	if err := readCDPMessage(conn, 1, &result); err != nil {
		return nil, fmt.Errorf("read cookies response: %w", err)
	}
	cookies := make(map[string]string)
	for _, c := range result.Result.Cookies {
		if strings.Contains(c.Domain, "amazon") {
			cookies[c.Name] = c.Value
		}
	}
	if len(cookies) == 0 {
		return nil, fmt.Errorf("no amazon cookies found — is the Amazon tab open and logged in?")
	}
	return cookies, nil
}

// cdpGetHeaders returns Amazon request headers derived from the live browser.
// Best-effort: returns an empty map if any probe fails so the caller can fall
// back to defaults rather than abort cookie extraction.
func cdpGetHeaders(conn *websocket.Conn) map[string]string {
	headers := map[string]string{}

	// User-Agent via Browser.getVersion.
	if err := conn.WriteJSON(map[string]any{"id": 2, "method": "Browser.getVersion"}); err == nil {
		var ver struct {
			ID     int `json:"id"`
			Result struct {
				UserAgent string `json:"userAgent"`
			} `json:"result"`
		}
		if err := readCDPMessage(conn, 2, &ver); err == nil && ver.Result.UserAgent != "" {
			headers["User-Agent"] = ver.Result.UserAgent
		}
	}

	// UA client hints + language via Runtime.evaluate.
	expr := `
	(async () => {
	  const out = { language: navigator.language || '' };
	  if (navigator.userAgentData) {
	    try {
	      out.hints = await navigator.userAgentData.getHighEntropyValues(
	        ['fullVersionList','platform','platformVersion','mobile']
	      );
	    } catch (e) {}
	  }
	  return JSON.stringify(out);
	})()`
	if err := conn.WriteJSON(map[string]any{
		"id":     3,
		"method": "Runtime.evaluate",
		"params": map[string]any{
			"expression":    expr,
			"awaitPromise":  true,
			"returnByValue": true,
		},
	}); err == nil {
		var eval struct {
			ID     int `json:"id"`
			Result struct {
				Result struct {
					Value string `json:"value"`
				} `json:"result"`
			} `json:"result"`
		}
		if err := readCDPMessage(conn, 3, &eval); err == nil && eval.Result.Result.Value != "" {
			var probe struct {
				Language string     `json:"language"`
				Hints    cdpUAHints `json:"hints"`
			}
			if json.Unmarshal([]byte(eval.Result.Result.Value), &probe) == nil {
				if probe.Language != "" {
					headers["Accept-Language"] = probe.Language
				}
				if s := formatBrandList(probe.Hints.Brands); s != "" {
					headers["Sec-Ch-Ua"] = s
				}
				if s := formatBrandList(probe.Hints.FullVersionList); s != "" {
					headers["Sec-Ch-Ua-Full-Version-List"] = s
				}
				if probe.Hints.Mobile {
					headers["Sec-Ch-Ua-Mobile"] = "?1"
				} else {
					headers["Sec-Ch-Ua-Mobile"] = "?0"
				}
				if probe.Hints.Platform != "" {
					headers["Sec-Ch-Ua-Platform"] = `"` + probe.Hints.Platform + `"`
				}
				if probe.Hints.PlatformVersion != "" {
					headers["Sec-Ch-Ua-Platform-Version"] = `"` + probe.Hints.PlatformVersion + `"`
				}
			}
		}
	}

	return headers
}

func formatBrandList(brands []struct {
	Brand   string `json:"brand"`
	Version string `json:"version"`
}) string {
	parts := make([]string, 0, len(brands))
	for _, b := range brands {
		parts = append(parts, fmt.Sprintf(`"%s";v="%s"`, b.Brand, b.Version))
	}
	return strings.Join(parts, ", ")
}

// readCDPMessage drains messages until one with the given id arrives, ignoring
// unrelated event notifications. Decodes that message into v.
func readCDPMessage(conn *websocket.Conn, id int, v any) error {
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		var probe struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(data, &probe) != nil {
			continue
		}
		if probe.ID != id {
			continue
		}
		return json.Unmarshal(data, v)
	}
}
