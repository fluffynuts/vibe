package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Switching the hypervisor features on needs Windows restarted before sbx can start a VM. The warning was said part-way
// through --install, then scrolled away under sbx's own install, and the sandbox's start failed later on a hypervisor error
// (a Windows VM, 2026-12-09). Until Windows has restarted, anything that starts a VM says to restart it. Whether it has is
// Windows' own word (a restart due for its components), not a time: the VM's clock was 10 hours out when the features were
// switched on, and once set right every boot looked older than them, so the check refused after a restart.
func TestAVMIsNotStartedUntilWindowsRestartsAfterTheFeaturesWereEnabled(t *testing.T) {
	home := t.TempDir()
	noteRestartPending(home, time.Date(2026, 12, 9, 22, 45, 0, 0, time.Local))
	if err := restartStillPending(home, true); err == nil || !strings.Contains(err.Error(), "restart Windows") {
		t.Fatalf("with a restart still due: %v", err)
	}
	if err := restartStillPending(home, false); err != nil {
		t.Fatalf("restarted: %v", err)
	}
	if _, err := os.Stat(pendingRestartPath(home)); !os.IsNotExist(err) {
		t.Error("the note of a restart due is kept after the restart")
	}
	if _, err := os.Stat(featuresEnabledPath(home)); err != nil {
		t.Errorf("the features aren't recorded as on after the restart: %v", err)
	}
}

// A restart Windows has due for something else (an update) doesn't stop a sandbox: only one for the features vibe switched on.
func TestARestartDueForSomethingElseSaysNothing(t *testing.T) {
	if err := restartStillPending(t.TempDir(), true); err != nil {
		t.Fatal(err)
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
