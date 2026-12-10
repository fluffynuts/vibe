package quiethosts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestNoFileIsNoHosts(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || len(got) != 0 {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestHostsAddedAreKeptSortedOnceEach(t *testing.T) {
	home := t.TempDir()
	if err := Change(home, []string{"b.example:443", "a.example"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := Change(home, []string{"a.example", "c.example"}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if want := []string{"a.example", "b.example:443", "c.example"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestHostsRemovedAreGoneAndOthersStay(t *testing.T) {
	home := t.TempDir()
	Change(home, []string{"a", "b", "c"}, nil)
	if err := Change(home, nil, []string{"b", "not-there"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(home); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("got %q", got)
	}
}

// The file is the user's to read and edit: it says what it is.
func TestTheFileSaysWhatItIsAndCanBeEditedByHand(t *testing.T) {
	home := t.TempDir()
	Change(home, []string{"a"}, nil)
	data, _ := os.ReadFile(filepath.Join(home, File))
	if !strings.HasPrefix(string(data), "#") || !strings.Contains(string(data), "- a") {
		t.Errorf("file:\n%s", data)
	}
	os.WriteFile(filepath.Join(home, File), []byte("hosts:\n  - by-hand.example\n"), 0o644)
	if got, _ := Load(home); !reflect.DeepEqual(got, []string{"by-hand.example"}) {
		t.Errorf("got %q", got)
	}
}

func TestABrokenFileSaysWhichAndIsLeftAlone(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, File)
	os.WriteFile(path, []byte("hosts: [unclosed\n"), 0o644)
	if _, err := Load(home); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("err = %v, want it to name %s", err, path)
	}
	if err := Change(home, []string{"a"}, nil); err == nil {
		t.Error("a change over a broken file went through, losing what it held")
	}
	if data, _ := os.ReadFile(path); string(data) != "hosts: [unclosed\n" {
		t.Errorf("the file was changed: %q", data)
	}
}

// Several sandboxes' pages can add at once: none loses another's.
func TestChangesAtOnceAreAllKept(t *testing.T) {
	home := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := Change(home, []string{string(rune('a' + i))}, nil); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if got, _ := Load(home); len(got) != 20 {
		t.Errorf("%d kept, want 20: %q", len(got), got)
	}
}
