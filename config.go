package main

import (
	"encoding/json"
	"os"

	"github.com/MrLemur/alexa-shopping-list-sync/web"
)

type Config struct {
	HAUrl          string            `json:"ha_url"`
	HAToken        string            `json:"ha_token"`
	HAList         string            `json:"ha_list,omitempty"`
	AmazonURL      string            `json:"amazon_url"`
	RefreshMinutes int               `json:"refresh_minutes"`
	LogLevel       string            `json:"log_level,omitempty"`
	Cookies        map[string]string `json:"cookies"`
	AmazonHeaders  map[string]string `json:"amazon_headers,omitempty"`
}

// IsSupervised reports whether the addon is running under HA Supervisor.
func IsSupervised() bool {
	return os.Getenv("SUPERVISOR_TOKEN") != ""
}


func (c *Config) IsComplete() bool {
	return c.AmazonURL != "" && c.HAUrl != "" && c.HAToken != "" && c.HAList != "" && len(c.Cookies) > 0
}

func (c *Config) InjectSupervisorDefaults() {
	token := os.Getenv("SUPERVISOR_TOKEN")
	if token == "" {
		return
	}
	if c.HAUrl == "" {
		c.HAUrl = "http://supervisor/core"
	}
	// Always use the current token — it changes on addon restart/update.
	c.HAToken = token
}

func (c *Config) GetSnapshot() web.ConfigSnapshot {
	return web.ConfigSnapshot{
		HAUrl:          c.HAUrl,
		HAToken:        c.HAToken,
		HasToken:       c.HAToken != "",
		HAList:         c.HAList,
		AmazonURL:      c.AmazonURL,
		RefreshMinutes: c.RefreshMinutes,
		LogLevel:       c.LogLevel,
		HasCookies:     len(c.Cookies) > 0,
		Supervisor:     IsSupervised(),
		AmazonHeaders:  c.effectiveAmazonHeaders(),
	}
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Save(path string) error {
	toSave := *c
	if IsSupervised() {
		toSave.HAUrl = ""
		toSave.HAToken = ""
	}
	data, err := json.MarshalIndent(toSave, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
