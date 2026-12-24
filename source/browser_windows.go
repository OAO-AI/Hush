//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procEnumWindows     = modUser32.NewProc("EnumWindows")
	procIsWindowVisible = modUser32.NewProc("IsWindowVisible")
	procGetWindowTextW  = modUser32.NewProc("GetWindowTextW")
	procGetClassNameW   = modUser32.NewProc("GetClassNameW")
	procIsIconic        = modUser32.NewProc("IsIconic")
	procShowWindow      = modUser32.NewProc("ShowWindow")
	procSendMessageW    = modUser32.NewProc("SendMessageW")
	procGetDpiForSystem = modUser32.NewProc("GetDpiForSystem")
	procGetWindowRect   = modUser32.NewProc("GetWindowRect")
	procMonitorFromWindow = modUser32.NewProc("MonitorFromWindow")
	procSetWindowPos      = modUser32.NewProc("SetWindowPos")
	enumWindowsCallback = syscall.NewCallback(enumUIWindowProc)
	uiWindowMu          sync.Mutex // serializes open/focus so rapid clicks cannot spawn two windows
	uiWindowFound       uintptr
	uiIconsOnce         sync.Once
	uiWatcherOnce       sync.Once
	uiIconSmall         uintptr
	uiIconBig           uintptr
)

const (
	wmGetIcon = 0x007F
	wmSetIcon = 0x0080
)

// applyHushWindowIcons gives the Edge app window pixel-exact HICONs from our
// multi-size ICO. Chromium only sets a 32 px "big" icon built from a 16 px
// favicon raster, which Windows then scales to the 24 px taskbar button and
// looks blurry. Replacing the window icons directly avoids that pipeline.
func applyHushWindowIcons(hwnd uintptr) {
	uiIconsOnce.Do(func() {
		small := 16
		if v, _, _ := procGetSystemMetrics.Call(49); v >= 16 && v <= 256 { // SM_CXSMICON
			small = int(v)
		}
		dpi := 96
		if v, _, _ := procGetDpiForSystem.Call(); v >= 96 {
			dpi = int(v)
		}
		// Windows 11 taskbar buttons draw app icons at 24 px per 100% scale.
		big := (24*dpi + 48) / 96
		if big < 16 {
			big = 16
		}
		uiIconSmall, _ = createIconSized(iconICOData, small)
		if big == small {
			uiIconBig = uiIconSmall
		} else {
			uiIconBig, _ = createIconSized(iconICOData, big)
		}
	})
	if hwnd == 0 {
		return
	}
	if uiIconSmall != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, 0, uiIconSmall)
	}
	if uiIconBig != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, 1, uiIconBig)
	}
}

// watchHushWindowIcons re-applies the icons if Chromium resets them again
// after a favicon/title update.
func watchHushWindowIcons() {
	for {
		time.Sleep(1500 * time.Millisecond)
		hwnd := findHushWindow()
		if hwnd == 0 {
			continue
		}
		curSmall, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, 0, 0)
		curBig, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, 1, 0)
		if uiIconSmall != 0 && curSmall != uiIconSmall {
			procSendMessageW.Call(hwnd, wmSetIcon, 0, uiIconSmall)
		}
		if uiIconBig != 0 && curBig != uiIconBig {
			procSendMessageW.Call(hwnd, wmSetIcon, 1, uiIconBig)
		}
	}
}

func findEdge() string {
	candidates := []string{}
	if v := os.Getenv("ProgramFiles(x86)"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	if v := os.Getenv("ProgramFiles"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func edgeAvailable() bool { return findEdge() != "" }

// isHushWindowTitle reports whether a browser window title belongs to the
// Hush dashboard page ("Hush — 安静地上网" before the SPA boots, then
// "<view> · Hush" once app.js updates document.title).
func isHushWindowTitle(title string) bool {
	return strings.HasPrefix(title, "Hush — 安静地上网") || strings.Contains(title, " · Hush")
}

func enumUIWindowProc(hwnd, _ uintptr) uintptr {
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	var cls [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&cls[0])), uintptr(len(cls)))
	if n == 0 {
		return 1
	}
	if !strings.HasPrefix(syscall.UTF16ToString(cls[:n]), "Chrome_WidgetWin_") {
		return 1
	}
	var buf [256]uint16
	m, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if m == 0 {
		return 1
	}
	if isHushWindowTitle(syscall.UTF16ToString(buf[:m])) {
		uiWindowFound = hwnd
		return 0
	}
	return 1
}

func findHushWindow() uintptr {
	uiWindowFound = 0
	procEnumWindows.Call(enumWindowsCallback, 0)
	return uiWindowFound
}

// focusHushWindow brings an existing Hush window to the foreground. It
// returns false when no such window is open.
func focusHushWindow() bool {
	hwnd := findHushWindow()
	if hwnd == 0 {
		return false
	}
	if ic, _, _ := procIsIconic.Call(hwnd); ic != 0 {
		procShowWindow.Call(hwnd, 9) // SW_RESTORE
	} else {
		procShowWindow.Call(hwnd, 5) // SW_SHOW
	}
	applyHushWindowIcons(hwnd)
	uiWatcherOnce.Do(func() { go watchHushWindowIcons() })
	procSetForegroundWindow.Call(hwnd)
	return true
}

// openAppWindow shows Hush in Edge's chromeless app mode using an isolated
// profile stored inside Hush's own data directory. No Electron runtime.
// Only one Hush window is kept: if one already exists it is brought to the
// foreground instead of launching another Edge app window.
func openAppWindow(url, profileDir string) {
	uiWindowMu.Lock()
	defer uiWindowMu.Unlock()
	if focusHushWindow() {
		return
	}
	if edge := findEdge(); edge != "" {
		_ = os.MkdirAll(profileDir, 0o755)
		cmd := exec.Command(edge,
			"--app="+url,
			"--user-data-dir="+profileDir,
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-sync",
			"--disable-background-mode",
			"--no-service-autorun",
			"--disable-component-update",
			"--disable-background-networking",
			"--disable-domain-reliability",
			"--no-pings",
			"--disable-client-side-phishing-detection",
			"--disable-extensions",
			"--disk-cache-size=20971520",
			"--media-cache-size=10485760",
			"--disable-features=msEdgeFirstRunExperience,msEdgeSidebarV2,OptimizationHints",
			"--window-size=1320,860",
		)
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
			uiWatcherOnce.Do(func() { go watchHushWindowIcons() })
			// Hold the lock until the new window actually exists so that a
			// second click arriving mid-launch finds and focuses it instead of
			// spawning a duplicate window.
			for i := 0; i < 40; i++ {
				time.Sleep(125 * time.Millisecond)
				if hwnd := findHushWindow(); hwnd != 0 {
					applyHushWindowIcons(hwnd)
					centerHushWindow(hwnd)
					time.Sleep(120 * time.Millisecond)
					centerHushWindow(hwnd)
					return
				}
			}
			return
		}
	}
	// Fallback: default browser (normal tab).
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// centerHushWindow moves a freshly created Hush window to the centre of the
// work area of the monitor it sits on, keeping Chromium's window size.
func centerHushWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var rc mnuRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return
	}
	w := rc.right - rc.left
	h := rc.bottom - rc.top
	if w <= 0 || h <= 0 {
		return
	}
	const monitorDefaultToNearest = 2
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if mon == 0 {
		return
	}
	var mi mnuMonitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := mnuProcGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	wa := mi.rcWork
	if wa.right <= wa.left || wa.bottom <= wa.top {
		return
	}
	x := wa.left + (wa.right-wa.left-w)/2
	y := wa.top + (wa.bottom-wa.top-h)/2
	if x < wa.left {
		x = wa.left
	}
	if y < wa.top {
		y = wa.top
	}
	const swpNoSize = 0x0001
	const swpNoZOrder = 0x0004
	const swpNoActivate = 0x0010
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// closeHushWindows asks any open Hush UI window to close and waits briefly for
// it to disappear. Called during Shutdown so quitting from the tray also closes
// the front-end Edge app window.
func closeHushWindows() {
	deadline := time.Now().Add(900 * time.Millisecond)
	posted := map[uintptr]bool{}
	for {
		hwnd := findHushWindow()
		if hwnd == 0 {
			return
		}
		if !posted[hwnd] {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
			posted[hwnd] = true
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
}

func openFolder(path string) error {
	cmd := exec.Command("explorer.exe", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
