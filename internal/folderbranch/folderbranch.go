// Package folderbranch says which branch a folder has checked out, for the Profiles page's rows. It reads the repository's
// HEAD with go-git, and nothing more: never the git CLI (a sandbox's folder is the sandbox's to write, its git config
// included, which the CLI would act on), and no sbx, so it is cheap enough for every row.
package folderbranch

import (
	"errors"
	"io/fs"
	"os"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

// Branch is what a folder has checked out: one of its fields is set.
type Branch struct {
	// Name is the branch checked out.
	Name string `json:"name,omitempty"`
	// Detached is the commit HEAD is at, short, when no branch is checked out.
	Detached string `json:"detached,omitempty"`
	// NotRepo says the folder isn't in a git repository.
	NotRepo bool `json:"notRepo,omitempty"`
	// Gone says the folder isn't there.
	Gone bool `json:"gone,omitempty"`
	// Error is why HEAD couldn't be read.
	Error string `json:"error,omitempty"`
}

// Of is what folder has checked out: the repository it is in (it, or one above it), as its HEAD says.
func Of(folder string) Branch {
	if _, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) {
		return Branch{Gone: true}
	} else if err != nil {
		return Branch{Error: err.Error()}
	}
	repo, err := git.PlainOpenWithOptions(folder, &git.PlainOpenOptions{DetectDotGit: true, EnableDotGitCommonDir: true})
	if errors.Is(err, git.ErrRepositoryNotExists) {
		return Branch{NotRepo: true}
	}
	if err != nil {
		return Branch{Error: err.Error()}
	}
	// HEAD itself, not resolved: a branch with no commits yet is still the one checked out.
	head, err := repo.Storer.Reference(plumbing.HEAD)
	if err != nil {
		return Branch{Error: err.Error()}
	}
	if head.Type() == plumbing.SymbolicReference {
		return Branch{Name: head.Target().Short()}
	}
	return Branch{Detached: head.Hash().String()[:7]}
}
