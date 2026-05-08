package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/MrLemur/alexa-shopping-list-sync/web"
)

type addonOptions struct {
	LogLevel string `json:"log_level"`
}

func loadAddonOptions() *addonOptions {
	data, err := os.ReadFile("/data/options.json")
	if err != nil {
		return nil
	}
	var opts addonOptions
	if err := json.Unmarshal(data, &opts); err != nil {
		return nil
	}
	return &opts
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func main() {
	host := flag.String("host", envOr("HOST", "0.0.0.0"), "listen host (env: HOST)")
	port := flag.String("port", envOr("PORT", "8080"), "listen port (env: PORT)")
	configPath := flag.String("config", envOr("CONFIG", "config.json"), "path to config file (env: CONFIG)")
	logLevelStr := flag.String("log-level", envOr("LOG_LEVEL", "info"), "log level: debug, info, warn, error (env: LOG_LEVEL)")
	flag.Parse()

	effectiveLevel := *logLevelStr
	if opts := loadAddonOptions(); opts != nil && opts.LogLevel != "" {
		effectiveLevel = opts.LogLevel
	}
	broadcaster := initLogger(parseLevel(effectiveLevel))

	cfg, err := LoadConfig(*configPath)
	if err != nil {
		slog.Info("no config found, using defaults", "error", err)
		cfg = &Config{RefreshMinutes: 30}
	}
	cfg.InjectSupervisorDefaults()
	if cfg.LogLevel != "" {
		SetLogLevel(parseLevel(cfg.LogLevel))
	}

	syncer := newSyncer(cfg)
	if cfg.IsComplete() {
		syncer.Start()
	}

	h := web.NewHandler(cfg, syncer, *configPath)
	h.SetStatusProvider(syncer)
	h.SetItemEditor(syncer)
	h.SetLogStreamer(broadcaster)

	h.OnListTodos(func() ([]string, error) {
		return HAGetTodoEntities(cfg)
	})

	h.OnSaveConfig(func(snap web.ConfigSnapshot) error {
		if snap.HAUrl != "" {
			cfg.HAUrl = snap.HAUrl
		}
		if snap.HAToken != "" {
			cfg.HAToken = snap.HAToken
		}
		if snap.HAList != "" {
			cfg.HAList = snap.HAList
		}
		if snap.AmazonURL != "" {
			cfg.AmazonURL = snap.AmazonURL
		}
		if snap.RefreshMinutes > 0 {
			cfg.RefreshMinutes = snap.RefreshMinutes
		}
		if len(snap.AmazonHeaders) > 0 {
			cfg.AmazonHeaders = snap.AmazonHeaders
		}
		if snap.LogLevel != "" {
			cfg.LogLevel = snap.LogLevel
			SetLogLevel(parseLevel(snap.LogLevel))
		}
		slog.Info("config saved")
		syncer.UpdateConfig(cfg)
		if cfg.IsComplete() {
			syncer.Start()
		}
		return cfg.Save(*configPath)
	})

	h.OnClearCookies(func() error {
		slog.Info("clearing cookies")
		cfg.Cookies = nil
		syncer.UpdateConfig(cfg)
		syncer.ResetSnapshots()
		return cfg.Save(*configPath)
	})

	h.OnExtractCookies(func(cdpURL string) (map[string]string, map[string]string, error) {
		slog.Info("extracting cookies from CDP", "url", cdpURL)
		cookies, headers, err := ExtractCookies(cdpURL)
		if err != nil {
			slog.Error("cookie extraction failed", "error", err)
			return nil, nil, err
		}
		slog.Info("cookies extracted", "count", len(cookies), "headers", len(headers))
		cfg.Cookies = cookies
		if len(headers) > 0 {
			if cfg.AmazonHeaders == nil {
				cfg.AmazonHeaders = map[string]string{}
			}
			for k, v := range headers {
				cfg.AmazonHeaders[k] = v
			}
		}
		syncer.UpdateConfig(cfg)
		if cfg.IsComplete() {
			syncer.Start()
		}
		return cookies, headers, cfg.Save(*configPath)
	})

	h.OnImportCurl(func(curl string) (int, int, error) {
		cookies, headers, err := parseCurl(curl)
		if err != nil {
			return 0, 0, err
		}
		if len(cookies) == 0 {
			return 0, 0, fmt.Errorf("no cookies found in cURL")
		}
		slog.Info("cURL imported", "cookies", len(cookies), "headers", len(headers))
		cfg.Cookies = cookies
		if len(headers) > 0 {
			if cfg.AmazonHeaders == nil {
				cfg.AmazonHeaders = map[string]string{}
			}
			for k, v := range headers {
				cfg.AmazonHeaders[k] = v
			}
		}
		syncer.UpdateConfig(cfg)
		if cfg.IsComplete() {
			syncer.Start()
		}
		return len(cookies), len(headers), cfg.Save(*configPath)
	})

	addr := *host + ":" + *port
	slog.Info("listening", "addr", addr, "log_level", logLevelVar.Level().String())

	srv := &http.Server{Addr: addr, Handler: h}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		slog.Info("shutting down")
		syncer.Stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx) //nolint:errcheck
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
