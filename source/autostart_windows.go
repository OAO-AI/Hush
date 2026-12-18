//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

func isAutoStartEnabled() bool {
	h, err := regOpenKey(runKeyPath, keyQueryValue)
	if err != nil {
		return false
	}
	defer regCloseKey(h)
	v, err := regQueryValue(h, autoStartValueName)
	if err != nil || !v.Present {
		return false
	}
	return strings.TrimSpace(v.StringValue()) != ""
}

func setAutoStart(enabled bool) error {
	h, err := regCreateKey(runKeyPath)
	if err != nil {
		return err
	}
	defer regCloseKey(h)
	if !enabled {
		return regSetValue(h, autoStartValueName, RegValue{})
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = filepath.Clean(exe)
	cmd := `"` + exe + `" --minimized`
	return regSetValue(h, autoStartValueName, newRegString(cmd))
}
