//go:build !windows

package main

import "time"

// machineBootTime is only asked on Windows (see windowsRestartCheck).
func machineBootTime() time.Time { return time.Time{} }
