package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

const maxListBytes = 40 << 20 // 40 MB safety cap

func (a *App) currentUpstream() string {
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.backup != nil {
		return a.backup.Upstream
	}
	return ""
}

func (a *App) newFetchClient() *http.Client {
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	if up := a.currentUpstream(); up != "" {
		if u, err := url.Parse("http://" + up); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Transport: transport, Timeout: 90 * time.Second}
}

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

func (a *App) updateOne(id string) string {
	a.cfg.mu.Lock()
	lc := a.cfg.findListLocked(id)
	if lc == nil || lc.BuiltIn || !lc.Enabled {
		a.cfg.mu.Unlock()
		return ""
	}
	if a.updating[id] {
		a.cfg.mu.Unlock()
		return ""
	}
	a.updating[id] = true
	name := lc.Name
	primary, mirror := lc.URL, lc.Mirror
	cond := a.cache[id] != nil
	etag, lastmod := lc.ETag, lc.LastModified
	a.cfg.mu.Unlock()

	defer func() {
		a.cfg.mu.Lock()
		delete(a.updating, id)
		a.cfg.mu.Unlock()
	}()

	client := a.newFetchClient()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()

	type fetchResult struct {
		notModified bool
		data        []byte
		etag        string
		lastmod     string
		source      string
	}
	var fr fetchResult
	var lastErr error
	tryURLs := []struct {
		u       string
		primary bool
	}{}
	if primary != "" {
		tryURLs = append(tryURLs, struct {
			u       string
			primary bool
		}{primary, true})
	}
	if mirror != "" && mirror != primary {
		tryURLs = append(tryURLs, struct {
			u       string
			primary bool
		}{mirror, false})
	}
	for _, item := range tryURLs {
		r, err := fetchListURL(ctx, client, item.u, cond && item.primary, etag, lastmod)
		if err != nil {
			lastErr = err
			continue
		}
		fr = r
		lastErr = nil
		break
	}
	if lastErr != nil {
		a.setListError(id, "更新失败："+truncateRunes(lastErr.Error(), 120))
		return name + " 更新失败"
	}

	if fr.notModified {
		now := time.Now().Format(time.RFC3339)
		a.cfg.mu.Lock()
		lc := a.cfg.findListLocked(id)
		if lc != nil && lc.Enabled {
			lc.UpdatedAt = now
			lc.Error = ""
			_ = a.cfg.saveLocked()
		}
		a.cfg.mu.Unlock()
		return name + " 已是最新"
	}

	parsed := ParseFilter(fr.data)

	a.cfg.mu.Lock()
	lc = a.cfg.findListLocked(id)
	if lc == nil || !lc.Enabled {
		a.cfg.mu.Unlock()
		return name + " 更新已取消"
	}
	err1 := writeDomainFile(filepath.Join(a.listsDir, id+".block"), parsed.Blocks)
	err2 := error(nil)
	if err1 == nil {
		err2 = writeDomainFile(filepath.Join(a.listsDir, id+".allow"), parsed.Allows)
	}
	if err1 != nil || err2 != nil {
		werr := err1
		if werr == nil {
			werr = err2
		}
		lc.Error = "写入规则缓存失败：" + truncateRunes(werr.Error(), 100)
		_ = a.cfg.saveLocked()
		a.cfg.mu.Unlock()
		return name + " 写入失败"
	}
	a.cache[id] = &cachedList{blocks: parsed.Blocks, allows: parsed.Allows}
	lc.RuleCount = len(parsed.Blocks)
	lc.AllowCount = len(parsed.Allows)
	lc.Skipped = parsed.Skipped
	lc.RawBytes = len(fr.data)
	lc.UpdatedAt = time.Now().Format(time.RFC3339)
	lc.ETag = fr.etag
	lc.LastModified = fr.lastmod
	lc.Error = ""
	_ = a.cfg.saveLocked()
	a.cfg.mu.Unlock()

	a.rebuildEngine()
	return fmt.Sprintf("%s 已更新 · %d 条域名规则", name, len(parsed.Blocks))
}

func (a *App) setListError(id, msg string) {
	a.cfg.mu.Lock()
	if lc := a.cfg.findListLocked(id); lc != nil {
		lc.Error = msg
		_ = a.cfg.saveLocked()
	}
	a.cfg.mu.Unlock()
}

// fetchListURL performs one conditional GET. It never uses the system proxy
// directly, so it cannot loop through Hush's own listener.
func fetchListURL(ctx context.Context, client *http.Client, rawURL string, conditional bool, etag, lastmod string) (res struct {
	notModified bool
	data        []byte
	etag        string
	lastmod     string
	source      string
}, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("User-Agent", "Hush/"+appVersion+" (portable local ad filter)")
	req.Header.Set("Accept", "text/plain, */*;q=0.5")
	if conditional {
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if lastmod != "" {
			req.Header.Set("If-Modified-Since", lastmod)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		res.notModified = true
		res.etag = etag
		res.lastmod = lastmod
		return res, nil
	}
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxListBytes+1))
	if err != nil {
		return res, err
	}
	if len(body) > maxListBytes {
		return res, errors.New("列表超过 40 MB 上限")
	}
	if len(body) == 0 {
		return res, errors.New("列表内容为空")
	}
	res.data = body
	res.etag = resp.Header.Get("ETag")
	res.lastmod = resp.Header.Get("Last-Modified")
	res.source = rawURL
	return res, nil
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
