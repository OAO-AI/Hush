package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type apiState struct {
	App        appDTO         `json:"app"`
	Protection protectionDTO  `json:"protection"`
	Stats      statsDTO       `json:"stats"`
	Timeline   []MinuteBucket `json:"timeline"`
	LogsCount  int            `json:"logs_count"`
	Lists      []ListConfig   `json:"lists"`
	Custom     customDTO      `json:"custom"`
	AutoStart  bool           `json:"auto_start"`
	Update     updateDTO      `json:"update"`
}

type appDTO struct {
	Name          string  `json:"name"`
	Version       string  `json:"version"`
	APIPort       int     `json:"api_port"`
	ProxyPort     int     `json:"proxy_port"`
	DataDir       string  `json:"data_dir"`
	StartedAt     string  `json:"started_at"`
	EdgeAvailable bool    `json:"edge_available"`
	ExeSizeMB     float64 `json:"exe_size_mb"`
	MemoryMB      float64 `json:"memory_mb"`
	GoVersion     string  `json:"go_version"`
}

type protectionDTO struct {
	Enabled     bool   `json:"enabled"`
	Desired     bool   `json:"desired"`
	SystemOwned bool   `json:"system_owned"`
	SafeMode    bool   `json:"safe_mode"`
	Upstream    string `json:"upstream"`
	ProxyAddr   string `json:"proxy_addr"`
	APIAddr     string `json:"api_addr"`
	Notice      string `json:"notice"`
}

type statsDTO struct {
	TodayBlocked   int64 `json:"today_blocked"`
	TodayTotal     int64 `json:"today_total"`
	SessionBlocked int64 `json:"session_blocked"`
	SessionTotal   int64 `json:"session_total"`
	RuleCount      int   `json:"rule_count"`
	AllowCount     int   `json:"allow_count"`
	ListCount      int   `json:"list_count"`
}

type customDTO struct {
	Rules   string `json:"rules"`
	Blocks  int    `json:"blocks"`
	Allows  int    `json:"allows"`
	Ignored int    `json:"ignored"`
}

type updateDTO struct {
	Summary  string   `json:"summary"`
	At       string   `json:"at"`
	Updating []string `json:"updating"`
}

func (a *App) buildState() apiState {
	// Memory figure is refreshed at most once every 2s: ReadMemStats is far
	// more expensive than the rest of this snapshot.
	a.memMu.Lock()
	if time.Since(a.memCachedAt) > 2*time.Second {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		a.memCached = float64(ms.HeapAlloc) / (1024 * 1024)
		a.memCachedAt = time.Now()
	}
	memMB := a.memCached
	a.memMu.Unlock()
	exeMB := a.exeMB

	a.sysMu.Lock()
	upstream := ""
	if a.backup != nil {
		upstream = a.backup.Upstream
	}
	notice := a.notice
	a.sysMu.Unlock()

	a.cfg.mu.Lock()
	lists := make([]ListConfig, len(a.cfg.cfg.Lists))
	copy(lists, a.cfg.cfg.Lists)
	customRules := a.cfg.cfg.CustomRules
	desired := a.cfg.cfg.Protection
	a.cfg.mu.Unlock()

	summary, upAt, updating := a.updateState()
	for i := range lists {
		if lists[i].BuiltIn {
			lists[i].Enabled = true
		}
		lists[i].Updating = containsString(updating, lists[i].ID)
	}
	snap := a.Snapshot()
	st := a.stats.Snapshot()
	if st.Timeline == nil {
		st.Timeline = []MinuteBucket{}
	}
	return apiState{
		App: appDTO{
			Name: appName, Version: appVersion, APIPort: a.apiPort, ProxyPort: a.proxyPort,
			DataDir: a.dataDir, StartedAt: a.started.Format(time.RFC3339), EdgeAvailable: a.edgeOK,
			ExeSizeMB: exeMB, MemoryMB: memMB, GoVersion: runtime.Version(),
		},
		Protection: protectionDTO{
			Enabled: a.Filtering(), Desired: desired, SystemOwned: a.sysOwned.Load(),
			SafeMode: a.opts.NoSystemProxy, Upstream: upstream,
			ProxyAddr: a.proxyAddr(), APIAddr: "127.0.0.1:" + itoa(a.apiPort), Notice: notice,
		},
		Stats: statsDTO{
			TodayBlocked: st.TodayBlocked, TodayTotal: st.TodayTotal,
			SessionBlocked: st.SessionBlocked, SessionTotal: st.SessionTotal,
			RuleCount: snap.RuleCount, AllowCount: snap.AllowCount, ListCount: snap.ListCount,
		},
		Timeline:  st.Timeline,
		LogsCount: a.logs.Count(),
		Lists:     lists,
		Custom:    customDTO{Rules: customRules, Blocks: a.customBlocks, Allows: a.customAllows, Ignored: a.customIgnore},
		AutoStart: a.autoStartOn.Load(),
		Update:    updateDTO{Summary: summary, At: upAt, Updating: updating},
	}
}

func (a *App) apiHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/state", a.auth(a.handleState))
	mux.HandleFunc("POST /api/protection", a.auth(a.handleProtection))
	mux.HandleFunc("GET /api/logs", a.auth(a.handleLogs))
	mux.HandleFunc("POST /api/logs/clear", a.auth(a.handleLogsClear))
	mux.HandleFunc("POST /api/lists/update", a.auth(a.handleListsUpdate))
	mux.HandleFunc("POST /api/lists/{id}/toggle", a.auth(a.handleListToggle))
	mux.HandleFunc("POST /api/custom", a.auth(a.handleCustom))
	mux.HandleFunc("POST /api/settings/autostart", a.auth(a.handleAutoStart))
	mux.HandleFunc("POST /api/open-data", a.auth(a.handleOpenData))
	mux.HandleFunc("POST /api/open-ui", a.auth(a.handleOpenUI))
	mux.HandleFunc("POST /api/shutdown", a.auth(a.handleShutdown))
	mux.HandleFunc("/", a.handleWeb)
	return a.hostGuard(mux)
}

func (a *App) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		allowed := host == "127.0.0.1:"+itoa(a.apiPort) || host == "localhost:"+itoa(a.apiPort)
		if !allowed {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (a *App) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Hush-Token") != a.token {
			writeErr(w, http.StatusForbidden, "会话已失效，请重新打开 Hush 窗口。")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			ok := origin == "http://127.0.0.1:"+itoa(a.apiPort) || origin == "http://localhost:"+itoa(a.apiPort)
			if !ok {
				writeErr(w, http.StatusForbidden, "invalid origin")
				return
			}
		}
		next(w, r)
	}
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"app": "hush", "version": appVersion, "api_port": a.apiPort})
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.buildState())
}

func decodeBody(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 256<<10)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("请求体包含多余内容")
	}
	return nil
}

func (a *App) handleProtection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeBody(r, &body); err != nil || body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "参数错误：需要 enabled 布尔值")
		return
	}
	if err := a.SetProtection(*body.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := q.Get("filter")
	query := q.Get("q")
	limit := 200
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit = v
	}
	if raw := q.Get("sinceId"); raw != "" {
		if since, err := strconv.ParseUint(raw, 10, 64); err == nil {
			entries := a.logs.Since(since, limit)
			writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "count": len(entries), "total": a.logs.Count(), "incremental": true})
			return
		}
	}
	entries := a.logs.List(filter, query, limit)
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "count": len(entries), "total": a.logs.Count()})
}

func (a *App) handleLogsClear(w http.ResponseWriter, r *http.Request) {
	a.logs.Clear()
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleListsUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	_ = decodeBody(r, &body) // empty body means "all"
	ids := a.startListRefresh(body.ID)
	writeJSON(w, http.StatusOK, map[string]any{"queued": ids, "state": a.buildState()})
}

func (a *App) handleListToggle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeBody(r, &body); err != nil || body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "参数错误：需要 enabled 布尔值")
		return
	}
	a.cfg.mu.Lock()
	lc := a.cfg.findListLocked(id)
	if lc == nil {
		a.cfg.mu.Unlock()
		writeErr(w, http.StatusNotFound, "未找到该规则列表")
		return
	}
	if lc.BuiltIn {
		a.cfg.mu.Unlock()
		writeErr(w, http.StatusBadRequest, "核心规则始终启用，无法关闭")
		return
	}
	lc.Enabled = *body.Enabled
	if !lc.Enabled {
		lc.Error = ""
	}
	needUpdate := false
	if lc.Enabled {
		stale := a.cache[id] == nil || lc.UpdatedAt == ""
		if !stale {
			if t, err := time.Parse(time.RFC3339, lc.UpdatedAt); err != nil || time.Since(t) > 24*time.Hour {
				stale = true
			}
		}
		needUpdate = stale
	}
	err := a.cfg.saveLocked()
	a.cfg.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存配置失败："+err.Error())
		return
	}
	a.rebuildEngine()
	if needUpdate {
		a.queueUpdate([]string{id})
	}
	// Let queued/updating state show immediately in the response.
	if needUpdate {
		time.Sleep(15 * time.Millisecond)
	}
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleCustom(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rules string `json:"rules"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "参数错误：需要 rules 文本")
		return
	}
	if len(body.Rules) > 128*1024 {
		writeErr(w, http.StatusBadRequest, "自定义规则过长（上限约 128 KB）")
		return
	}
	parsed := ParseCustomRules(body.Rules)
	a.cfg.mu.Lock()
	a.cfg.cfg.CustomRules = body.Rules
	err := a.cfg.saveLocked()
	a.cfg.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存规则失败："+err.Error())
		return
	}
	a.rebuildEngine()
	writeJSON(w, http.StatusOK, map[string]any{
		"state": a.buildState(),
		"validation": map[string]any{
			"blocks": len(parsed.Blocks), "allows": len(parsed.Allows),
			"ignored": parsed.Ignored, "errors": parsed.Errors,
		},
	})
}

func (a *App) handleAutoStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeBody(r, &body); err != nil || body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "参数错误：需要 enabled 布尔值")
		return
	}
	if err := setAutoStart(*body.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, "设置开机自启失败："+err.Error())
		return
	}
	a.autoStartOn.Store(*body.Enabled)
	a.cfg.mu.Lock()
	a.cfg.cfg.AutoStart = *body.Enabled
	_ = a.cfg.saveLocked()
	a.cfg.mu.Unlock()
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleOpenData(w http.ResponseWriter, r *http.Request) {
	if err := openFolder(a.dataDir); err != nil {
		writeErr(w, http.StatusInternalServerError, "无法打开数据目录："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleOpenUI(w http.ResponseWriter, r *http.Request) {
	a.OpenUI()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	goGuarded("api shutdown", func() {
		time.Sleep(250 * time.Millisecond)
		a.Shutdown()
		if a.opts.ExitFunc != nil {
			a.opts.ExitFunc()
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *App) handleWeb(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Path {
	case "/", "/index.html":
		html := strings.Replace(string(mustAsset("web/index.html")), "__HUSH_TOKEN__", a.token, 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Frame-Options", "DENY")
		_, _ = io.WriteString(w, html)
	case "/app.js":
		a.serveEmbedded(w, "web/app.js", "application/javascript; charset=utf-8")
	case "/styles.css":
		a.serveEmbedded(w, "web/styles.css", "text/css; charset=utf-8")
	case "/favicon.svg", "/brand.svg":
		a.serveEmbedded(w, "assets/icon.svg", "image/svg+xml")
	case "/favicon.png", "/favicon-256.png":
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(iconPNGData)
	case "/favicon.ico":
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(iconICOData)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "接口不存在")
			return
		}
		http.NotFound(w, r)
	}
}

func (a *App) serveEmbedded(w http.ResponseWriter, name, ctype string) {
	b, err := embeddedFS.ReadFile(name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
