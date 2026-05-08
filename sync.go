package main

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/MrLemur/alexa-shopping-list-sync/web"
)

type Status struct {
	mu           sync.Mutex
	CookieStatus string
	LastPollTime time.Time
	LastSyncTime time.Time
	LastError    string
}

func (s *Status) setValid() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CookieStatus = "valid"
	s.LastPollTime = time.Now()
	s.LastError = ""
}

func (s *Status) setError(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CookieStatus = "expired"
	s.LastError = msg
}

func (s *Status) setSynced() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastSyncTime = time.Now()
}

func (s *Status) Snapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s
}

type Syncer struct {
	cfg             *Config
	status          *Status
	stop            chan struct{}
	mu              sync.Mutex
	syncMu          sync.Mutex // held during an active sync to prevent concurrent runs
	started         bool
	prevAlexa       map[string]amazonItem // keyed by lowercase value; nil until first sync
	prevAlexaListID string
	prevHA          map[string]HAItem // incomplete HA items keyed by lowercase name; nil until first sync
}

func newSyncer(cfg *Config) *Syncer {
	cookieStatus := "not_set"
	if len(cfg.Cookies) > 0 {
		cookieStatus = "valid"
	}
	return &Syncer{
		cfg:    cfg,
		status: &Status{CookieStatus: cookieStatus},
		stop:   make(chan struct{}),
	}
}

// ResetSnapshots clears the in-memory sync state so the next cycle runs a
// safe additive-only bootstrap. Call this whenever credentials change.
func (s *Syncer) ResetSnapshots() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prevAlexa = nil
	s.prevAlexaListID = ""
	s.prevHA = nil
}

func (s *Syncer) UpdateConfig(cfg *Config) {
	s.mu.Lock()
	prevInterval := s.cfg.RefreshMinutes
	s.cfg = cfg
	started := s.started
	s.mu.Unlock()

	if started && cfg.RefreshMinutes > 0 && cfg.RefreshMinutes != prevInterval {
		s.restartLoop()
	}
}

func (s *Syncer) restartLoop() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	close(s.stop)
	s.stop = make(chan struct{})
	s.started = false
	s.mu.Unlock()
	s.Start()
}

func (s *Syncer) Status() Status {
	return s.status.Snapshot()
}

func (s *Syncer) GetStatus() web.StatusSnapshot {
	snap := s.status.Snapshot()
	s.mu.Lock()
	running := s.started
	s.mu.Unlock()
	pollStr := ""
	if !snap.LastPollTime.IsZero() {
		pollStr = snap.LastPollTime.Format(time.RFC3339)
	}
	syncStr := ""
	if !snap.LastSyncTime.IsZero() {
		syncStr = snap.LastSyncTime.Format(time.RFC3339)
	}
	return web.StatusSnapshot{
		CookieStatus: snap.CookieStatus,
		LastPollTime: pollStr,
		LastSyncTime: syncStr,
		LastError:    snap.LastError,
		Running:      running,
	}
}

func (s *Syncer) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return
	}
	s.started = true
	go s.loop()
}

func (s *Syncer) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return
	}
	close(s.stop)
	s.started = false
}

func (s *Syncer) SyncNow() error {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	return s.doSync(cfg)
}

func (s *Syncer) loop() {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()

	interval := time.Duration(cfg.RefreshMinutes) * time.Minute
	if interval <= 0 {
		interval = 30 * time.Minute
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	if err := s.doSync(cfg); err != nil {
		slog.Error("sync failed", "error", err)
	}

	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			cfg = s.cfg
			s.mu.Unlock()
			if err := s.doSync(cfg); err != nil {
				slog.Error("sync failed", "error", err)
			}
		case <-s.stop:
			return
		}
	}
}

func (s *Syncer) doSync(cfg *Config) error {
	// Block until any in-progress sync completes. Returning early on contention
	// would let SyncNow lie about completion, leaving the UI to query stale state.
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	slog.Debug("starting sync")

	alexaItems, listID, err := GetShoppingList(cfg)
	if err != nil {
		s.status.setError(err.Error())
		slog.Error("failed to fetch Alexa list", "error", err)
		HASendNotification(cfg, "Alexa Shopping List", "Cookie expired or Amazon unreachable: "+err.Error())
		return err
	}
	s.status.setValid()
	slog.Debug("fetched Alexa list", "count", len(alexaItems))

	haItems, err := HAGetList(cfg)
	if err != nil {
		slog.Error("failed to fetch HA list", "error", err)
		return err
	}
	slog.Debug("fetched HA list", "count", len(haItems))

	s.mu.Lock()
	prevAlexa := s.prevAlexa
	prevHA := s.prevHA
	s.mu.Unlock()

	currentAlexa := make(map[string]amazonItem, len(alexaItems))
	for _, item := range alexaItems {
		currentAlexa[strings.ToLower(item.Value)] = item
	}
	currentHAInc := make(map[string]HAItem)
	currentHAComp := make(map[string]HAItem)
	for _, item := range haItems {
		k := strings.ToLower(item.Name)
		if item.Complete {
			currentHAComp[k] = item
		} else {
			currentHAInc[k] = item
		}
	}

	actions := diffBidirectional(prevAlexa, currentAlexa, prevHA, currentHAInc, currentHAComp)

	var haAdded, haCompleted, alexaAdded, alexaDeleted int

	for _, name := range actions.addToHA {
		if err := HAAddItem(cfg, name); err != nil {
			slog.Warn("failed to add item to HA", "item", name, "error", err)
		} else {
			slog.Info("added item to HA", "item", name)
			haAdded++
			currentHAInc[strings.ToLower(name)] = HAItem{Name: name}
		}
	}
	for _, item := range actions.completeInHA {
		if err := HACompleteItem(cfg, item.ID); err != nil {
			slog.Warn("failed to complete item in HA", "item", item.Name, "error", err)
		} else {
			slog.Info("marked item complete in HA", "item", item.Name)
			haCompleted++
			delete(currentHAInc, strings.ToLower(item.Name))
		}
	}
	for _, name := range actions.addToAlexa {
		if listID == "" {
			slog.Warn("skipping add to Alexa: no list ID", "item", name)
			continue
		}
		if err := AddAmazonItem(cfg, listID, name); err != nil {
			slog.Warn("failed to add item to Alexa", "item", name, "error", err)
		} else {
			slog.Info("added item to Alexa", "item", name)
			alexaAdded++
			currentAlexa[strings.ToLower(name)] = amazonItem{Value: name}
		}
	}
	for _, item := range actions.deleteFromAlexa {
		if err := DeleteAmazonItem(cfg, item); err != nil {
			slog.Warn("failed to delete item from Alexa", "item", item.Value, "error", err)
		} else {
			slog.Info("deleted item from Alexa", "item", item.Value)
			alexaDeleted++
			delete(currentAlexa, strings.ToLower(item.Value))
		}
	}

	s.mu.Lock()
	s.prevAlexa = currentAlexa
	s.prevAlexaListID = listID
	s.prevHA = currentHAInc
	s.mu.Unlock()

	if haAdded+haCompleted+alexaAdded+alexaDeleted > 0 {
		s.status.setSynced()
		slog.Info("sync complete", "ha_added", haAdded, "ha_completed", haCompleted, "alexa_added", alexaAdded, "alexa_deleted", alexaDeleted)
	} else {
		slog.Debug("sync complete, no changes")
	}
	return nil
}

// Items returns the union of all known incomplete items across both lists
// (last sync snapshot). Returns an empty slice if no sync has run yet.
func (s *Syncer) Items() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool, len(s.prevAlexa))
	var items []string
	for _, item := range s.prevAlexa {
		k := strings.ToLower(item.Value)
		if !seen[k] {
			seen[k] = true
			items = append(items, item.Value)
		}
	}
	for _, item := range s.prevHA {
		k := strings.ToLower(item.Name)
		if !seen[k] {
			seen[k] = true
			items = append(items, item.Name)
		}
	}
	return items
}

// AddItem adds an item to both Alexa and HA immediately.
// prevHA is updated so the next sync doesn't see it as a new HA addition.
func (s *Syncer) AddItem(value string) error {
	s.mu.Lock()
	cfg := s.cfg
	listID := s.prevAlexaListID
	s.mu.Unlock()
	if listID == "" {
		return fmt.Errorf("list ID unavailable — run a sync first")
	}
	if err := AddAmazonItem(cfg, listID, value); err != nil {
		return err
	}
	if err := HAAddItem(cfg, value); err != nil {
		return err
	}
	s.mu.Lock()
	if s.prevHA != nil {
		s.prevHA[strings.ToLower(value)] = HAItem{Name: value}
	}
	s.mu.Unlock()
	return nil
}

// DeleteItem deletes an item from both Alexa and HA immediately.
// Both snapshots are updated so the next sync doesn't re-process the removal.
func (s *Syncer) DeleteItem(value string) error {
	s.mu.Lock()
	cfg := s.cfg
	alexaItem, alexaOK := s.prevAlexa[strings.ToLower(value)]
	haItem, haOK := s.prevHA[strings.ToLower(value)]
	s.mu.Unlock()

	if !alexaOK {
		return fmt.Errorf("item %q not found in last Alexa snapshot", value)
	}
	if err := DeleteAmazonItem(cfg, alexaItem); err != nil {
		return err
	}
	if haOK {
		if err := HACompleteItem(cfg, haItem.ID); err != nil {
			return err
		}
	}
	s.mu.Lock()
	delete(s.prevAlexa, strings.ToLower(value))
	delete(s.prevHA, strings.ToLower(value))
	s.mu.Unlock()
	return nil
}

type syncActions struct {
	addToHA         []string
	completeInHA    []HAItem
	addToAlexa      []string
	deleteFromAlexa []amazonItem
}

// diffBidirectional computes what changes to apply on each side.
// On first run (prevAlexa == nil) it is additive-only (Alexa → HA) to establish
// a safe baseline; full bidirectional diffing starts from the second sync.
func diffBidirectional(
	prevAlexa map[string]amazonItem,
	currentAlexa map[string]amazonItem,
	prevHA map[string]HAItem,
	currentHAInc map[string]HAItem,
	currentHAComp map[string]HAItem,
) syncActions {
	var a syncActions

	if prevAlexa == nil {
		// Bootstrap: full bidirectional push on first sync.
		for k, item := range currentAlexa {
			if _, inInc := currentHAInc[k]; !inInc {
				if _, inComp := currentHAComp[k]; !inComp {
					a.addToHA = append(a.addToHA, item.Value)
				}
			}
		}
		for k, haItem := range currentHAInc {
			if _, inAlexa := currentAlexa[k]; !inAlexa {
				a.addToAlexa = append(a.addToAlexa, haItem.Name)
			}
		}
		return a
	}

	// Items removed from HA (completed or deleted) → delete from Alexa.
	// Compute this first so addToHA can skip these items.
	removedFromHA := make(map[string]bool)
	for k := range prevHA {
		if _, stillInc := currentHAInc[k]; !stillInc {
			removedFromHA[k] = true
			if alexaItem, inAlexa := currentAlexa[k]; inAlexa {
				a.deleteFromAlexa = append(a.deleteFromAlexa, alexaItem)
			}
		}
	}

	// Items deleted from Alexa → complete in HA.
	for k := range prevAlexa {
		if _, ok := currentAlexa[k]; !ok {
			if haItem, ok := currentHAInc[k]; ok {
				a.completeInHA = append(a.completeInHA, haItem)
			}
		}
	}

	// Items in Alexa not in HA → add to HA.
	// Skip items HA just removed — their absence is intentional.
	for k, item := range currentAlexa {
		if removedFromHA[k] {
			continue
		}
		if _, inInc := currentHAInc[k]; !inInc {
			if _, inComp := currentHAComp[k]; !inComp {
				a.addToHA = append(a.addToHA, item.Value)
			}
		}
	}

	// Items newly added to HA → add to Alexa.
	for k, haItem := range currentHAInc {
		if _, wasThere := prevHA[k]; !wasThere {
			if _, inAlexa := currentAlexa[k]; !inAlexa {
				a.addToAlexa = append(a.addToAlexa, haItem.Name)
			}
		}
	}

	return a
}
