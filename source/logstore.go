package main

import (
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

// LogStore keeps the most recent entries in a fixed-size ring buffer:
// Add is O(1) with no slice shifting, List walks newest-first by index.
type LogStore struct {
	mu     sync.Mutex
	buf    []LogEntry // len grows to max, then stays at max
	head   int        // next write index once buf is full
	count  int
	nextID uint64
	max    int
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
	if ls.buf == nil {
		ls.buf = make([]LogEntry, 0, ls.max)
	}
	if len(ls.buf) < ls.max {
		ls.buf = append(ls.buf, e)
		if len(ls.buf) == ls.max {
			ls.head = 0
		}
		ls.count = len(ls.buf)
		return e
	}
	ls.buf[ls.head] = e
	ls.head = (ls.head + 1) % ls.max
	ls.count = ls.max
	return e
}

// at returns the i-th newest entry, 0 being the most recent. Caller holds mu.
func (ls *LogStore) at(i int) LogEntry {
	n := len(ls.buf)
	if n < ls.max {
		return ls.buf[n-1-i]
	}
	idx := ls.head - 1 - i
	if idx < 0 {
		idx += ls.max
	}
	return ls.buf[idx]
}

func (ls *LogStore) List(filter, query string, limit int) []LogEntry {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	query = strings.ToLower(strings.TrimSpace(query))
	out := make([]LogEntry, 0, min(limit, ls.count))
	for i := 0; i < ls.count; i++ {
		e := ls.at(i)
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

// Since returns the newest-first entries with ID greater than sinceID, at most limit.
// Because IDs grow monotonically this only touches the freshly added entries.
func (ls *LogStore) Since(sinceID uint64, limit int) []LogEntry {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	out := make([]LogEntry, 0, min(limit, 32))
	for i := 0; i < ls.count; i++ {
		e := ls.at(i)
		if e.ID <= sinceID {
			break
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
	return ls.count
}

func (ls *LogStore) Clear() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.buf = nil
	ls.head = 0
	ls.count = 0
}
