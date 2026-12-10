// Package quiethosts is the hosts the user has said never to be told are blocked, in any sandbox: kept in one file in
// vibe's home, not a profile's, as a new sandbox is often a new profile. Being on the list changes nothing in sbx: a
// host on it is as blocked as before, and can still be allowed from the Network log.
package quiethosts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"vibe/internal/filelock"
	"vibe/internal/fscopy"
)

// File is the list's file, in vibe's home.
const File = "quiet-hosts.yaml"

const header = `# Hosts the companion page never tells you are blocked, in any sandbox. They
# stay blocked, and the Network log tab still lists them, with Tell me again.
# Safe to edit: delete a host, or the whole file, to be told of it again.
`

type list struct {
	Hosts []string `yaml:"hosts"`
}

// Load is the hosts in vibeHome's list, sorted; none when there is no list.
func Load(vibeHome string) ([]string, error) {
	return read(filepath.Join(vibeHome, File))
}

func read(path string) ([]string, error) {
	data, err := fscopy.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var l list
	if err := yaml.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("%s can't be read (fix it, or delete it to start again): %w", path, err)
	}
	return tidy(l.Hosts), nil
}

func tidy(hosts []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, h := range hosts {
		if h != "" && !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	sort.Strings(out)
	return out
}

// Change adds hosts add to vibeHome's list and takes remove off it. It is done under a lock, as several sandboxes'
// pages can change the list at once; a list that can't be read is left as it is, and that is the error.
func Change(vibeHome string, add, remove []string) error {
	path := filepath.Join(vibeHome, File)
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := filelock.Lock(lock); err != nil {
		return fmt.Errorf("locking %s: %w", path, err)
	}
	hosts, err := read(path)
	if err != nil {
		return err
	}
	gone := map[string]bool{}
	for _, h := range remove {
		gone[h] = true
	}
	kept := []string{}
	for _, h := range append(hosts, add...) {
		if !gone[h] {
			kept = append(kept, h)
		}
	}
	data, err := yaml.Marshal(list{Hosts: tidy(kept)})
	if err != nil {
		return err
	}
	if err := fscopy.WriteWhole(path, append([]byte(header), data...)); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
