//go:build !windows

package main

// windowsRebootDue is false off Windows, which alone has restarts pending for its features (see warnIfRebootDue).
func windowsRebootDue() bool { return false }
