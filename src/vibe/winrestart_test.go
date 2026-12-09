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
	if !strings.Contains(said, "WARNING") || !strings.Contains(said, "restart pending") || !strings.Contains(said, "anyway") {
		t.Errorf("said %q", said)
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

// A create that fails while Windows has a restart pending isn't tried again (it would fail the same way, a screenful more to
// scroll past), and ends with the banner: the line saying to restart was lost among sbx's own (a Windows VM, 2026-12-09).
func TestACreateThatFailsWithARestartPendingEndsWithTheBannerAndNoRetry(t *testing.T) {
	rebootDueIs(t, true)
	sbxThere(t, false, nil)
	create, calls := creates(errors.New("the Windows Hypervisor Platform is unavailable"), nil)
	var err error
	said := notesOf(func() { err = createOnceMore(context.Background(), "box", create) })
	if err == nil || *calls != 1 {
		t.Fatalf("err %v, calls %d: want one try, failed", err, *calls)
	}
	all := strings.Join(said, "\n")
	if strings.Contains(all, "trying once more") || !strings.Contains(all, "=====") || !strings.Contains(said[len(said)-1], "=====") {
		t.Errorf("want the banner last, and no retry:\n%s", all)
	}
	if !strings.Contains(all, "Restart Windows") {
		t.Errorf("the banner doesn't say to restart:\n%s", all)
	}
}
