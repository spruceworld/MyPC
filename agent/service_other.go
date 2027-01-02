//go:build !windows

package main

import (
	"context"
	"errors"
	"time"
)

var errNoService = errors.New("the MyPC service exists only on Windows")

func runService()                                                     {}
func installService() error                                           { return errNoService }
func uninstallService() error                                         { return errNoService }
func stopService()                                                    {}
func serviceInstalled() bool                                          { return false }
func servicePaths() Paths                                             { p, _ := defaultPaths(); return p }
func runServiceWorker(context.Context, Paths) error                   { return errNoService }
func runHelper()                                                      {}
func ensureHelper()                                                   {}
func pairThroughService(string) (Config, error)                       { return Config{}, errNoService }
func askService(ipcMsg, time.Duration, time.Duration) (ipcMsg, error) { return ipcMsg{}, errNoService }
