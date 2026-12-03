package running

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"vibe/internal/fscopy"
)

// A shell in a sandbox (vibe -c) is recorded, while it is open, in a file of its own (<pid>.shell), apart from the claims on
// its folder (<pid>.lock): it doesn't hold the folder, so a vibe starts, stops or restarts beside it as ever, but what would
// cut it off unasked, such as a restart of the sandbox for a new sign-in, can say so and wait (see Shells).

// OpenShell records this process's shell into target's sandbox, until Release.
func OpenShell(vibeHome, target string) (*Session, error) {
	if err := os.MkdirAll(Dir(vibeHome), 0o755); err != nil {
		return nil, fmt.Errorf("creating %s: %w", Dir(vibeHome), err)
	}
	f, err := claim(filepath.Join(Dir(vibeHome), fmt.Sprintf("%d.shell", os.Getpid())), target)
	if err != nil {
		return nil, err
	}
	return &Session{file: f, done: make(chan struct{})}, nil
}

// Shells are the PIDs of the vibes with a shell open into target's sandbox.
func Shells(vibeHome, target string) []int {
	entries, err := os.ReadDir(Dir(vibeHome))
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		owner, isShell := strings.CutSuffix(e.Name(), ".shell")
		pid, err := strconv.Atoi(owner)
		if !isShell || err != nil {
			continue
		}
		path := filepath.Join(Dir(vibeHome), e.Name())
		data, err := fscopy.ReadFile(path)
		if err != nil || strings.TrimRight(string(data), "\n") != target {
			continue
		}
		if held(path) {
			pids = append(pids, pid)
		}
	}
	sort.Ints(pids)
	return pids
}
