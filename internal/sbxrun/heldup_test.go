package sbxrun

import (
	"errors"
	"strings"
	"testing"
)

// sbx held up by its Docker Hub sign-in refresh (another sbx process holds the lock: a request stalled on the network, or the
// system keyring not answering) is said in words a person can act on, before sbx's own (kept, for whoever wants them).
func TestSbxHeldUpByItsSignInRefreshIsSaidPlainly(t *testing.T) {
	said := `{"time":"2026-12-03T13:14:41.386384446+02:00","level":"WARN","msg":"docker hub refresh lock held by another process","error":"context deadline exceeded"}`
	err := saying(errors.New("signal: killed"), said)
	msg := err.Error()
	for _, want := range []string{"held up", "network", "keyring", "try again", "docker hub refresh lock"} {
		if !strings.Contains(strings.ToLower(msg), want) {
			t.Errorf("missing %q in %q", want, msg)
		}
	}
	if other := saying(errors.New("exit status 1"), "no such sandbox"); other.Error() != "exit status 1: no such sandbox" {
		t.Errorf("another failure changed: %q", other)
	}
}
