package sbxrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/sbxtest"
)

// sbx's own sign-in fails over an expired one it still holds, and says only that the token is expired: Login tells that
// apart, so that what signs it out first can (docker/sbx-releases issue #958).
func TestASignInFailedOverAStaleOneIsSaidToBe(t *testing.T) {
	sbxtest.OnPath(t, `[ "$1" = login ] && { echo "Waiting for authentication..."; echo "error: auth login failed: completing login: token has invalid claims: token is expired" >&2; exit 1; }
exit 0
`)
	if err := Login(); !errors.Is(err, ErrStaleSignIn) {
		t.Fatalf("got %v, want a stale sign-in", err)
	}
}

func TestASignInFailedOtherwiseIsNotStale(t *testing.T) {
	sbxtest.OnPath(t, `[ "$1" = login ] && { echo "error: something else" >&2; exit 1; }
exit 0
`)
	if err := Login(); err == nil || errors.Is(err, ErrStaleSignIn) {
		t.Fatalf("got %v", err)
	}
}

func TestLogoutSignsOutWithoutAsking(t *testing.T) {
	dir := sbxtest.OnPath(t, `echo "$*" >"$(dirname "$0")/args"
exit 0
`)
	if err := Logout(); err != nil {
		t.Fatal(err)
	}
	if got := readArgs(t, dir); got != "logout --yes" {
		t.Fatalf("ran sbx %q", got)
	}
}

// readArgs is what the stand-in sbx in dir was last run with.
func readArgs(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}
