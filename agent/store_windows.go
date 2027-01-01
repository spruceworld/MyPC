//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"
)

var procGetCurrentPackageFullName = kernel32.NewProc("GetCurrentPackageFullName")

var (
	packagedOnce sync.Once
	packaged     bool
)

// isPackaged reports whether this process runs from an MSIX package (the
// Microsoft Store build). Unpackaged processes get APPMODEL_ERROR_NO_PACKAGE.
func isPackaged() bool {
	packagedOnce.Do(func() {
		if procGetCurrentPackageFullName.Find() != nil {
			return // Windows 7/8: no packages
		}
		var n uint32
		r, _, _ := procGetCurrentPackageFullName.Call(uintptr(unsafe.Pointer(&n)), 0)
		const errorInsufficientBuffer, appmodelErrorNoPackage = 122, 15700
		packaged = r == errorInsufficientBuffer || (r == 0 && n > 0)
		_ = appmodelErrorNoPackage
	})
	return packaged
}

// launchTarget is what autostart and the wake task should run. A packaged
// exe can't be started from its install folder by path, so the Store build
// goes through its app execution alias.
func launchTarget(p Paths) string {
	if isPackaged() {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WindowsApps\mypc.exe`)
	}
	return p.Binary
}

func openDashboard(cfg Config) {
	site := strings.TrimRight(firstNonEmpty(cfg.SiteURL, siteURL), "/")
	if site != "" {
		_ = shellOpen(site+"/dashboard", "")
	}
}
