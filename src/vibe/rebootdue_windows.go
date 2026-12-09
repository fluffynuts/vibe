//go:build windows

package main

import "golang.org/x/sys/windows/registry"

// windowsRebootDue says whether Windows has a restart due for changes to its components, as switching on an optional feature
// leaves it: the key Windows' servicing stack keeps while one is, which anyone may read.
func windowsRebootDue() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}
