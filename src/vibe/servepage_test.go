package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/companion"
	"vibe/internal/sbxrun"
)

// Once a page is served it asks sbx on its own, from its requests: a sign-in offered then would put sbx's menu on the terminal
// from a request, and hold it for minutes (review #182: --manage's Profiles page did).
func TestServingAPageStopsSignInsBeingOffered(t *testing.T) {
	was := sbxrun.SignIn
	t.Cleanup(func() { sbxrun.SignIn = was })
	sbxrun.SignIn = func() bool { t.Error("offered"); return false }
	srv, err := servePage(companion.Config{Token: strings.Repeat("0123456789abcdef", 4), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	if sbxrun.SignIn != nil {
		t.Error("a sign-in is still offered with a page served")
	}
}

// Every page vibe serves is served through servePage, so none is served with a sign-in still on offer.
func TestEveryPageIsServedThroughServePage(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "src", "vibe", "*.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || filepath.Base(f) == "servepage.go" {
			continue
		}
		data, _ := os.ReadFile(f)
		if strings.Contains(string(data), "companion.Start(") {
			t.Errorf("%s calls companion.Start: serve its page with servePage", filepath.Base(f))
		}
	}
}
