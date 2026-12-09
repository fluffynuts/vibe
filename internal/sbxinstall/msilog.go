package sbxinstall

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf16"
)

var (
	// productMessage is the installer's own message, as it shows it to a person: "Product: Docker Sandboxes -- Disk full: …".
	productMessage = regexp.MustCompile(`Product: [^\r\n]*? -- (.+)`)
	// errorLine is a Windows Installer error as it is written alone: "Error 1920. Service … failed to start."
	errorLine = regexp.MustCompile(`(?m)^(?:.*?\]: )?(Error \d{4}\. .+)$`)
	// failedAction is a custom action of the installer's that failed.
	failedAction = regexp.MustCompile(`CustomAction (\S+) returned actual error code (\d+)`)
)

// maxCause is how much of what stopped an install is given: the installer's messages can run on (how to Ignore, Retry or Cancel).
const maxCause = 400

// MSILogCause is what stopped an install, from msiexec's /l*v log (raw, UTF-16 or not): the installer's own message for it
// (the disk full, say), else the first "Error NNNN." it wrote, else a custom action that failed; "" when the log names none,
// rather than a guess. Its "Installation failed." says nothing more than the exit code.
func MSILogCause(raw []byte) string {
	text := strings.ReplaceAll(decodeLog(raw), "\r", "")
	for _, m := range productMessage.FindAllStringSubmatch(text, -1) {
		if msg := strings.TrimSpace(m[1]); !strings.HasPrefix(msg, "Installation failed") && !strings.HasPrefix(msg, "Installation operation completed") {
			return cut(msg)
		}
	}
	if m := errorLine.FindStringSubmatch(text); m != nil {
		return cut(strings.TrimSpace(m[1]))
	}
	if m := failedAction.FindStringSubmatch(text); m != nil {
		return "the installer's step " + m[1] + " failed (code " + m[2] + ")"
	}
	return ""
}

// decodeLog is raw as text: msiexec writes UTF-16 (little-endian, with its byte-order mark) or plain text.
func decodeLog(raw []byte) string {
	if !bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
		return string(raw)
	}
	raw = raw[2:]
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	return string(utf16.Decode(units))
}

func cut(s string) string {
	if len(s) <= maxCause {
		return s
	}
	return s[:maxCause] + "…"
}
