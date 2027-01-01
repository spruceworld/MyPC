//go:build !windows

package main

const exitRemoved = 3

func supervised() bool     { return false }
func superviseAgent(Paths) {}
func watchParent(int)      {}
