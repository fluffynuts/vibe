package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/fscopy"
)

// An install that failed says what stopped it, from msiexec's log, and still points at the log.
func TestAFailedInstallSaysWhatItsLogSaysStoppedIt(t *testing.T) {
	log := filepath.Join(t.TempDir(), "install.log")
	if err := fscopy.WriteWhole(log, []byte("MSI (s): Product: Docker Sandboxes -- Disk full: There is not enough disk space on the volume 'C:'.\r\n")); err != nil {
		t.Fatal(err)
	}
	err := msiFailed(`C:\Temp\DockerSandboxes.msi`, "the installer stopped with a fatal error", log)
	for _, want := range []string{"DockerSandboxes.msi", "fatal error", "Disk full", "not enough disk space on the volume 'C:'", log} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("doesn't say %q: %v", want, err)
		}
	}
}

// A log that can't be read leaves the reason as it was.
func TestAFailedInstallWithoutItsLogSaysWhatItKnows(t *testing.T) {
	err := msiFailed("x.msi", "the installer stopped with a fatal error", filepath.Join(t.TempDir(), "gone.log"))
	if !strings.Contains(err.Error(), "fatal error") || strings.Contains(err.Error(), "it says") {
		t.Errorf("got %v", err)
	}
}

// An upgrade of sbx that failed is said to have failed, with the version still installed, and what to do once it is put right.
func TestAFailedSbxUpgradeSaysSbxIsStillTheOldVersion(t *testing.T) {
	if sbxNotUpgraded("v0.55.0", nil) != nil {
		t.Fatal("an upgrade that worked is said to have failed")
	}
	err := sbxNotUpgraded("v0.55.0", errors.New("installing DockerSandboxes.msi: the installer stopped with a fatal error"))
	for _, want := range []string{"wasn't upgraded", "still have v0.55.0", "fatal error", "vibe --upgrade"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("doesn't say %q: %v", want, err)
		}
	}
}
