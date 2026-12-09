package review

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// FilesNamed are, for each of names, the files of the repository the folder dir is in with that name, as paths from dir: those
// git keeps or would (tracked and still there, or untracked and not ignored), never one in an ignored folder (node_modules), nor
// one outside dir. For a file an agent named without its folder ("update-info.ts", the second of two in one folder), so the
// page can find which it is, when only one is. One look at the repository for all of names.
// A dir in no repository gives ErrNotRepository.
func FilesNamed(ctx context.Context, dir string, names []string) (map[string][]string, error) {
	var out namedFiles
	if err := isolated(ctx, "filesNamed", helperArgs{Dir: dir, Names: names}, &out); err != nil {
		return nil, err
	}
	if out.NotRepository {
		return nil, ErrNotRepository
	}
	return out.Found, nil
}

// ErrNotRepository is a folder in no git repository: an answer, not a failure.
var ErrNotRepository = errors.New("not in a git repository")

// namedFiles is the helper's answer to FilesNamed: a folder in no repository is said in it, not as an error, which the helper
// can only pass on as words.
type namedFiles struct {
	Found         map[string][]string `json:"found"`
	NotRepository bool                `json:"notRepository,omitempty"`
}

func filesNamed(dir string, names []string) (namedFiles, error) {
	r, err := openRepo(dir)
	if errors.Is(err, errNotRepository) {
		return namedFiles{NotRepository: true}, nil
	}
	if err != nil {
		return namedFiles{}, fmt.Errorf("%s can't be read as a git repository: %w", dir, err)
	}
	defer r.close()
	found, err := filesNamedIn(r, dir, names)
	return namedFiles{Found: found}, err
}

func filesNamedIn(r *repository, dir string, names []string) (map[string][]string, error) {
	idx, err := r.git.Storer.Index()
	if err != nil {
		return nil, err
	}
	tracked := map[string]bool{}
	for _, e := range idx.Entries {
		tracked[e.Name] = true
	}
	prefix := ""
	if from, err := filepath.Rel(realPath(r.top), realPath(dir)); err == nil && from != "." {
		prefix = filepath.ToSlash(from) + "/"
	}
	untracked, err := r.untrackedPathsUnder(tracked, prefix)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[n] = true
	}
	found := map[string]map[string]bool{}
	consider := func(p string, mustExist bool) {
		name := path.Base(p)
		if !wanted[name] || !strings.HasPrefix(p, prefix) {
			return
		}
		if mustExist {
			if _, err := r.work.Lstat(native(p)); err != nil {
				return
			}
		}
		if found[name] == nil {
			found[name] = map[string]bool{}
		}
		found[name][strings.TrimPrefix(p, prefix)] = true
	}
	for p := range tracked {
		consider(p, true)
	}
	for _, p := range untracked {
		consider(p, false)
	}
	out := map[string][]string{}
	for name, paths := range found {
		for p := range paths {
			out[name] = append(out[name], p)
		}
		sort.Strings(out[name])
	}
	return out, nil
}

// realPath is p with its links followed, so that two names for one folder compare alike; p itself when that fails.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}
