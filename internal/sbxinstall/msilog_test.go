package sbxinstall

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// utf16le is text as msiexec's /l*v log often has it: UTF-16, little-endian, with its byte-order mark.
func utf16le(text string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(text)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// msiLog is the lines of a real failed upgrade's log (sbx v0.55.0 to v0.55.2, a Windows VM, 2026-12-09) that matter: the
// installer says what stopped it on its "Product: … -- " line, then once more alone, and exits 1603.
const msiLog = "MSI (s) (40:20) [11:50:57:529]: Note: 1: 1605 2: C: 3: 459,712 4: 434,876 \r\n" +
	"MSI (s) (40:20) [11:50:57:529]: Note: 1: 2228 2:  3: Error 4: SELECT `Message` FROM `Error` WHERE `Error` = 1709 \r\n" +
	"MSI (s) (40:20) [11:50:57:529]: Product: Docker Sandboxes -- Disk full: There is not enough disk space on the volume 'C:' to continue the install with recovery enabled. 459,712 KB are required, but only 434,876 KB are available. Click Ignore to continue the install without saving recovery information, click Retry to check for available space again, or click Cancel to quit the installation.\r\n" +
	"\r\n" +
	"Action ended 11:50:57: InstallValidate. Return value 3.\r\n" +
	"MSI (s) (40:20) [11:50:57:556]: Product: Docker Sandboxes -- Installation failed.\r\n" +
	"MSI (s) (40:20) [11:50:57:560]: MainEngineThread is returning 1603\r\n"

// The installer exited 1603, its "fatal error", and vibe only pointed at its log, which said the disk was full: the installer's
// own words for what stopped it are given, in either of the encodings msiexec writes.
func TestWhatStoppedAnInstallIsGivenFromItsLog(t *testing.T) {
	for name, raw := range map[string][]byte{"UTF-16": utf16le(msiLog), "plain": []byte(msiLog)} {
		got := MSILogCause(raw)
		if !strings.HasPrefix(got, "Disk full: There is not enough disk space on the volume 'C:'") || !strings.Contains(got, "434,876 KB are available") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// Without a message of the installer's, an "Error NNNN." line is given.
func TestAnErrorLineIsGivenWhenTheInstallerSaidNothingElse(t *testing.T) {
	log := "Error 1920. Service 'Docker Sandboxes' (sbxd) failed to start. Verify that you have sufficient privileges to start system services.\r\nMSI (s): Product: Docker Sandboxes -- Installation failed.\r\n"
	if got := MSILogCause([]byte(log)); !strings.HasPrefix(got, "Error 1920. Service") {
		t.Errorf("got %q", got)
	}
}

// Without an "Error NNNN." line, a custom action that failed is named.
func TestAFailedCustomActionIsNamedWhenTheLogHasNoErrorLine(t *testing.T) {
	log := "MSI (s) (A4:B8): Doing action: CA_StopDaemon\r\nCustomAction CA_StopDaemon returned actual error code 1603 (note this may not be 100% accurate if translation happened inside sandbox)\r\n"
	if got := MSILogCause([]byte(log)); !strings.Contains(got, "CA_StopDaemon") || !strings.Contains(got, "1603") {
		t.Errorf("got %q", got)
	}
}

// A log naming nothing gives nothing, rather than a guess; a very long line is cut short.
func TestALogNamingNothingGivesNothingAndALongLineIsCut(t *testing.T) {
	if got := MSILogCause([]byte("MSI (s): Note: 1: 1708\r\n")); got != "" {
		t.Errorf("got %q", got)
	}
	long := "Error 1722. " + strings.Repeat("x", 1000)
	if got := MSILogCause([]byte(long)); len(got) > 410 || !strings.HasPrefix(got, "Error 1722.") {
		t.Errorf("got %d bytes: %q", len(got), got[:40])
	}
}

// 1603 is said as what it is, not as a bare number.
func TestAFatalInstallErrorIsSaidInWords(t *testing.T) {
	if _, _, why := MSIOutcome(1603); !strings.Contains(why, "fatal error") || !strings.Contains(why, "1603") {
		t.Errorf("got %q", why)
	}
}
