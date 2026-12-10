package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMovingASandboxVibeHasNoRecordOfIsRefusedAndMakesNothing(t *testing.T) {
	home := t.TempDir()
	if err := Move(home, "ghost", "new"); err == nil {
		t.Error("moved a sandbox vibe has no record of")
	}
	if _, found, _ := Load(home, "new"); found {
		t.Error("the refused move made a record")
	}
}

func TestMovingASandboxToItsOwnNameChangesNothing(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, Instance{Name: "same", Target: "/code/same"}); err != nil {
		t.Fatal(err)
	}
	if err := Move(home, "same", "same"); err != nil {
		t.Fatal(err)
	}
	if inst, found, _ := Load(home, "same"); !found || inst.Target != "/code/same" {
		t.Errorf("the record is %+v, found %v", inst, found)
	}
}

func TestMoveIfThereNeverReplacesWhatIsAlreadyThere(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "old.token"), filepath.Join(dir, "new.token")
	for file, content := range map[string]string{from: "old", to: "kept"} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := MoveIfThere(from, to); err == nil {
		t.Error("moved over a file already there")
	}
	for file, want := range map[string]string{from: "old", to: "kept"} {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", file, got, err, want)
		}
	}
}

func TestMoveIfThereWithNothingToMoveMakesNothing(t *testing.T) {
	dir := t.TempDir()
	to := filepath.Join(dir, "sub", "new.token")
	if err := MoveIfThere(filepath.Join(dir, "absent"), to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Dir(to)); !os.IsNotExist(err) {
		t.Errorf("made %s for nothing: %v", filepath.Dir(to), err)
	}
}

func TestMoveIfThereMakesTheFolderItMovesInto(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "old"), filepath.Join(dir, "a", "b", "new")
	if err := os.WriteFile(from, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MoveIfThere(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(to); err != nil {
		t.Errorf("not moved: %v", err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Errorf("still at %s: %v", from, err)
	}
}
