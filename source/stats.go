package main

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type LogEntry struct {
	ID         uint64 `json:"id"`
	Time       string `json:"time"`
	Host       string `json:"host"`
	URL        string `json:"url"`
	Method     string `json:"method"`
	Scheme     string `json:"scheme"`
	Status     string `json:"status"` // blocked | allowed | error
	Rule       string `json:"rule,omitempty"`
	Source     string `json:"source,omitempty"`
	Client     string `json:"client,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

type LogStore struct {
	mu      sync.Mutex
	entries []LogEntry
	nextID  uint64
	max     int
}

func newLogStore() *LogStore { return &LogStore{max: 1500, nextID: 1} }

func (ls *LogStore) Add(e LogEntry) LogEntry {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	e.ID = ls.nextID
	ls.nextID++
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339Nano)
	}
	// Newest first.
	ls.entries = append(ls.entries, LogEntry{})
	copy(ls.entries[1:], ls.entries[0:len(ls.entries)-1])
	ls.entries[0] = e
	if len(ls.entries) > ls.max {
		ls.entries = ls.entries[:ls.max]
	}
	return e
}

func (ls *LogStore) List(filter, query string, limit int) []LogEntry {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	query = strings.ToLower(strings.TrimSpace(query))
	out := make([]LogEntry, 0, min(limit, len(ls.entries)))
	for _, e := range ls.entries {
		switch filter {
		case "blocked":
			if e.Status != "blocked" {
				continue
			}
		case "allowed":
			if e.Status != "allowed" {
				continue
			}
		case "error":
			if e.Status != "error" {
				continue
			}
		}
		if query != "" {
			hay := strings.ToLower(e.Host + " " + e.URL + " " + e.Source + " " + e.Rule)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		out = append(out, e)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (ls *LogStore) Count() int {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return len(ls.entries)
}

func (ls *LogStore) Clear() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.entries = nil
}

type MinuteBucket struct {
	Minute  int64 `json:"minute"`
	Total   int64 `json:"total"`
	Blocked int64 `json:"blocked"`
}

type persistedStats struct {
	Date    string `json:"date"`
	Total   int64  `json:"total"`
	Blocked int64  `json:"blocked"`
}

type Stats struct {
	mu             sync.Mutex
	path           string
	date           string
	todayTotal     int64
	todayBlocked   int64
	sessionTotal   int64
	sessionBlocked int64
	minutes        map[int64]*MinuteBucket
	window         int
}

func newStats(path string) *Stats {
	s := &Stats{path: path, minutes: make(map[int64]*MinuteBucket), window: 30}
	s.date = time.Now().Format("2006-01-02")
	if raw, err := os.ReadFile(path); err == nil {
		var p persistedStats
		if json.Unmarshal(raw, &p) == nil && p.Date == s.date {
			s.todayTotal = p.Total
			s.todayBlocked = p.Blocked
		}
	}
	return s
}

func (s *Stats) Record(blocked bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	today := now.Format("2006-01-02")
	if today != s.date {
		s.date = today
		s.todayTotal = 0
		s.todayBlocked = 0
	}
	s.todayTotal++
	s.sessionTotal++
	if blocked {
		s.todayBlocked++
		s.sessionBlocked++
	}
	m := now.Unix() / 60
	b := s.minutes[m]
	if b == nil {
		b = &MinuteBucket{Minute: m}
		s.minutes[m] = b
	}
	b.Total++
	if blocked {
		b.Blocked++
	}
	// Keep a small margin beyond the visible window.
	cutoff := m - int64(s.window) - 5
	for k := range s.minutes {
		if k < cutoff {
			delete(s.minutes, k)
		}
	}
}

type StatsSnapshot struct {
	Date           string         `json:"date"`
	TodayTotal     int64          `json:"today_total"`
	TodayBlocked   int64          `json:"today_blocked"`
	SessionTotal   int64          `json:"session_total"`
	SessionBlocked int64          `json:"session_blocked"`
	Timeline       []MinuteBucket `json:"timeline"`
}

func (s *Stats) Snapshot() StatsSnapshot {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	today := now.Format("2006-01-02")
	if today != s.date {
		s.date = today
		s.todayTotal = 0
		s.todayBlocked = 0
	}
	cur := now.Unix() / 60
	tl := make([]MinuteBucket, 0, s.window)
	for m := cur - int64(s.window) + 1; m <= cur; m++ {
		if b := s.minutes[m]; b != nil {
			tl = append(tl, *b)
		} else {
			tl = append(tl, MinuteBucket{Minute: m})
		}
	}
	return StatsSnapshot{
		Date:           s.date,
		TodayTotal:     s.todayTotal,
		TodayBlocked:   s.todayBlocked,
		SessionTotal:   s.sessionTotal,
		SessionBlocked: s.sessionBlocked,
		Timeline:       tl,
	}
}

func (s *Stats) Flush() {
	s.mu.Lock()
	p := persistedStats{Date: s.date, Total: s.todayTotal, Blocked: s.todayBlocked}
	s.mu.Unlock()
	b, err := json.Marshal(p)
	if err != nil {
		return
	}
	_ = writeFileAtomic(s.path, b, 0o600)
}

// sortedKeys is a small helper used in deterministic tests and diagnostics.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
