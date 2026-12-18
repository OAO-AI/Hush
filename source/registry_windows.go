//go:build windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyQueryValue   = uint32(0x0001)
	keySetValue     = uint32(0x0002)
	keyCreateKey    = uint32(0x0004)

	regSZ    = uint32(1)
	regDWORD = uint32(4)

	errFileNotFound = syscall.Errno(2)

	internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	runKeyPath          = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName  = "Hush"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

// RegValue is a lossless snapshot of one registry value.
type RegValue struct {
	Present bool   `json:"present"`
	Type    uint32 `json:"type,omitempty"`
	Data    []byte `json:"data,omitempty"`
}

func newRegString(s string) RegValue {
	u, _ := syscall.UTF16FromString(s) // includes NUL
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return RegValue{Present: true, Type: regSZ, Data: b}
}

func newRegDWORD(v uint32) RegValue {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return RegValue{Present: true, Type: regDWORD, Data: b}
}

func (v RegValue) StringValue() string {
	if !v.Present || len(v.Data) < 2 {
		return ""
	}
	u := make([]uint16, 0, len(v.Data)/2)
	for i := 0; i+1 < len(v.Data); i += 2 {
		c := binary.LittleEndian.Uint16(v.Data[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return syscall.UTF16ToString(u)
}

func (v RegValue) DWORDValue() (uint32, bool) {
	if !v.Present || len(v.Data) < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(v.Data[:4]), true
}

func regOpenKey(path string, access uint32) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h uintptr
	r0, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(p)), 0, uintptr(access), uintptr(unsafe.Pointer(&h)))
	if r0 != 0 {
		return 0, syscall.Errno(r0)
	}
	return h, nil
}

func regCreateKey(path string) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h uintptr
	var disp uint32
	r0, _, _ := procRegCreateKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(p)),
		0, 0, 0,
		uintptr(keyQueryValue|keySetValue),
		0,
		uintptr(unsafe.Pointer(&h)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if r0 != 0 {
		return 0, syscall.Errno(r0)
	}
	return h, nil
}

func regCloseKey(h uintptr) {
	if h != 0 {
		procRegCloseKey.Call(h)
	}
}

func regQueryValue(h uintptr, name string) (RegValue, error) {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return RegValue{}, err
	}
	var typ uint32
	var size uint32
	r0, _, _ := procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r0 == uintptr(errFileNotFound) {
		return RegValue{}, nil
	}
	if r0 != 0 && r0 != 234 { // ERROR_MORE_DATA
		return RegValue{}, syscall.Errno(r0)
	}
	buf := make([]byte, size)
	if size > 0 {
		r0, _, _ = procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		if r0 != 0 && r0 != 234 {
			return RegValue{}, syscall.Errno(r0)
		}
		if int(size) < len(buf) {
			buf = buf[:size]
		}
	}
	return RegValue{Present: true, Type: typ, Data: buf}, nil
}

func regSetValue(h uintptr, name string, val RegValue) error {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	if !val.Present {
		r0, _, _ := procRegDeleteValueW.Call(h, uintptr(unsafe.Pointer(np)))
		if r0 != 0 && r0 != uintptr(errFileNotFound) {
			return syscall.Errno(r0)
		}
		return nil
	}
	var ptr uintptr
	if len(val.Data) > 0 {
		ptr = uintptr(unsafe.Pointer(&val.Data[0]))
	}
	r0, _, _ := procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(np)), 0, uintptr(val.Type), ptr, uintptr(len(val.Data)))
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}

func regSetString(h uintptr, name, value string) error {
	return regSetValue(h, name, newRegString(value))
}

func regSetDWORD(h uintptr, name string, value uint32) error {
	return regSetValue(h, name, newRegDWORD(value))
}

// ProxyBackup is persisted before system proxy changes so an unclean exit
// can be recovered on the next launch.
type ProxyBackup struct {
	Original  RegBackup `json:"original"`
	OwnProxy  string    `json:"own_proxy"`
	Upstream  string    `json:"upstream,omitempty"`
	CreatedAt string    `json:"created_at"`
}

type RegBackup struct {
	ProxyEnable   RegValue `json:"proxy_enable"`
	ProxyServer   RegValue `json:"proxy_server"`
	ProxyOverride RegValue `json:"proxy_override"`
	AutoConfigURL RegValue `json:"auto_config_url"`
}

type proxySettings struct {
	ProxyEnable   bool
	ProxyServer   string
	ProxyOverride string
	AutoConfigURL string
}

func readProxyBackup() (RegBackup, error) {
	h, err := regOpenKey(internetSettingsKey, keyQueryValue)
	if err != nil {
		return RegBackup{}, fmt.Errorf("打开 Internet Settings 失败: %w", err)
	}
	defer regCloseKey(h)
	var b RegBackup
	if b.ProxyEnable, err = regQueryValue(h, "ProxyEnable"); err != nil {
		return b, err
	}
	if b.ProxyServer, err = regQueryValue(h, "ProxyServer"); err != nil {
		return b, err
	}
	if b.ProxyOverride, err = regQueryValue(h, "ProxyOverride"); err != nil {
		return b, err
	}
	if b.AutoConfigURL, err = regQueryValue(h, "AutoConfigURL"); err != nil {
		return b, err
	}
	return b, nil
}

func (b RegBackup) settings() proxySettings {
	en, _ := b.ProxyEnable.DWORDValue()
	return proxySettings{
		ProxyEnable:   en != 0,
		ProxyServer:   b.ProxyServer.StringValue(),
		ProxyOverride: b.ProxyOverride.StringValue(),
		AutoConfigURL: b.AutoConfigURL.StringValue(),
	}
}

func readCurrentProxySettings() (proxySettings, error) {
	b, err := readProxyBackup()
	if err != nil {
		return proxySettings{}, err
	}
	return b.settings(), nil
}

func writeOwnedProxy(own string, bypass string) error {
	h, err := regOpenKey(internetSettingsKey, keyQueryValue|keySetValue)
	if err != nil {
		return fmt.Errorf("打开 Internet Settings（写入）失败: %w", err)
	}
	defer regCloseKey(h)
	if err := regSetString(h, "ProxyServer", own); err != nil {
		return err
	}
	if err := regSetString(h, "ProxyOverride", bypass); err != nil {
		return err
	}
	if err := regSetValue(h, "AutoConfigURL", RegValue{}); err != nil {
		return err
	}
	if err := regSetDWORD(h, "ProxyEnable", 1); err != nil {
		return err
	}
	notifyProxyChanged()
	return nil
}

// restoreProxyValues writes the original values back in full. Order matters
// slightly: configure the server first and enable the proxy last.
func restoreProxyValues(orig RegBackup) error {
	h, err := regOpenKey(internetSettingsKey, keyQueryValue|keySetValue)
	if err != nil {
		return fmt.Errorf("打开 Internet Settings（恢复）失败: %w", err)
	}
	defer regCloseKey(h)
	if err := regSetValue(h, "ProxyServer", orig.ProxyServer); err != nil {
		return err
	}
	if err := regSetValue(h, "ProxyOverride", orig.ProxyOverride); err != nil {
		return err
	}
	if err := regSetValue(h, "AutoConfigURL", orig.AutoConfigURL); err != nil {
		return err
	}
	if err := regSetValue(h, "ProxyEnable", orig.ProxyEnable); err != nil {
		return err
	}
	notifyProxyChanged()
	return nil
}

func notifyProxyChanged() {
	wininet := syscall.NewLazyDLL("wininet.dll")
	internetSetOption := wininet.NewProc("InternetSetOptionW")
	const (
		internetOptionSettingsChanged = 39
		internetOptionRefresh         = 37
	)
	internetSetOption.Call(0, internetOptionSettingsChanged, 0, 0)
	internetSetOption.Call(0, internetOptionRefresh, 0, 0)
}

// upstreamFromBackup extracts an existing HTTP proxy to chain through.
// SOCKS-only settings are ignored (Hush then connects directly) and its
// original settings are still restored untouched when protection stops.
func upstreamFromBackup(b RegBackup, ownProxy string) string {
	s := b.settings()
	if !s.ProxyEnable || s.ProxyServer == "" {
		return ""
	}
	raw := s.ProxyServer
	candidate := ""
	if !strings.Contains(raw, "=") {
		candidate = raw
	} else {
		vals := map[string]string{}
		for _, part := range strings.Split(raw, ";") {
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			k = strings.ToLower(strings.TrimSpace(k))
			if k != "" {
				vals[k] = strings.TrimSpace(v)
			}
		}
		for _, k := range []string{"https", "http"} {
			if v := vals[k]; v != "" {
				candidate = v
				break
			}
		}
	}
	candidate = strings.TrimSpace(candidate)
	if candidate == "" || strings.Contains(strings.ToLower(candidate), "socks") {
		return ""
	}
	candidate = trimPrefixFold(candidate, "http://")
	candidate = trimPrefixFold(candidate, "https://")
	candidate = strings.TrimRight(candidate, "/")
	if candidate == "" || strings.Contains(candidate, "@") || strings.Contains(candidate, "/") {
		return ""
	}
	ownHostPort := strings.TrimPrefix(strings.TrimPrefix(ownProxy, "http://"), "https://")
	if strings.EqualFold(candidate, ownHostPort) || strings.EqualFold(candidate, "127.0.0.1"+portSuffix(ownHostPort)) {
		return ""
	}
	return candidate
}

func trimPrefixFold(s, prefix string) string {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):]
	}
	return s
}

func portSuffix(hostport string) string {
	i := strings.LastIndex(hostport, ":")
	if i < 0 {
		return ""
	}
	return hostport[i:]
}

func isOurProxyActive(ownProxy string) bool {
	s, err := readCurrentProxySettings()
	if err != nil {
		return false
	}
	return s.ProxyEnable && strings.EqualFold(strings.TrimSpace(s.ProxyServer), strings.TrimSpace(ownProxy)) && s.AutoConfigURL == ""
}

func backupToJSON(b *ProxyBackup) ([]byte, error) { return json.MarshalIndent(b, "", "  ") }
