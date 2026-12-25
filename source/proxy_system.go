package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"
)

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

func (a *App) proxyAddr() string {
	return "127.0.0.1:" + itoa(a.proxyPort)
}

const proxyBypassList = "<local>;localhost;127.*;[::1];10.*;192.168.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;*.local"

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
