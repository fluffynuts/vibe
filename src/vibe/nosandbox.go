package main

import (
	"fmt"
	"os"
	"sync/atomic"

	"vibe/internal/layout"
)

// toldNoSandbox is set when a favourite headless start has said there is no sandbox here yet, as it decided the mode: the
// create after it doesn't say it again.
var toldNoSandbox atomic.Bool

// noSandboxNotice is what a start says in a folder whose sandbox isn't there (never made, or removed by a rebuild that failed),
// as it is about to make one, asking its profile's questions first: plain for the page's log, and in red as the terminal shows
// it. Without it the questions read as a setup from scratch (a Windows VM, 2026-12-09).
func noSandboxNotice(lay layout.Layout, name, profile string) (plain, shown string) {
	plain = fmt.Sprintf("there's no sandbox '%s' here: making it", name)
	if _, err := os.Stat(lay.ProfileDir(profile)); err == nil {
		plain += fmt.Sprintf(" from its profile '%s', whose choices are asked again to confirm", profile)
	}
	return plain, paint(colorAlert, plain)
}
