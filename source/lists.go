package main

import (
	"fmt"
	"strings"
	"time"
)

// queueUpdate enqueues list IDs for background refresh. Duplicate IDs are
// ignored and batches are processed sequentially without dropping new work.
func (a *App) queueUpdate(ids []string) {
	a.updateMu.Lock()
	for _, id := range ids {
		if id == "" || id == "core" || containsString(a.pendingUpdates, id) {
			continue
		}
		a.pendingUpdates = append(a.pendingUpdates, id)
	}
	if !a.updateRunning && len(a.pendingUpdates) > 0 {
		a.updateRunning = true
		go a.updateLoop()
	}
	a.updateMu.Unlock()
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (a *App) updateLoop() {
	var results []string
	for {
		a.updateMu.Lock()
		if len(a.pendingUpdates) == 0 {
			a.updateRunning = false
			if len(results) > 0 {
				a.updateSummary = truncateRunes(strings.Join(results, "；"), 220)
				a.updateSummaryAt = time.Now()
			}
			a.updateMu.Unlock()
			return
		}
		id := a.pendingUpdates[0]
		a.pendingUpdates = a.pendingUpdates[1:]
		a.updateMu.Unlock()

		res := a.updateOne(id)
		if res != "" {
			results = append(results, res)
		}
		a.updateMu.Lock()
		a.updateSummary = truncateRunes(strings.Join(append(results, a.pendingSummaryLocked()), "；"), 260)
		a.updateSummaryAt = time.Now()
		a.updateMu.Unlock()
	}
}

func (a *App) pendingSummaryLocked() string {
	if len(a.pendingUpdates) == 0 {
		return ""
	}
	return fmt.Sprintf("另有 %d 个列表排队中", len(a.pendingUpdates))
}

func (a *App) enabledListIDs(onlyStale bool) []string {
	a.cfg.mu.Lock()
	defer a.cfg.mu.Unlock()
	var ids []string
	now := time.Now()
	for _, lc := range a.cfg.cfg.Lists {
		if lc.BuiltIn || !lc.Enabled {
			continue
		}
		if onlyStale {
			stale := lc.UpdatedAt == ""
			if !stale {
				if t, err := time.Parse(time.RFC3339, lc.UpdatedAt); err != nil || now.Sub(t) > 24*time.Hour {
					stale = true
				}
			}
			if a.cache[lc.ID] == nil {
				stale = true
			}
			if !stale {
				continue
			}
		}
		ids = append(ids, lc.ID)
	}
	return ids
}

func (a *App) autoUpdate() {
	if ids := a.enabledListIDs(true); len(ids) > 0 {
		a.queueUpdate(ids)
	}
}

// startListRefresh resolves "all" and queues work. It returns the queued IDs.
func (a *App) startListRefresh(id string) []string {
	var ids []string
	if id == "" || id == "all" {
		ids = a.enabledListIDs(false)
	} else {
		a.cfg.mu.Lock()
		if lc := a.cfg.findListLocked(id); lc != nil && lc.Enabled && !lc.BuiltIn {
			ids = []string{id}
		}
		a.cfg.mu.Unlock()
	}
	if len(ids) > 0 {
		a.queueUpdate(ids)
	}
	return ids
}

func (a *App) updateState() (summary string, at string, updating []string) {
	a.updateMu.Lock()
	summary = a.updateSummary
	if !a.updateSummaryAt.IsZero() {
		at = a.updateSummaryAt.Format(time.RFC3339)
	}
	pending := append([]string(nil), a.pendingUpdates...)
	a.updateMu.Unlock()

	a.cfg.mu.Lock()
	for id, on := range a.updating {
		if on {
			updating = append(updating, id)
		}
	}
	for _, id := range pending {
		if !containsString(updating, id) {
			updating = append(updating, id)
		}
	}
	a.cfg.mu.Unlock()
	return
}
