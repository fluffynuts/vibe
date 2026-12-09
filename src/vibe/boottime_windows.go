//go:build windows

package main

import (
	"time"

	"golang.org/x/sys/windows"
)

// machineBootTime is when Windows last started: now, less how long it has been up.
func machineBootTime() time.Time {
	return time.Now().Add(-windows.DurationSinceBoot())
}
