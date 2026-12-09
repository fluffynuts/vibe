package folderbranch

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// gitIn runs the git CLI in dir, to make the repositories read: the package itself never runs it.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "start")
	return dir
}

func TestTheBranchCheckedOutIsSaid(t *testing.T) {
	dir := repo(t)
	gitIn(t, dir, "checkout", "-q", "-b", "feat/page-polish")
	if got := Of(dir); got != (Branch{Name: "feat/page-polish"}) {
		t.Errorf("got %+v", got)
	}
}

func TestADetachedHeadSaysTheCommitItIsAt(t *testing.T) {
	dir := repo(t)
	gitIn(t, dir, "checkout", "-q", "--detach")
	got := Of(dir)
	if got.Name != "" || len(got.Detached) != 7 {
		t.Errorf("got %+v, want a detached HEAD's short commit", got)
	}
}

// A repository with no commits yet has its branch all the same, though HEAD names a commit there isn't.
func TestABranchWithNoCommitsYetIsSaid(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "trunk")
	if got := Of(dir); got != (Branch{Name: "trunk"}) {
		t.Errorf("got %+v", got)
	}
}

// A linked worktree has a .git file naming its own HEAD, apart from the main one's.
func TestAWorktreeSaysItsOwnBranch(t *testing.T) {
	dir := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, dir, "worktree", "add", "-q", "-b", "other", wt)
	if got := Of(wt); got != (Branch{Name: "other"}) {
		t.Errorf("worktree: got %+v", got)
	}
	if got := Of(dir); got != (Branch{Name: "main"}) {
		t.Errorf("main: got %+v", got)
	}
}

func TestAFolderInsideARepositoryHasItsBranch(t *testing.T) {
	dir := repo(t)
	sub := filepath.Join(dir, "sub")
	os.Mkdir(sub, 0o755)
	if got := Of(sub); got != (Branch{Name: "main"}) {
		t.Errorf("got %+v", got)
	}
}

func TestAFolderThatIsNoRepositoryOrIsGoneSaysSo(t *testing.T) {
	if got := Of(t.TempDir()); got != (Branch{NotRepo: true}) {
		t.Errorf("not a repository: got %+v", got)
	}
	if got := Of(filepath.Join(t.TempDir(), "gone")); got != (Branch{Gone: true}) {
		t.Errorf("gone: got %+v", got)
	}
}
