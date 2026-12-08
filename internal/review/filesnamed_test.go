package review

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// A file named without its folder ("update-info.ts", as an agent writes the second of two in one folder) is found by its name
// among the files git keeps or would (tracked, or untracked and not ignored): never in an ignored folder (node_modules), and
// as a path from the folder asked about.
func TestFilesAreFoundByNameAsGitSeesThem(t *testing.T) {
	dir := repo(t, map[string]string{
		".gitignore":                    "node_modules/\n",
		"local-tasks/update-version.ts": "a",
		"src/app.ts":                    "b",
		"lib/app.ts":                    "c",
	})
	write(t, dir, "local-tasks/update-info.ts", "new, untracked")
	write(t, dir, "node_modules/x/update-info.ts", "ignored")
	ctx := context.Background()
	got, err := FilesNamed(ctx, dir, []string{"update-info.ts", "update-version.ts", "app.ts", "absent.ts"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"update-info.ts":    {"local-tasks/update-info.ts"},
		"update-version.ts": {"local-tasks/update-version.ts"},
		"app.ts":            {"lib/app.ts", "src/app.ts"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// From a folder inside the repository, its paths are from that folder, and what is outside it isn't found.
	got, err = FilesNamed(ctx, filepath.Join(dir, "src"), []string{"app.ts"})
	if err != nil || !reflect.DeepEqual(got, map[string][]string{"app.ts": {"app.ts"}}) {
		t.Errorf("from src: got %q, %v", got, err)
	}
}

// Asked from a folder inside the repository, only that folder is walked (its parents' ignore files still apply): a big
// repository around a small workspace isn't walked for every name (review #183). A folder beside it that can't be read shows it.
func TestFilesAreFoundByNameWalkingOnlyTheFolderAskedAbout(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this user can't read")
	}
	dir := repo(t, map[string]string{"src/app.ts": "a", "elsewhere/big.ts": "b"})
	shut := filepath.Join(dir, "elsewhere")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	got, err := FilesNamed(context.Background(), filepath.Join(dir, "src"), []string{"app.ts"})
	if err != nil || !reflect.DeepEqual(got, map[string][]string{"app.ts": {"app.ts"}}) {
		t.Errorf("got %q, %v", got, err)
	}
}

// A folder in no repository is said to be one (ErrNotRepository), told apart from a failure, so its caller can keep the answer
// rather than take it for a fault each time (review #194).
func TestFilesNamedInAFolderOfNoRepositorySaysSo(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "app.ts", "a")
	if _, err := FilesNamed(context.Background(), dir, []string{"app.ts"}); !errors.Is(err, ErrNotRepository) {
		t.Fatalf("got %v, want ErrNotRepository", err)
	}
}
