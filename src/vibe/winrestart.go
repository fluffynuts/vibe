package main

import (
	"errors"
	"strings"
	"unicode/utf8"

	"vibe/internal/winfeatures"
)

// rebootDue is windowsRebootDue, apart for tests: whether Windows has a restart pending, for anything (it can't say what for).
var rebootDue = windowsRebootDue

// warnIfRebootDue warns, before a sandbox's VM starts, that Windows has a restart pending, and lets the start go on: the
// hypervisor features need one once switched on, and a start before it failed on sbx's hypervisor error, which doesn't say why
// (a Windows VM, 2026-12-09); but it may be for something else (an update), so nothing is refused for it, and the warning says
// it may be, rather than claim the features: that was a false alarm at every start on a machine whose features were long on.
func warnIfRebootDue() {
	if rebootDue() {
		noteWarning("WARNING: Windows has a restart pending (it doesn't say what for). If it is for the hypervisor features sbx needs, sbx can't start a sandbox until Windows has restarted: starting anyway; if it fails, restart Windows (" + fullRestart + ")")
	}
}

// fullRestart is how to restart Windows so that it counts: with Fast Startup on (Windows' default), Shut down hibernates
// Windows rather than ending it, and what waits on a restart stays pending (a VM shut down and started again still had it).
const fullRestart = "Restart, not Shut down, which with Windows' Fast Startup doesn't count; or run: shutdown /s /t 0"

// fullRestartBanner is fullRestart as a banner's lines.
var fullRestartBanner = []string{"Use Restart: Shut down doesn't count while Fast Startup is on", "(or run: shutdown /s /t 0)"}

// rebootAdvice is what a sandbox's start or create that failed adds while Windows has a restart pending, "" otherwise.
func rebootAdvice() string {
	if rebootDue() {
		return " — Windows has a restart pending: restart it (" + fullRestart + "), then try again"
	}
	return ""
}

// endWithBannerIfRestartPending ends err, a sandbox's start or create that failed, while Windows has a restart pending, with the
// banner saying to restart it, as the last thing said: a line saying so was lost among sbx's own, and the banner sat above the
// kept kit's lines and vibe's own "exit status 1" (a Windows VM, 2026-12-09). err comes back marked as said already (see
// errorToSay), so vibe exits failing without saying it after the banner; its words still reach a page's log.
func endWithBannerIfRestartPending(err error) error {
	if err == nil || !rebootDue() {
		return err
	}
	sayBanner(append([]string{"WARNING", "sbx couldn't start the sandbox: Windows has a restart pending", "Restart Windows, then try again"}, fullRestartBanner...)...)
	return saidAlready{err}
}

// saidAlready is an error whose cause has been said, in full, before vibe exits.
type saidAlready struct{ error }

func (s saidAlready) Unwrap() error { return s.error }

// errorToSay is what vibe says of err as it exits failing: "" for one said already.
func errorToSay(err error) string {
	var said saidAlready
	if errors.As(err, &said) {
		return ""
	}
	return err.Error()
}

// sayBanner says lines in a red banner (see banner), with a blank line either side.
func sayBanner(lines ...string) {
	note("")
	for _, line := range banner(lines...) {
		noteAs(line, paint(colorAlert, line))
	}
}

// remindToRestart ends --install, when the features it switched on need Windows restarted, by saying so again, in a red
// banner: said only where they were switched on, it scrolled away under what came after (sbx's own install).
func remindToRestart(due bool) {
	if !due {
		return
	}
	sayBanner(
		"WARNING",
		"Restart Windows before using vibe",
		"vibe switched on "+strings.Join(winfeatures.Required, " and ")+",",
		"which sbx needs to start a sandbox: they only work after a restart",
		fullRestartBanner[0], fullRestartBanner[1],
	)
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
