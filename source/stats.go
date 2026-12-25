package main

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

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
