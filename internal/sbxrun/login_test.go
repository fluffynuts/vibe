package sbxrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// Login keeps what sbx says on stdout and stderr in one tail, which exec copies from two goroutines at once: every write is kept,
// none lost to the other (review #180; `go test -race` names the race this guards against).
func TestATailKeepsWritesMadeAtOnce(t *testing.T) {
	var kept tail
	done := make(chan struct{})
	for g := 0; g < 2; g++ {
		go func() {
			for i := 0; i < 1000; i++ {
				kept.Write([]byte("x"))
			}
			done <- struct{}{}
		}()
	}
	<-done
	<-done
	if n := len(kept.String()); n != 2000 {
		t.Fatalf("kept %d of 2000 bytes", n)
	}
}

// sbx login can start sbx's daemon, which keeps the output it was given: Login, reading sbx's output, still returns once sbx
// has ended, rather than waiting on the daemon for good.
func TestASignInReturnsThoughSomethingItStartedHoldsItsOutput(t *testing.T) {
	sbxtest.OnPath(t, `[ "$1" = login ] && { echo "Signed in as someone."; sleep 30 & exit 0; }
exit 0
`)
	done := make(chan error, 1)
	go func() { done <- Login() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Login waited on what sbx left running")
	}
}
