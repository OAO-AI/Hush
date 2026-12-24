package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Options struct {
	DataDir       string
	APIPort       int
	ProxyPort     int
	NoBrowser     bool
	NoTray        bool
	NoSystemProxy bool
	Minimized     bool
	ExitFunc      func()
}

type cachedList struct {
	blocks []string
	allows []string
}

type runtimeInfo struct {
	APIPort   int    `json:"api_port"`
	ProxyPort int    `json:"proxy_port"`
	PID       int    `json:"pid"`
	StartedAt string `json:"started_at"`
}

// App is the long-lived Hush process: configuration, rule engine, proxy,
// local API and Windows integration.
type App struct {
	opts        Options
	dataDir     string
	listsDir    string
	backupPath  string
	runtimePath string
	started     time.Time
	token       string

	cfg       *cfgStore
	rebuildMu sync.Mutex
	cache     map[string]*cachedList // guarded by cfg.mu
	updating  map[string]bool        // guarded by cfg.mu
	notice    string                 // guarded by sysMu

	coreParsed   ParsedList
	customBlocks int
	customAllows int
	customIgnore int

	engine atomic.Pointer[RuleSnapshot]
	stats  *Stats
	logs   *LogStore
	proxy  *ProxyController

	filterOn atomic.Bool
	sysOwned atomic.Bool

	sysMu     sync.Mutex
	backup    *ProxyBackup // guarded by sysMu
	proxyPort int
	apiPort   int
	apiLn     net.Listener
	proxyLn   net.Listener
	apiServer *http.Server
	proxySrv  *http.Server
	tray      *Tray

	updateMu        sync.Mutex
	pendingUpdates  []string
	updateSummary   string
	updateSummaryAt time.Time
	updateRunning   bool

	shutting  atomic.Bool
	stopStats chan struct{}
}

func NewApp(opts Options) (*App, error) {
	if opts.APIPort == 0 {
		opts.APIPort = 17890
	}
	if opts.ProxyPort == 0 {
		opts.ProxyPort = 17891
	}
	for _, d := range []string{opts.DataDir, filepath.Join(opts.DataDir, "lists")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}
	cfg, err := loadConfig(opts.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{
		opts:        opts,
		dataDir:     opts.DataDir,
		listsDir:    filepath.Join(opts.DataDir, "lists"),
		backupPath:  filepath.Join(opts.DataDir, "proxy_backup.json"),
		runtimePath: filepath.Join(opts.DataDir, "runtime.json"),
		started:     time.Now(),
		token:       randomToken(),
		cfg:         cfg,
		cache:       make(map[string]*cachedList),
		updating:    make(map[string]bool),
		stopStats:   make(chan struct{}),
	}
	a.stats = newStats(filepath.Join(opts.DataDir, "stats.json"))
	a.logs = newLogStore()
	a.proxy = newProxyController(a)
	a.coreParsed = ParseFilter(coreDomainsData)
	a.loadBackup()
	a.loadListCaches()
	a.rebuildEngine()
	_ = a.saveConfig()
	return a, nil
}

func (a *App) saveConfig() error {
	a.cfg.mu.Lock()
	defer a.cfg.mu.Unlock()
	return a.cfg.saveLocked()
}

func (a *App) loadBackup() {
	raw, err := os.ReadFile(a.backupPath)
	if err != nil {
		return
	}
	var b ProxyBackup
	if json.Unmarshal(raw, &b) != nil || b.OwnProxy == "" {
		_ = os.Remove(a.backupPath)
		return
	}
	a.backup = &b
}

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

func (a *App) proxyAddr() string {
	return "127.0.0.1:" + itoa(a.proxyPort)
}

const proxyBypassList = "<local>;localhost;127.*;[::1];10.*;192.168.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;*.local"

func listenLocal(preferred, skip int) (net.Listener, int, error) {
	for p := preferred; p < preferred+40; p++ {
		if p == skip {
			continue
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, p, nil
		}
	}
	return nil, 0, fmt.Errorf("无法在 %d-%d 找到可用端口", preferred, preferred+39)
}

// Start brings up the local API, filtering proxy, tray and protection state.
func (a *App) Start() error {
	apiLn, apiPort, err := listenLocal(a.opts.APIPort, 0)
	if err != nil {
		return fmt.Errorf("启动本地界面服务失败: %w", err)
	}
	a.apiLn, a.apiPort = apiLn, apiPort

	proxyLn, proxyPort, err := listenLocal(a.opts.ProxyPort, apiPort)
	if err != nil {
		_ = apiLn.Close()
		return fmt.Errorf("启动本地代理失败: %w", err)
	}
	a.proxyLn, a.proxyPort = proxyLn, proxyPort

	a.apiServer = &http.Server{
		Handler:           a.apiHandler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	a.proxySrv = &http.Server{
		Handler:           a.proxy,
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	goGuarded("api server", func() {
		if err := a.apiServer.Serve(apiLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("api server: %v", err)
		}
	})
	goGuarded("proxy server", func() {
		if err := a.proxySrv.Serve(proxyLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("proxy server: %v", err)
		}
	})

	info := runtimeInfo{APIPort: apiPort, ProxyPort: proxyPort, PID: os.Getpid(), StartedAt: time.Now().Format(time.RFC3339)}
	if b, err := json.MarshalIndent(info, "", "  "); err == nil {
		_ = writeFileAtomic(a.runtimePath, b, 0o600)
	}

	if !a.opts.NoTray {
		tr, terr := startTray(
			func() { a.OpenUI() },
			func() {
				_ = a.SetProtection(!a.Filtering())
			},
			func() {
				a.Shutdown()
				if a.opts.ExitFunc != nil {
					a.opts.ExitFunc()
				}
			},
			func() {
				// Called synchronously from WM_ENDSESSION: restore the system
				// proxy and remove the backup before Windows can terminate the
				// process; do the slower cleanup asynchronously.
				log.Printf("system shutdown: WM_ENDSESSION received; restoring system proxy synchronously")
				a.restoreProxyForSystemShutdown()
				goGuarded("os shutdown cleanup", func() {
					a.Shutdown()
					if a.opts.ExitFunc != nil {
						a.opts.ExitFunc()
					}
				})
			},
		)
		if terr != nil {
			log.Printf("tray unavailable: %v", terr)
		} else {
			a.tray = tr
			tr.SetStatus(a.Filtering())
		}
	}

	if !a.opts.NoSystemProxy {
		if cur, err := readCurrentProxySettings(); err == nil {
			log.Printf("startup self-heal: system proxy enable=%v server=%q autoconfig=%q leftover_backup=%v",
				cur.ProxyEnable, cur.ProxyServer, cur.AutoConfigURL, a.backup != nil)
		} else {
			log.Printf("startup self-heal: read system proxy failed: %v", err)
		}
		if a.backup != nil {
			log.Printf("startup self-heal: leftover proxy backup found (created_at=%s own=%s)",
				a.backup.CreatedAt, a.backup.OwnProxy)
		}
	}

	if a.cfg.cfg.Protection {
		if err := a.enableProtection(); err != nil {
			log.Printf("enable protection failed: %v", err)
		}
	} else if a.backup != nil {
		// Clean up a leftover hijack from a previous crash or forced exit.
		log.Printf("startup self-heal: protection disabled, cleaning leftover system proxy")
		_, _ = a.disableProtection()
	}

	goGuarded("stats flusher", a.statsFlusher)
	goGuarded("auto update", func() {
		time.Sleep(450 * time.Millisecond)
		a.autoUpdate()
	})

	if !a.opts.NoBrowser && !a.opts.Minimized {
		a.OpenUI()
	}
	return nil
}

func (a *App) statsFlusher() {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			a.stats.Flush()
		case <-a.stopStats:
			return
		}
	}
}

// SetProtection is the user-facing master switch.
func (a *App) SetProtection(enabled bool) error {
	if enabled {
		if err := a.enableProtection(); err != nil {
			return err
		}
	} else {
		if _, err := a.disableProtection(); err != nil {
			return err
		}
	}
	a.cfg.mu.Lock()
	a.cfg.cfg.Protection = enabled
	err := a.cfg.saveLocked()
	a.cfg.mu.Unlock()
	a.updateTray()
	return err
}

func (a *App) enableProtection() error {
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.Filtering() {
		return nil
	}
	if a.opts.NoSystemProxy {
		a.proxy.SetUpstream("", a.proxyAddr())
		a.filterOn.Store(true)
		a.sysOwned.Store(false)
		a.notice = ""
		a.updateTray()
		return nil
	}
	own := a.proxyAddr()
	cur, err := readCurrentProxySettings()
	if err != nil {
		a.notice = "读取系统代理设置失败：" + err.Error()
		return errors.New(a.notice)
	}
	// A backup from a crashed run is only trustworthy if the system proxy
	// still points at the previous Hush listener.
	if a.backup != nil {
		if !(cur.ProxyEnable && strings.EqualFold(cur.ProxyServer, a.backup.OwnProxy) && cur.AutoConfigURL == "") {
			log.Printf("protection: discarding stale proxy backup (system proxy no longer points to Hush)")
			a.backup = nil
			_ = os.Remove(a.backupPath)
		}
	}
	if a.backup == nil {
		b, berr := readProxyBackup()
		if berr != nil {
			a.notice = "读取系统代理备份失败：" + berr.Error()
			return errors.New(a.notice)
		}
		orig := b.settings()
		if orig.ProxyEnable && strings.EqualFold(orig.ProxyServer, own) {
			// Defensive: never restore a backup pointing back to ourselves.
			b.ProxyEnable = newRegDWORD(0)
			b.ProxyServer = RegValue{}
			b.ProxyOverride = RegValue{}
			b.AutoConfigURL = RegValue{}
		}
		up := upstreamFromBackup(b, own)
		a.backup = &ProxyBackup{Original: b, OwnProxy: own, Upstream: up, CreatedAt: time.Now().Format(time.RFC3339)}
		if err := a.saveBackupLocked(); err != nil {
			a.backup = nil
			a.notice = "保存代理备份失败：" + err.Error()
			return errors.New(a.notice)
		}
	} else {
		// Resume after a crash: keep the original backup and upstream, retarget own address.
		log.Printf("protection: resuming after unclean exit using backup created at %s", a.backup.CreatedAt)
		a.backup.OwnProxy = own
		a.backup.Upstream = upstreamFromBackup(a.backup.Original, own)
		if err := a.saveBackupLocked(); err != nil {
			a.notice = "保存代理备份失败：" + err.Error()
			return errors.New(a.notice)
		}
	}
	a.proxy.SetUpstream(a.backup.Upstream, own)
	if err := writeOwnedProxy(own, proxyBypassList); err != nil {
		_ = restoreProxyValues(a.backup.Original)
		a.backup = nil
		_ = os.Remove(a.backupPath)
		a.notice = "接管系统代理失败：" + err.Error()
		return errors.New(a.notice)
	}
	verify, verr := readCurrentProxySettings()
	if verr != nil || !verify.ProxyEnable || !strings.EqualFold(verify.ProxyServer, own) {
		_ = restoreProxyValues(a.backup.Original)
		a.backup = nil
		_ = os.Remove(a.backupPath)
		a.notice = "系统代理设置未能生效（可能被安全软件拦截）"
		return errors.New(a.notice)
	}
	a.filterOn.Store(true)
	a.sysOwned.Store(true)
	a.notice = ""
	a.updateTray()
	return nil
}

// restoreProxyForSystemShutdown synchronously restores the original system
// proxy and removes the backup file. It is called from the WM_ENDSESSION
// handler and therefore avoids UI/listener work so it returns quickly before
// Windows may force-terminate the process.
func (a *App) restoreProxyForSystemShutdown() {
	if a.opts.NoSystemProxy {
		log.Printf("system shutdown: safe mode, system proxy untouched")
		return
	}
	t0 := time.Now()
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.backup == nil {
		log.Printf("system shutdown: no proxy backup to restore")
		return
	}
	cur, err := readCurrentProxySettings()
	if err != nil {
		log.Printf("system shutdown: read system proxy failed: %v", err)
		return
	}
	if !(cur.ProxyEnable && strings.EqualFold(cur.ProxyServer, a.backup.OwnProxy) && cur.AutoConfigURL == "") {
		log.Printf("system shutdown: system proxy was changed by another program (enable=%v server=%q); leaving it untouched",
			cur.ProxyEnable, cur.ProxyServer)
		a.backup = nil
		_ = os.Remove(a.backupPath)
		return
	}
	if err := restoreProxyValues(a.backup.Original); err != nil {
		log.Printf("system shutdown: restore system proxy failed: %v", err)
		return
	}
	log.Printf("system shutdown: original system proxy restored and backup removed in %s", time.Since(t0))
	a.backup = nil
	_ = os.Remove(a.backupPath)
	a.filterOn.Store(false)
	a.sysOwned.Store(false)
}

// disableProtection restores the original proxy if it is still ours. It
// returns a non-fatal notice when another program changed proxy settings.
func (a *App) disableProtection() (string, error) {
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.opts.NoSystemProxy {
		a.filterOn.Store(false)
		a.sysOwned.Store(false)
		a.proxy.SetUpstream("", a.proxyAddr())
		a.updateTray()
		return "", nil
	}
	warning := ""
	if a.backup != nil {
		cur, err := readCurrentProxySettings()
		if err != nil {
			a.notice = "读取系统代理设置失败：" + err.Error()
			return "", errors.New(a.notice)
		}
		if cur.ProxyEnable && strings.EqualFold(cur.ProxyServer, a.backup.OwnProxy) && cur.AutoConfigURL == "" {
			log.Printf("proxy: restoring original system proxy (backup created at %s)", a.backup.CreatedAt)
			if rerr := restoreProxyValues(a.backup.Original); rerr != nil {
				log.Printf("proxy: restore system proxy failed: %v", rerr)
				a.notice = "恢复系统代理失败：" + rerr.Error()
				return "", errors.New(a.notice)
			}
			log.Printf("proxy: original system proxy restored; backup removed")
		} else {
			warning = "系统代理已被其他程序修改，Hush 保留了当前设置。"
			a.notice = warning
			log.Printf("proxy: system proxy changed by another program; keeping current settings")
		}
		a.backup = nil
		_ = os.Remove(a.backupPath)
	}
	a.filterOn.Store(false)
	a.sysOwned.Store(false)
	a.proxy.SetUpstream("", a.proxyAddr())
	a.notice = warning
	a.updateTray()
	return warning, nil
}

func (a *App) saveBackupLocked() error {
	b, err := backupToJSON(a.backup)
	if err != nil {
		return err
	}
	return writeFileAtomic(a.backupPath, b, 0o600)
}

func (a *App) updateTray() {
	if a.tray != nil {
		a.tray.SetStatus(a.Filtering())
	}
}

// Shutdown restores the system proxy, flushes stats and stops listeners.
// It deliberately does not change the saved "desired protection" setting.
func (a *App) Shutdown() {
	if !a.shutting.CompareAndSwap(false, true) {
		log.Printf("shutdown: already in progress or finished")
		return
	}
	t0 := time.Now()
	log.Printf("shutdown: starting cleanup")
	closeHushWindows()
	time.Sleep(500 * time.Millisecond)
	cleanUiCache(filepath.Join(a.dataDir, "ui-profile"), 4)
	_, _ = a.disableProtection()
	a.stats.Flush()
	close(a.stopStats)
	if a.tray != nil {
		a.tray.Remove()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	if a.apiServer != nil {
		_ = a.apiServer.Shutdown(ctx)
	}
	if a.proxySrv != nil {
		_ = a.proxySrv.Close()
	}
	_ = os.Remove(a.runtimePath)
	log.Printf("shutdown: cleanup finished in %s", time.Since(t0))
}

func (a *App) OpenUI() {
	openAppWindow(fmt.Sprintf("http://127.0.0.1:%d/", a.apiPort), filepath.Join(a.dataDir, "ui-profile"))
}
