package main

import (
	"errors"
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

// errRestartDue is a refusal to start a VM while Windows has yet to restart for the features vibe switched on: one a person
// at a terminal may start past (see startAnyway).
var errRestartDue = errors.New("restart due")

// startAnyway is err, a VM check's refusal, unless it is a restart due and the user, asked (ask nil: no one to ask), says to
// start anyway: Windows' word can be wrong too, and vibe shouldn't strand anyone on it. A sandbox that starts then clears the
// note (sandboxStartedSoFeaturesWork). Any other reason a VM can't start isn't asked about.
func startAnyway(err error, ask func(question string) bool) error {
	if !errors.Is(err, errRestartDue) || ask == nil {
		return err
	}
	if !ask("Windows says it still has to restart for the features sbx needs. Start anyway (if it can't, restart Windows)?") {
		return err
	}
	note("starting anyway: if sbx can't start its VM, restart Windows and try again")
	return nil
}

// vmCheckOrAsk is vmCheck for a start on a terminal, whose user may start past a restart due.
func vmCheckOrAsk() error {
	var ask func(string) bool
	if interactive() {
		ask = func(q string) bool { return confirmDefault(false, false, q) }
	}
	return startAnyway(vmCheck(), ask)
}

// sandboxStartedSoFeaturesWork is called when a sandbox has started: the features its VM needs work, however it came to start
// (the user starting past a restart due, say), so a note of a restart due is out of date.
func sandboxStartedSoFeaturesWork(vibeHome string) {
	if _, err := os.Stat(pendingRestartPath(vibeHome)); err != nil {
		return
	}
	os.Remove(pendingRestartPath(vibeHome))
	fscopy.WriteWholeMode(featuresEnabledPath(vibeHome), nil, 0o644)
}

// restartStillPending says to restart Windows when vibe switched the features on and Windows still has a restart due for them
// (rebootDue, Windows' own word: see windowsRebootDue): sbx's VM would fail to start on a hypervisor error, which doesn't say
// why (a Windows VM, 2026-12-09). Not a comparison of times: that VM's clock was 10 hours out when the features went on, and
// once it was set right every boot looked older than them. A restart due for something else (an update) isn't vibe's to
// stop a sandbox for, so only vibe's own note leads here. Once no restart is due, the note goes and the features are recorded
// as on.
func restartStillPending(vibeHome string, rebootDue bool) error {
	if _, err := os.Stat(pendingRestartPath(vibeHome)); err != nil {
		return nil
	}
	if rebootDue {
		return fmt.Errorf("%w: Windows hasn't restarted since vibe switched on %s, and sbx can't start a sandbox until it has: restart Windows, then try again "+
			"(should it have restarted already, start from a terminal and answer yes to starting anyway, or delete %s)",
			errRestartDue, strings.Join(winfeatures.Required, " and "), pendingRestartPath(vibeHome))
	}
	sandboxStartedSoFeaturesWork(vibeHome)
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
