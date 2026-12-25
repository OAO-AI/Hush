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

// newFetchClient returns a shared HTTP client so repeated list refreshes reuse
// warm connections. It is rebuilt (and the old idle pool closed) only when
// the upstream proxy address changes.
func (a *App) newFetchClient() *http.Client {
	up := a.currentUpstream()
	a.fetchMu.Lock()
	defer a.fetchMu.Unlock()
	if a.fetchClient != nil && a.fetchUpstream == up {
		return a.fetchClient
	}
	if a.fetchClient != nil {
		a.fetchClient.CloseIdleConnections()
	}
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	if up != "" {
		if u, err := url.Parse("http://" + up); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	a.fetchClient = &http.Client{Transport: transport, Timeout: 90 * time.Second}
	a.fetchUpstream = up
	return a.fetchClient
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
	defer func() {
		cancel()
		// A refresh is rare; release pooled connections so no idle sockets linger.
		client.CloseIdleConnections()
	}()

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
