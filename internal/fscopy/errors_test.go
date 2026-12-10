package fscopy

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteWholeModeOntoAFolderFailsAndLeavesNothingBeside(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "settings")
	write(t, filepath.Join(target, "inside"), "kept")
	if err := WriteWholeMode(target, []byte("new"), 0o644); err == nil {
		t.Fatal("wrote a file over a folder")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings" {
		t.Errorf("left %v beside the folder", entries)
	}
	if got, err := os.ReadFile(filepath.Join(target, "inside")); err != nil || string(got) != "kept" {
		t.Errorf("the folder's file holds %q (%v)", got, err)
	}
}

func TestWriteWholeModeWhereAFileIsInTheWayOfItsFolderFails(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	write(t, blocker, "x")
	if err := WriteWholeMode(filepath.Join(blocker, "settings"), []byte("new"), 0o644); err == nil {
		t.Error("wrote a file under a file")
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestWriteFromReportsTheReadersError(t *testing.T) {
	broken := errors.New("the download broke")
	err := WriteFrom(io.MultiReader(bytes.NewReader([]byte("part")), failingReader{broken}), filepath.Join(t.TempDir(), "out"), 0o644)
	if !errors.Is(err, broken) {
		t.Errorf("WriteFrom = %v, want the reader's error", err)
	}
}

func TestWriteFromWhereItCannotWriteFails(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	write(t, blocker, "x")
	if err := WriteFrom(bytes.NewReader(nil), filepath.Join(blocker, "out"), 0); err == nil {
		t.Error("wrote a file under a file")
	}
	if err := WriteFrom(bytes.NewReader(nil), dir, 0); err == nil {
		t.Error("wrote a file over a folder")
	}
}

func TestWriteFromWithNoModeGivesAnOrdinaryFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows has no unix file modes")
	}
	target := filepath.Join(t.TempDir(), "sub", "out")
	if err := WriteFrom(bytes.NewReader([]byte("data")), target, 0); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, want 0644", info.Mode().Perm())
	}
}

func TestUnzipOfSomethingThatIsNotAZipFails(t *testing.T) {
	notZip := filepath.Join(t.TempDir(), "file.zip")
	write(t, notZip, "not a zip")
	if _, err := Unzip(notZip, filepath.Join(t.TempDir(), "out")); err == nil {
		t.Error("unzipped something that isn't a zip")
	}
}

func TestTreeSkipsASocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a unix socket in a folder is a unix thing")
	}
	// A short folder: a socket's path has a length limit a test's temp
	// folder can pass.
	src, err := os.MkdirTemp("", "sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(src) })
	l, err := net.Listen("unix", filepath.Join(src, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	write(t, filepath.Join(src, "file"), "x")
	dst := filepath.Join(t.TempDir(), "copy")
	if err := Tree(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "s")); !os.IsNotExist(err) {
		t.Errorf("the socket was copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "file")); err != nil {
		t.Errorf("the file beside it wasn't: %v", err)
	}
}
