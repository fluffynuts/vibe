package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// rebootDueIs stands in for Windows saying whether it has a restart pending.
func rebootDueIs(t *testing.T, due bool) {
	t.Helper()
	old := rebootDue
	t.Cleanup(func() { rebootDue = old })
	rebootDue = func() bool { return due }
}

// A sandbox's VM needs the hypervisor features, which need Windows restarted once switched on; a start before that failed on
// sbx's hypervisor error, which doesn't say why (a Windows VM, 2026-12-09). Windows' word for a restart pending (for anything:
// it can't say what for) is warned of before a VM starts, and the start goes on: it may be for something else.
func TestARestartPendingIsWarnedOfAndTheStartGoesOn(t *testing.T) {
	rebootDueIs(t, true)
	said := strings.Join(notesOf(warnIfRebootDue), "\n")
	if !strings.Contains(said, "WARNING") || !strings.Contains(said, "restart pending") || !strings.Contains(said, "anyway") || !strings.Contains(said, "Fast Startup") {
		t.Errorf("said %q", said)
	}
	// Windows doesn't say what the restart is for (an update, often): the warning says so, and doesn't claim it is for the
	// hypervisor features, which on a machine whose features have long been on was a false alarm at every start (review #206).
	if !strings.Contains(said, "doesn't say what for") || !strings.Contains(said, "If it is for the hypervisor features") || strings.Contains(said, "until Windows has restarted for the hypervisor features") {
		t.Errorf("claims more than Windows says: %q", said)
	}
	rebootDueIs(t, false)
	if said := notesOf(warnIfRebootDue); len(said) != 0 {
		t.Errorf("said %q with no restart pending", said)
	}
}

// A start that then fails says again to restart, when one is pending; otherwise nothing more.
func TestAFailedStartSaysToRestartWhenARestartIsPending(t *testing.T) {
	rebootDueIs(t, true)
	if got := rebootAdvice(); !strings.Contains(got, "restart pending") || !strings.Contains(got, "restart it") {
		t.Errorf("got %q", got)
	}
	if got := startFailure(errors.New("sbx said no")); !strings.Contains(got, "restart pending") {
		t.Errorf("a page's start that failed: %q", got)
	}
	sbxThere(t, true, nil)
	create, _ := creates(errors.New("exit status 1"))
	said := strings.Join(notesOf(func() { createOnceMore(context.Background(), "box", create) }), "\n")
	if !strings.Contains(said, "restart pending") {
		t.Errorf("a create that failed said:\n%s", said)
	}
	rebootDueIs(t, false)
	if got := rebootAdvice(); got != "" {
		t.Errorf("got %q with no restart pending", got)
	}
}

// --install ends by saying it again, loudly, when the features it enabled need Windows restarted.
func TestAnInstallThatNeedsARestartEndsSayingSo(t *testing.T) {
	styled(t, true)
	said := strings.Join(notesOf(func() { remindToRestart(true) }), "\n")
	if !strings.Contains(said, "WARNING") || !strings.Contains(said, "Restart Windows") || !strings.Contains(said, "=====") {
		t.Errorf("said %q", said)
	}
	if said := notesOf(func() { remindToRestart(false) }); len(said) != 0 {
		t.Errorf("said %q with no restart due", said)
	}
}

// A banner is a box, every line the same width, each line of text centred in it (an odd space over goes after it).
func TestABannerIsABoxWithItsLinesCentred(t *testing.T) {
	got := banner("WARNING", "a longer line of text")
	if len(got) != 4 {
		t.Fatalf("got %q", got)
	}
	for _, line := range got {
		if len(line) != len(got[0]) {
			t.Fatalf("lines of different widths: %q", got)
		}
	}
	if strings.Trim(got[0], "=") != "" || strings.Trim(got[3], "=") != "" {
		t.Errorf("not a box: %q", got)
	}
	for _, line := range got[1:3] {
		inner := strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
		text := strings.TrimSpace(inner)
		left := strings.Index(inner, text)
		right := len(inner) - left - len(text)
		if left < 1 || right-left < 0 || right-left > 1 {
			t.Errorf("%q isn't centred: %d before, %d after", text, left, right)
		}
	}
}

// A create that fails while Windows has a restart pending isn't tried again: it would fail the same way, a screenful more to
// scroll past.
func TestACreateThatFailsWithARestartPendingIsNotTriedAgain(t *testing.T) {
	rebootDueIs(t, true)
	sbxThere(t, false, nil)
	create, calls := creates(errors.New("the Windows Hypervisor Platform is unavailable"), nil)
	var err error
	said := strings.Join(notesOf(func() { err = createOnceMore(context.Background(), "box", create) }), "\n")
	if err == nil || *calls != 1 || strings.Contains(said, "trying once more") {
		t.Fatalf("err %v, calls %d, said:\n%s", err, *calls, said)
	}
}

// A failure ended by the banner is the last thing said: the banner sat above the kept kit's lines and vibe's own "exit status
// 1" (a Windows VM, 2026-12-09). It is said, and the error that follows is said already, so vibe exits failing without it.
func TestAFailureEndedByTheBannerIsTheLastThingSaid(t *testing.T) {
	rebootDueIs(t, true)
	err := errors.New("exit status 1")
	var ended error
	said := notesOf(func() { ended = endWithBannerIfRestartPending(err) })
	if !strings.Contains(said[len(said)-1], "=====") || !strings.Contains(strings.Join(said, "\n"), "Fast Startup") {
		t.Errorf("the banner isn't last, or doesn't say Shut down doesn't count: %q", said)
	}
	if !errors.Is(ended, err) || errorToSay(ended) != "" {
		t.Errorf("ended %v, said on exit %q", ended, errorToSay(ended))
	}
	if errorToSay(err) != "exit status 1" {
		t.Errorf("an error not yet said: %q", errorToSay(err))
	}
	rebootDueIs(t, false)
	if got := endWithBannerIfRestartPending(err); got != err {
		t.Errorf("no restart pending: %v", got)
	}
}
