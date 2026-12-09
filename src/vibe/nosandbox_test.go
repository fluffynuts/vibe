package main

import (
	"os"
	"strings"
	"testing"

	"vibe/internal/layout"
)

// A folder whose sandbox isn't there (never made, or removed by a rebuild that failed) has one made, with its profile's
// questions first: without saying so, they read as a setup from scratch (a Windows VM, 2026-12-09). It is said, in red, with
// why the questions come: to confirm the profile's choices, when it has one.
func TestNoSandboxHereSaysWhyTheQuestionsComeAndStandsOut(t *testing.T) {
	styled(t, true)
	lay := layout.New(t.TempDir(), t.TempDir())
	if err := os.MkdirAll(lay.ProfileDir("yafs"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain, shown := noSandboxNotice(lay, "yafs", "yafs")
	for _, want := range []string{"no sandbox 'yafs' here", "profile 'yafs'", "confirm"} {
		if !strings.Contains(plain, want) {
			t.Errorf("doesn't say %q: %q", want, plain)
		}
	}
	if !strings.Contains(shown, "\x1b[1;91m") {
		t.Errorf("not drawn in red: %q", shown)
	}
	if plain, _ := noSandboxNotice(lay, "box", "newprofile"); !strings.Contains(plain, "no sandbox 'box' here") || strings.Contains(plain, "confirm") {
		t.Errorf("no profile yet: %q", plain)
	}
}
