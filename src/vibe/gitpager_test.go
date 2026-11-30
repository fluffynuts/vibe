package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vibe/internal/kitspec"
	"vibe/internal/layout"
)

// runGitPagerStep runs the base git-pager feature's step with stubs: sudo records what it is asked, git answers a
// system pager (set, or none), and pager and less are there or not.
func runGitPagerStep(t *testing.T, systemPager string, has ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the step is for a Linux sandbox: it needs /bin/sh")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("sudo", "echo \"$@\" >>"+calls+"\n")
	if systemPager == "" {
		write("git", "exit 1\n")
	} else {
		write("git", "echo '"+systemPager+"'\n")
	}
	for _, name := range has {
		write(name, "exit 0\n")
	}
	date, err := exec.LookPath("date")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(date, filepath.Join(dir, "date")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", filepath.Join(repoRoot(t), "library", "base", "git-pager", "install-scripts", "01-set-git-pager"))
	cmd.Env = []string{"PATH=" + dir, "GIT_PAGER_LOG=" + filepath.Join(dir, "log")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the step failed: %v\n%s", err, out)
	}
	recorded, _ := os.ReadFile(calls)
	return string(recorded)
}

func TestGitIsGivenLessWhenItsDefaultPagerIsMissing(t *testing.T) {
	if got, want := runGitPagerStep(t, "", "less"), "git config --system core.pager less\n"; got != want {
		t.Errorf("sudo was asked %q, want %q", got, want)
	}
}

func TestGitIsGivenCatWhenThereIsNoLessEither(t *testing.T) {
	if got, want := runGitPagerStep(t, ""), "git config --system core.pager cat\n"; got != want {
		t.Errorf("sudo was asked %q, want %q", got, want)
	}
}

func TestGitsPagerIsLeftAloneWhenTheDefaultIsThere(t *testing.T) {
	if got := runGitPagerStep(t, "", "pager", "less"); got != "" {
		t.Errorf("set a pager over git's own: %q", got)
	}
}

func TestAPagerAlreadySetForTheSystemIsLeftAlone(t *testing.T) {
	if got := runGitPagerStep(t, "most", "less"); got != "" {
		t.Errorf("set a pager over the system's: %q", got)
	}
}

func TestEveryProfilesKitGivesGitAPager(t *testing.T) {
	root, _ := goldenBundle(t)
	doc, _, err := loadKit(layout.New(t.TempDir(), root), bundledProfile)
	if err != nil {
		t.Fatal(err)
	}
	text, err := kitspec.MarshalV3(doc, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "Give git a pager") {
		t.Error("the kit has no step giving git a pager")
	}
}
