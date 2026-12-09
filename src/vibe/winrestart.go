package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"vibe/internal/fscopy"
	"vibe/internal/winfeatures"
)

// windowsRestartMarker, under ~/.vibe, holds when vibe switched on the Windows features sbx's VMs need while Windows had yet to
// restart for them: until it has, anything that would start a VM says to restart it (see restartStillPending).
const windowsRestartMarker = ".windows-restart-pending"

func pendingRestartPath(vibeHome string) string { return filepath.Join(vibeHome, windowsRestartMarker) }
func featuresEnabledPath(vibeHome string) string {
	return filepath.Join(vibeHome, windowsFeaturesMarker)
}

// noteRestartPending records that the features were switched on at when, and need Windows restarted.
func noteRestartPending(vibeHome string, when time.Time) {
	fscopy.WriteWhole(pendingRestartPath(vibeHome), []byte(when.UTC().Format(time.RFC3339)+"\n"))
}

// restartStillPending says to restart Windows when vibe switched the features on after Windows last started (booted): sbx's
// VM would fail to start on a hypervisor error, which doesn't say why (a Windows VM, 2026-12-09). Once Windows has started
// since, the note is dropped and the features recorded as on.
func restartStillPending(vibeHome string, booted time.Time) error {
	raw, err := fscopy.ReadFile(pendingRestartPath(vibeHome))
	if err != nil {
		return nil
	}
	enabled, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw)))
	if err == nil && booted.Before(enabled) {
		return fmt.Errorf("Windows hasn't restarted since vibe switched on %s (%s), and sbx can't start a sandbox until it has: restart Windows, then try again",
			strings.Join(winfeatures.Required, " and "), enabled.Local().Format("2006-01-02 15:04"))
	}
	os.Remove(pendingRestartPath(vibeHome))
	fscopy.WriteWholeMode(featuresEnabledPath(vibeHome), nil, 0o644)
	return nil
}

// remindToRestart ends --install, when the features it switched on need Windows restarted, by saying so again, in a red
// banner: said only where they were switched on, it scrolled away under what came after (sbx's own install).
func remindToRestart(due bool) {
	if !due {
		return
	}
	note("")
	for _, line := range banner(
		"WARNING",
		"Restart Windows before using vibe",
		"vibe switched on "+strings.Join(winfeatures.Required, " and ")+",",
		"which sbx needs to start a sandbox: they only work after a restart",
	) {
		noteAs(line, paint(colorAlert, line))
	}
	note("")
}

// bannerMargin is the space either side of a banner's widest line.
const bannerMargin = 4

// banner is lines in a box of = and |, each centred (an odd space over going after it), for what mustn't be missed.
func banner(lines ...string) []string {
	width := 0
	for _, l := range lines {
		width = max(width, utf8.RuneCountInString(l))
	}
	width += 2 * bannerMargin
	edge := strings.Repeat("=", width+2)
	out := []string{edge}
	for _, l := range lines {
		pad := width - utf8.RuneCountInString(l)
		out = append(out, "|"+strings.Repeat(" ", pad/2)+l+strings.Repeat(" ", pad-pad/2)+"|")
	}
	return append(out, edge)
}
