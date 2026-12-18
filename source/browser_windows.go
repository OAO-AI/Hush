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
			"--disable-features=msEdgeFirstRunExperience,msEdgeSidebarV2",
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

func openFolder(path string) error {
	cmd := exec.Command("explorer.exe", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
