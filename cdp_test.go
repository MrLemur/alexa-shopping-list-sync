package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestExtractCookies(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

	mux := http.NewServeMux()
	var wsURL string

	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]string{
			{"webSocketDebuggerUrl": wsURL, "url": "https://www.amazon.co.uk/"},
		})
	})

	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, _ := upgrader.Upgrade(w, r, nil)
		defer conn.Close()

		for {
			var msg map[string]any
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			id := msg["id"]
			method, _ := msg["method"].(string)
			switch method {
			case "Network.getAllCookies":
				conn.WriteJSON(map[string]any{
					"id": id,
					"result": map[string]any{
						"cookies": []map[string]any{
							{"name": "session-token", "value": "tok123", "domain": ".amazon.co.uk"},
							{"name": "other", "value": "irrelevant", "domain": ".google.com"},
						},
					},
				})
			case "Browser.getVersion":
				conn.WriteJSON(map[string]any{
					"id":     id,
					"result": map[string]any{"userAgent": "TestUA/1.0"},
				})
			case "Runtime.evaluate":
				conn.WriteJSON(map[string]any{
					"id": id,
					"result": map[string]any{
						"result": map[string]any{"value": `{"language":"en-GB","hints":{"brands":[{"brand":"Test","version":"1"}],"mobile":false,"platform":"Linux"}}`},
					},
				})
			default:
				conn.WriteJSON(map[string]any{"id": id, "result": map[string]any{}})
			}
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	wsURL = "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	cookies, headers, err := ExtractCookies(srv.URL)
	if err != nil {
		t.Fatalf("ExtractCookies: %v", err)
	}
	if cookies["session-token"] != "tok123" {
		t.Errorf("got %v", cookies)
	}
	if _, ok := cookies["other"]; ok {
		t.Error("should not include non-amazon cookies")
	}
	if headers["User-Agent"] != "TestUA/1.0" {
		t.Errorf("expected User-Agent header, got %v", headers)
	}
	if headers["Accept-Language"] != "en-GB" {
		t.Errorf("expected Accept-Language header, got %v", headers)
	}
}
