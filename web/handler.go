package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
)

//go:embed static
var staticFiles embed.FS

// ConfigStore is implemented by *main.Config — defined here to avoid import cycle.
type ConfigStore interface {
	IsComplete() bool
	GetSnapshot() ConfigSnapshot
	Save(path string) error
}

// ConfigSnapshot is a serialisable view of the config.
type ConfigSnapshot struct {
	HAUrl          string            `json:"ha_url"`
	HAToken        string            `json:"ha_token,omitempty"`
	HasToken       bool              `json:"has_token"`
	HAList         string            `json:"ha_list"`
	AmazonURL      string            `json:"amazon_url"`
	RefreshMinutes int               `json:"refresh_minutes"`
	LogLevel       string            `json:"log_level,omitempty"`
	HasCookies     bool              `json:"has_cookies"`
	Supervisor     bool              `json:"supervisor,omitempty"`
	AmazonHeaders  map[string]string `json:"amazon_headers,omitempty"`
}

// SyncRunner is implemented by *main.Syncer.
type SyncRunner interface {
	SyncNow() error
}

// ItemEditor is implemented by *main.Syncer.
type ItemEditor interface {
	Items() []string
	AddItem(value string) error
	DeleteItem(value string) error
}

// StatusSnapshot is the JSON shape returned by GET /api/status.
type StatusSnapshot struct {
	CookieStatus string `json:"cookie_status"`
	LastPollTime string `json:"last_poll_time"`
	LastSyncTime string `json:"last_sync_time"`
	LastError    string `json:"last_error,omitempty"`
	Running      bool   `json:"running"`
}

// StatusProvider returns the current sync status.
type StatusProvider interface {
	GetStatus() StatusSnapshot
}

// LogStreamer is implemented by *main.LogBroadcaster.
type LogStreamer interface {
	Subscribe() (ch <-chan []byte, history [][]byte, cancel func())
}

// Handler is the HTTP handler for the web UI and API.
type Handler struct {
	cfg              ConfigStore
	syncer           SyncRunner
	items            ItemEditor
	status           StatusProvider
	logStreamer      LogStreamer
	configPath       string
	mux              *http.ServeMux
	onSaveConfig     func(ConfigSnapshot) error
	onExtractCookies func(cdpURL string) (map[string]string, map[string]string, error)
	onClearCookies   func() error
	onListTodos      func() ([]string, error)
	onImportCurl     func(curl string) (cookies, headers int, err error)
}

// OnSaveConfig registers the callback for POST /api/config.
func (h *Handler) OnSaveConfig(fn func(ConfigSnapshot) error) {
	h.onSaveConfig = fn
}

// OnExtractCookies registers the callback for POST /api/extract-cookies.
func (h *Handler) OnExtractCookies(fn func(cdpURL string) (map[string]string, map[string]string, error)) {
	h.onExtractCookies = fn
}

// OnImportCurl registers the callback for POST /api/import-curl.
func (h *Handler) OnImportCurl(fn func(curl string) (cookies, headers int, err error)) {
	h.onImportCurl = fn
}

// OnClearCookies registers the callback for POST /api/clear-cookies.
func (h *Handler) OnClearCookies(fn func() error) {
	h.onClearCookies = fn
}

// OnListTodos registers the callback for GET /api/ha/todo-lists.
func (h *Handler) OnListTodos(fn func() ([]string, error)) {
	h.onListTodos = fn
}

// SetItemEditor registers the item editor (implemented by Syncer).
func (h *Handler) SetItemEditor(e ItemEditor) {
	h.items = e
}

// SetStatusProvider registers the status source (called from main after Syncer is created).
func (h *Handler) SetStatusProvider(p StatusProvider) {
	h.status = p
}

// SetLogStreamer registers the log broadcaster for the SSE log stream endpoint.
func (h *Handler) SetLogStreamer(l LogStreamer) {
	h.logStreamer = l
}

func NewHandler(cfg ConfigStore, syncer SyncRunner, configPath string) *Handler {
	h := &Handler{cfg: cfg, syncer: syncer, configPath: configPath, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h.mux.HandleFunc("GET /api/status", h.handleStatus)
	h.mux.HandleFunc("GET /api/config", h.handleGetConfig)
	h.mux.HandleFunc("POST /api/config", h.handleSaveConfig)
	h.mux.HandleFunc("POST /api/extract-cookies", h.handleExtractCookies)
	h.mux.HandleFunc("POST /api/import-curl", h.handleImportCurl)
	h.mux.HandleFunc("POST /api/clear-cookies", h.handleClearCookies)
	h.mux.HandleFunc("GET /api/ha/todo-lists", h.handleListTodos)
	h.mux.HandleFunc("GET /api/items", h.handleGetItems)
	h.mux.HandleFunc("POST /api/items", h.handleAddItem)
	h.mux.HandleFunc("DELETE /api/items", h.handleDeleteItem)
	h.mux.HandleFunc("POST /api/sync", h.handleSync)
	h.mux.HandleFunc("GET /api/logs/stream", h.handleLogsStream)
	h.mux.HandleFunc("/", h.handleUI)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	if h.status == nil {
		writeJSON(w, http.StatusOK, StatusSnapshot{CookieStatus: "not_set"})
		return
	}
	writeJSON(w, http.StatusOK, h.status.GetStatus())
}

func (h *Handler) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	if h.cfg == nil {
		writeJSON(w, http.StatusOK, ConfigSnapshot{AmazonURL: "https://www.amazon.co.uk", RefreshMinutes: 30})
		return
	}
	snap := h.cfg.GetSnapshot()
	snap.HAToken = "" // redact on GET
	writeJSON(w, http.StatusOK, snap)
}

func (h *Handler) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	var snap ConfigSnapshot
	if err := json.NewDecoder(r.Body).Decode(&snap); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if h.onSaveConfig != nil {
		if err := h.onSaveConfig(snap); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleExtractCookies(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CDPURL string `json:"cdp_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if h.onExtractCookies == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "not configured"})
		return
	}
	cookies, headers, err := h.onExtractCookies(body.CDPURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"cookie_count": len(cookies),
		"header_count": len(headers),
	})
}

func (h *Handler) handleImportCurl(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Curl string `json:"curl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if h.onImportCurl == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "not configured"})
		return
	}
	cookies, headers, err := h.onImportCurl(body.Curl)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"cookie_count": cookies,
		"header_count": headers,
	})
}

func (h *Handler) handleClearCookies(w http.ResponseWriter, r *http.Request) {
	if h.onClearCookies == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "not configured"})
		return
	}
	if err := h.onClearCookies(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleListTodos(w http.ResponseWriter, r *http.Request) {
	if h.onListTodos == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "not configured"})
		return
	}
	entities, err := h.onListTodos()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if entities == nil {
		entities = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entities": entities})
}

func (h *Handler) handleGetItems(w http.ResponseWriter, r *http.Request) {
	if h.items == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "not configured"})
		return
	}
	items := h.items.Items()
	if items == nil {
		items = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) handleAddItem(w http.ResponseWriter, r *http.Request) {
	if h.items == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "not configured"})
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Value == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "value required"})
		return
	}
	if err := h.items.AddItem(body.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	if h.items == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "not configured"})
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Value == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "value required"})
		return
	}
	if err := h.items.DeleteItem(body.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleSync(w http.ResponseWriter, r *http.Request) {
	if h.syncer == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "not configured"})
		return
	}
	if err := h.syncer.SyncNow(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handleLogsStream(w http.ResponseWriter, r *http.Request) {
	if h.logStreamer == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "log streaming not configured"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, history, cancel := h.logStreamer.Subscribe()
	defer cancel()

	for _, entry := range history {
		fmt.Fprintf(w, "data: %s\n\n", entry)
	}
	flusher.Flush()

	for {
		select {
		case entry, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", entry)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (h *Handler) handleUI(w http.ResponseWriter, r *http.Request) {
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.FileServer(http.FS(sub)).ServeHTTP(w, r)
}
