package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mockConfig struct {
	HAToken string
	HAUrl   string
}

func (m *mockConfig) IsComplete() bool { return true }
func (m *mockConfig) GetSnapshot() ConfigSnapshot {
	return ConfigSnapshot{HAToken: m.HAToken, HAUrl: m.HAUrl}
}
func (m *mockConfig) Save(path string) error { return nil }

func TestStatusEndpoint(t *testing.T) {
	h := NewHandler(nil, nil, "")
	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("got %d, want 200", w.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := body["cookie_status"]; !ok {
		t.Error("missing cookie_status field")
	}
}

func TestConfigEndpointGetRedactsToken(t *testing.T) {
	cfg := &mockConfig{HAToken: "secret", HAUrl: "http://ha.local"}
	h := NewHandler(cfg, nil, "")
	req := httptest.NewRequest("GET", "/api/config", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("got %d, want 200", w.Code)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Error("token should be redacted in GET /api/config")
	}
}


