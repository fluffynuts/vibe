//go:build !windows

package main

// windowsRebootDue is only asked on Windows (see windowsRestartCheck).
func windowsRebootDue() bool { return false }
