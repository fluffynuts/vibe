package main

import (
	"errors"
	"strings"
	"testing"
)

// sshStandIns stands in for whether ssh knows host (in turn, per look) and for sbx setting it up, counting the set-ups.
func sshStandIns(t *testing.T, configured []bool, setupErr error) *int {
	t.Helper()
	oldConfigured, oldSetUp := sshConfigured, setUpSbxSsh
	t.Cleanup(func() { sshConfigured, setUpSbxSsh = oldConfigured, oldSetUp })
	looks := 0
	sshConfigured = func(string) bool {
		looks++
		if looks > len(configured) {
			return configured[len(configured)-1]
		}
		return configured[looks-1]
	}
	setUps := new(int)
	setUpSbxSsh = func() error { *setUps++; return setupErr }
	return setUps
}

// sbx reinstalled on a machine (a Windows VM, 2026-12-09) has no ssh set up, and vibe -c and --ssh only said to run
// 'sbx setup ssh' once: vibe does it, saying so, as sbx says it is safe to run again.
func TestSshThatIsNotSetUpIsSetUpForTheUser(t *testing.T) {
	setUps := sshStandIns(t, []bool{false, true}, nil)
	var err error
	said := strings.Join(notesOf(func() { err = ensureSshSetUp("box.sbx") }), "\n")
	if err != nil || *setUps != 1 || !strings.Contains(said, "sbx setup ssh") {
		t.Fatalf("err %v, set-ups %d, said %q", err, *setUps, said)
	}
}

func TestSshThatIsSetUpIsLeftAlone(t *testing.T) {
	setUps := sshStandIns(t, []bool{true}, nil)
	if err := ensureSshSetUp("box.sbx"); err != nil || *setUps != 0 {
		t.Fatalf("err %v, set-ups %d", err, *setUps)
	}
}

// A set-up that fails, or that leaves ssh still not knowing the sandbox, says so, with how to do it by hand.
func TestSshThatCannotBeSetUpSaysHowByHand(t *testing.T) {
	for name, c := range map[string]struct {
		configured []bool
		err        error
	}{"it fails": {[]bool{false}, errors.New("exit status 1")}, "it doesn't take": {[]bool{false, false}, nil}} {
		sshStandIns(t, c.configured, c.err)
		var err error
		notesOf(func() { err = ensureSshSetUp("box.sbx") })
		if err == nil || !strings.Contains(err.Error(), "sbx setup ssh") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}
