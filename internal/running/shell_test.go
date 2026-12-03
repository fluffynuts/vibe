package running

import (
	"os"
	"reflect"
	"testing"
)

// A shell in a sandbox (vibe -c) is recorded apart from the claims on its folder: it doesn't hold the folder (a vibe starts,
// stops or restarts beside it as before), but what would cut it off, such as a restart for a new sign-in, can say so.
func TestAShellIsSeenWhileOpenAndNotAsAClaim(t *testing.T) {
	home, target := t.TempDir(), t.TempDir()
	shell, err := OpenShell(home, target)
	if err != nil {
		t.Fatal(err)
	}
	if got := Shells(home, target); !reflect.DeepEqual(got, []int{os.Getpid()}) {
		t.Errorf("shells %v, want this process", got)
	}
	if got := Shells(home, t.TempDir()); len(got) != 0 {
		t.Errorf("another folder's shells: %v", got)
	}
	if got := AllClaims(home, target); len(got) != 0 {
		t.Errorf("claims %v: a shell isn't one", got)
	}
	shell.Release()
	if got := Shells(home, target); len(got) != 0 {
		t.Errorf("after it closed: %v", got)
	}
}
