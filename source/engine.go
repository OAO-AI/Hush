package main

import (
	"os"
	"path/filepath"
	"strings"
)

func (a *App) loadListCaches() {
	a.cfg.mu.Lock()
	defer a.cfg.mu.Unlock()
	for i := range a.cfg.cfg.Lists {
		lc := &a.cfg.cfg.Lists[i]
		if lc.BuiltIn {
			lc.Enabled = true
			lc.RuleCount = len(a.coreParsed.Blocks)
			lc.AllowCount = len(a.coreParsed.Allows)
			lc.Skipped = a.coreParsed.Skipped
			lc.Error = ""
			continue
		}
		blocks, errB := readDomainFile(filepath.Join(a.listsDir, lc.ID+".block"))
		allows, errA := readDomainFile(filepath.Join(a.listsDir, lc.ID+".allow"))
		if errB != nil || errA != nil {
			delete(a.cache, lc.ID)
			lc.RuleCount = 0
			lc.AllowCount = 0
			continue
		}
		a.cache[lc.ID] = &cachedList{blocks: blocks, allows: allows}
		lc.RuleCount = len(blocks)
		lc.AllowCount = len(allows)
	}
}

func readDomainFile(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}

func writeDomainFile(path string, domains []string) error {
	return writeFileAtomic(path, []byte(strings.Join(domains, "\n")+"\n"), 0o600)
}

// rebuildEngine creates a fresh immutable lookup snapshot from enabled lists
// and custom rules. It is safe to call after any rule/config change.
func (a *App) rebuildEngine() {
	a.rebuildMu.Lock()
	defer a.rebuildMu.Unlock()

	a.cfg.mu.Lock()
	blocks := make(map[string]string, 8192)
	allows := make(map[string]struct{}, 512)
	for _, d := range a.coreParsed.Blocks {
		blocks[d] = "Hush 核心规则"
	}
	for _, d := range a.coreParsed.Allows {
		allows[d] = struct{}{}
	}
	listCount := 1
	for _, lc := range a.cfg.cfg.Lists {
		if lc.BuiltIn || !lc.Enabled {
			continue
		}
		c := a.cache[lc.ID]
		if c == nil {
			continue
		}
		listCount++
		for _, d := range c.blocks {
			if _, exists := blocks[d]; !exists {
				blocks[d] = lc.Name
			}
		}
		for _, d := range c.allows {
			allows[d] = struct{}{}
		}
	}
	custom := ParseCustomRules(a.cfg.cfg.CustomRules)
	for _, d := range custom.Blocks {
		blocks[d] = "自定义规则"
	}
	for _, d := range custom.Allows {
		allows[d] = struct{}{}
	}
	a.customBlocks = len(custom.Blocks)
	a.customAllows = len(custom.Allows)
	a.customIgnore = custom.Ignored
	a.cfg.mu.Unlock()

	a.engine.Store(&RuleSnapshot{
		Blocks: blocks, Allows: allows,
		RuleCount: len(blocks), AllowCount: len(allows), ListCount: listCount,
	})
}

func (a *App) Match(host string) Match {
	return a.engine.Load().Match(host)
}

func (a *App) Snapshot() *RuleSnapshot { return a.engine.Load() }

func (a *App) Filtering() bool { return a.filterOn.Load() }

func (a *App) RecordRequest(e LogEntry) {
	if a.shutting.Load() {
		return
	}
	a.stats.Record(e.Status == "blocked")
	a.logs.Add(e)
}
