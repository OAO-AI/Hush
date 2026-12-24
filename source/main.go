package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"
)

func main() {
	var (
		dataDirFlag = flag.String("data-dir", "", "data directory (default: Hush-data beside the executable)")
		apiPort     = flag.Int("api-port", 17890, "local dashboard port")
		proxyPort   = flag.Int("proxy-port", 17891, "local proxy port")
		noBrowser   = flag.Bool("no-browser", false, "do not open the app window")
		noTray      = flag.Bool("no-tray", false, "do not create the tray icon")
		noSysProxy  = flag.Bool("no-system-proxy", false, "safe mode: never read or change Windows proxy settings")
		minimized   = flag.Bool("minimized", false, "start in the tray without opening the window")
		noSingle    = flag.Bool("no-single-instance", false, "allow multiple instances (testing)")
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()
	if *showVersion {
		fmt.Println(appName + " " + appVersion)
		return
	}

	dataDir, err := resolveDataDir(*dataDirFlag)
	if err != nil {
		fatalDialog("Hush 无法准备数据目录：\n" + err.Error())
		return
	}
	closeLog := initLogging(dataDir)
	defer closeLog()
	cleanUiCache(filepath.Join(dataDir, "ui-profile"), 1)
	defer func() {
		if r := recover(); r != nil {
			log.Printf("FATAL panic: %v\n%s", r, debug.Stack())
			closeLog()
			os.Exit(2)
		}
	}()
	log.Printf("%s %s starting; data=%s api=%d proxy=%d safe=%v", appName, appVersion, dataDir, *apiPort, *proxyPort, *noSysProxy)

	if !*noSingle && !*noSysProxy {
		ok, err := acquireSingleInstance()
		if err != nil {
			log.Printf("single-instance check failed: %v", err)
		} else if !ok {
			// Another Hush owns the mutex: bring its window forward instead.
			if p := findRunningAPI(dataDir); p > 0 {
				if !*noBrowser {
					openAppWindow(fmt.Sprintf("http://127.0.0.1:%d/", p), filepath.Join(dataDir, "ui-profile"))
				}
				return
			}
			fatalDialog("Hush 已在运行，但本地界面服务暂时没有响应。\n请稍候再试，或在任务管理器中结束 Hush.exe 后重新启动。")
			return
		}
	}

	opts := Options{
		DataDir:       dataDir,
		APIPort:       *apiPort,
		ProxyPort:     *proxyPort,
		NoBrowser:     *noBrowser,
		NoTray:        *noTray,
		NoSystemProxy: *noSysProxy,
		Minimized:     *minimized,
		ExitFunc:      func() { os.Exit(0) },
	}
	app, err := NewApp(opts)
	if err != nil {
		log.Printf("init failed: %v", err)
		fatalDialog("Hush 启动失败：\n" + err.Error())
		return
	}
	if err := app.Start(); err != nil {
		log.Printf("start failed: %v", err)
		fatalDialog("Hush 启动失败：\n" + err.Error())
		return
	}
	log.Printf("started: api=%d proxy=%d filtering=%v", app.apiPort, app.proxyPort, app.Filtering())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	app.Shutdown()
}

// goGuarded runs fn in a new goroutine and logs any panic instead of letting
// it terminate the whole process silently (GUI builds have no console).
func goGuarded(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic in %s: %v\n%s", name, r, debug.Stack())
			}
		}()
		fn()
	}()
}

func resolveDataDir(explicit string) (string, error) {
	dir := explicit
	if dir == "" {
		dir = os.Getenv("HUSH_DATA_DIR")
	}
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		if err := ensureWritableDir(abs); err != nil {
			return "", fmt.Errorf("数据目录不可写：%w", err)
		}
		return abs, nil
	}
	exe, err := os.Executable()
	if err == nil {
		portable := filepath.Join(filepath.Dir(exe), "Hush-data")
		if err := ensureWritableDir(portable); err == nil {
			return portable, nil
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		fallback := filepath.Join(local, "Hush", "data")
		if err := ensureWritableDir(fallback); err == nil {
			return fallback, nil
		}
	}
	return "", errors.New("找不到可写的数据目录，请使用 --data-dir 指定")
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".hush-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

func initLogging(dataDir string) func() {
	path := filepath.Join(dataDir, "hush.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1500*1024 {
		old := path + ".old"
		_ = os.Remove(old)
		_ = os.Rename(path, old)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.SetOutput(io.Discard)
		return func() {}
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if os.Getenv("HUSH_LOG_STDERR") == "1" {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	} else {
		log.SetOutput(f)
	}
	return func() { _ = f.Close() }
}

func readRuntimeInfo(dataDir string) (runtimeInfo, error) {
	var rt runtimeInfo
	raw, err := os.ReadFile(filepath.Join(dataDir, "runtime.json"))
	if err != nil {
		return rt, err
	}
	err = json.Unmarshal(raw, &rt)
	return rt, err
}

func isHushHealthy(port int) bool {
	if port <= 0 {
		return false
	}
	client := &http.Client{
		Timeout:   700 * time.Millisecond,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v struct {
		App string `json:"app"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&v) != nil {
		return false
	}
	return v.App == "hush"
}

func findRunningAPI(dataDir string) int {
	if rt, err := readRuntimeInfo(dataDir); err == nil && isHushHealthy(rt.APIPort) {
		return rt.APIPort
	}
	for p := 17890; p <= 17900; p++ {
		if isHushHealthy(p) {
			return p
		}
	}
	return 0
}
