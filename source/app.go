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

	// Cached process-level facts so /api/state polling stays cheap.
	exeMB       float64
	edgeOK      bool
	autoStartOn atomic.Bool
	memMu       sync.Mutex
	memCached   float64
	memCachedAt time.Time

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

	// Reused HTTP client for list downloads (rebuilt only if upstream changes).
	fetchMu       sync.Mutex
	fetchClient   *http.Client
	fetchUpstream string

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
	if exe, err := os.Executable(); err == nil {
		if st, serr := os.Stat(exe); serr == nil {
			a.exeMB = float64(st.Size()) / (1024 * 1024)
		}
	}
	a.edgeOK = edgeAvailable()
	a.autoStartOn.Store(isAutoStartEnabled())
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
