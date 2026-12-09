package main

import (
	"testing"
	"time"
)

func closedWithin(ch <-chan struct{}, d time.Duration) bool {
	select {
	case <-ch:
		return true
	case <-time.After(d):
		return false
	}
}

// A page's action that takes the sandbox away holds the session: the terminal's attachment is told then, so that it ends and
// waits for the sandbox to be back, rather than waiting on sbx's own run to notice its sandbox is gone, which it didn't (a
// Windows VM, 2026-12-09: the agent's screen stayed, frozen, through a rebuild).
func TestHoldingTheSessionTellsTheAttachmentItsSandboxIsBeingTakenAway(t *testing.T) {
	h := &sessionHold{}
	away := h.takenAway()
	if closedWithin(away, 10*time.Millisecond) {
		t.Fatal("told before anything was held")
	}
	h.begin()
	if !closedWithin(away, time.Second) {
		t.Fatal("not told when the session was held")
	}
	h.begin() // held already: nothing more to tell, and no panic
	h.release()
	if closedWithin(h.takenAway(), 10*time.Millisecond) {
		t.Error("the next attachment is told at once, though the sandbox is back")
	}
}

// What ends the terminal's attachment is the session being asked to stop, or the sandbox taken away; neither, and it ends when
// the attachment does (no goroutine left waiting).
func TestAnAttachmentEndsOnAStopOrTheSandboxTakenAway(t *testing.T) {
	for name, fire := range map[string]func(stop chan struct{}, h *sessionHold){
		"stop":       func(stop chan struct{}, _ *sessionHold) { close(stop) },
		"taken away": func(_ chan struct{}, h *sessionHold) { h.begin() },
	} {
		h := &sessionHold{}
		stop := make(chan struct{})
		ends, done := h.attachmentEnds(stop)
		fire(stop, h)
		if !closedWithin(ends, time.Second) {
			t.Errorf("%s: the attachment wasn't told to end", name)
		}
		done()
	}
	h := &sessionHold{}
	ends, done := h.attachmentEnds(make(chan struct{}))
	done()
	if closedWithin(ends, 10*time.Millisecond) {
		t.Error("told to end by the attachment ending of itself")
	}
}
