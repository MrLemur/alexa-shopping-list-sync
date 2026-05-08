package main

import (
	"os"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	f, _ := os.CreateTemp("", "config*.json")
	f.Close()
	defer os.Remove(f.Name())

	cfg := &Config{
		HAUrl:          "http://ha.local:8123",
		HAToken:        "token123",
		HAList:         "todo.shopping_list",
		AmazonURL:      "https://www.amazon.co.uk",
		RefreshMinutes: 15,
		Cookies:        map[string]string{"session-token": "abc"},
	}

	if err := cfg.Save(f.Name()); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := LoadConfig(f.Name())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.HAUrl != cfg.HAUrl {
		t.Errorf("HAUrl: got %q want %q", loaded.HAUrl, cfg.HAUrl)
	}
	if loaded.Cookies["session-token"] != "abc" {
		t.Errorf("cookie not preserved")
	}
}

func TestConfigIsComplete(t *testing.T) {
	empty := &Config{}
	if empty.IsComplete() {
		t.Error("empty config should not be complete")
	}

	full := &Config{
		AmazonURL: "https://www.amazon.co.uk",
		HAUrl:     "http://ha.local:8123",
		HAToken:   "tok",
		HAList:    "todo.shopping_list",
		Cookies:   map[string]string{"session-token": "x"},
	}
	if !full.IsComplete() {
		t.Error("full config should be complete")
	}
}

func TestInjectSupervisorDefaults_SetsValuesWhenEmpty(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "test-supervisor-token")
	cfg := &Config{}
	cfg.InjectSupervisorDefaults()
	if cfg.HAUrl != "http://supervisor/core" {
		t.Errorf("HAUrl: got %q want %q", cfg.HAUrl, "http://supervisor/core")
	}
	if cfg.HAToken != "test-supervisor-token" {
		t.Errorf("HAToken: got %q want %q", cfg.HAToken, "test-supervisor-token")
	}
}

func TestInjectSupervisorDefaults_DoesNotOverwriteExisting(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "test-supervisor-token")
	cfg := &Config{HAUrl: "http://my-ha.local:8123", HAToken: "my-token"}
	cfg.InjectSupervisorDefaults()
	if cfg.HAUrl != "http://my-ha.local:8123" {
		t.Errorf("HAUrl should not be overwritten: got %q", cfg.HAUrl)
	}
	if cfg.HAToken != "my-token" {
		t.Errorf("HAToken should not be overwritten: got %q", cfg.HAToken)
	}
}

func TestInjectSupervisorDefaults_NoOpWhenNoToken(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "")
	cfg := &Config{}
	cfg.InjectSupervisorDefaults()
	if cfg.HAUrl != "" {
		t.Errorf("HAUrl should remain empty: got %q", cfg.HAUrl)
	}
}
