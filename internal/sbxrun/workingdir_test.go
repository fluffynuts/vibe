package sbxrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/sbxtest"
)

// sbx is run from the user's home, not from wherever vibe was: its daemon, which the first sbx command starts, keeps the
// folder it was started in, and on Windows that kept the folder a release was unpacked into from being deleted.
func TestSbxIsRunFromTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	ran := filepath.Join(t.TempDir(), "ran-in")
	sbxtest.OnPath(t, "pwd -P >>"+ran+"\nexit 0\n")
	ctx := context.Background()
	Probe(ctx, "ls")
	ExecStream(ctx, "box", "", nil, func([]byte) {}, "true")
	cancellable(ctx, "ls").Run()
	data, err := os.ReadFile(ran)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(home)
	for _, dir := range strings.Fields(string(data)) {
		if dir != want {
			t.Errorf("sbx ran in %s, want %s", dir, want)
		}
	}
	if n := len(strings.Fields(string(data))); n != 3 {
		t.Fatalf("sbx ran %d times, want 3", n)
	}
}
