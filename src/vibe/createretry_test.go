package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// sbxThere stands in for asking sbx whether the sandbox is there after a failed create.
func sbxThere(t *testing.T, there bool, err error) {
	t.Helper()
	old := sandboxExists
	t.Cleanup(func() { sandboxExists = old })
	sandboxExists = func(string) (bool, error) { return there, err }
}

// creates is a create that fails with each of fails in turn, then works; it counts its calls.
func creates(fails ...error) (func() error, *int) {
	calls := new(int)
	return func() error {
		*calls++
		if *calls <= len(fails) {
			return fails[*calls-1]
		}
		return nil
	}, calls
}

var unpackFailed = errors.New(`unpacking image: apply layer error: failed to extract layer sha256:04e3: failed to convert tar to erofs: exit status 3`)

// sbx failed to unpack the agent's image making a sandbox for a page's rebuild (Windows, 2026-12-09), which left the user with no
// sandbox and a log that didn't say the failure was sbx's: it is said plainly, and tried once more, as such a failure can pass.
func TestASandboxSbxFailedToCreateIsSaidPlainlyAndTriedOnceMore(t *testing.T) {
	sbxThere(t, false, nil)
	create, calls := creates(unpackFailed)
	var err error
	said := strings.Join(notesOf(func() { err = createOnceMore(context.Background(), "box", create) }), "\n")
	if err != nil || *calls != 2 {
		t.Fatalf("err %v, calls %d", err, *calls)
	}
	for _, want := range []string{"sbx couldn't create sandbox 'box'", "couldn't unpack", "space", "trying once more"} {
		if !strings.Contains(said, want) {
			t.Errorf("didn't say %q:\n%s", want, said)
		}
	}
}

// Once more only: a failure that is the profile's own fails the same way each time.
func TestASandboxThatFailsTwiceIsNotTriedAThirdTime(t *testing.T) {
	sbxThere(t, false, nil)
	create, calls := creates(unpackFailed, unpackFailed, unpackFailed)
	var err error
	said := strings.Join(notesOf(func() { err = createOnceMore(context.Background(), "box", create) }), "\n")
	if err == nil || *calls != 2 || !strings.Contains(said, "failed again") {
		t.Fatalf("err %v, calls %d, said:\n%s", err, *calls, said)
	}
}

// A create that left a sandbox behind (half made), or of which sbx can't say, isn't tried again: a second would collide with it.
func TestACreateThatLeftASandboxOrCannotTellIsNotTriedAgain(t *testing.T) {
	for _, c := range []struct {
		there bool
		err   error
	}{{true, nil}, {false, errors.New("sbx didn't answer")}} {
		sbxThere(t, c.there, c.err)
		create, calls := creates(unpackFailed)
		var err error
		notesOf(func() { err = createOnceMore(context.Background(), "box", create) })
		if err == nil || *calls != 1 {
			t.Errorf("%+v: err %v, calls %d", c, err, *calls)
		}
	}
}

// A create cut short by its caller (Cancel on the page, Ctrl-C) isn't tried again.
func TestACancelledCreateIsNotTriedAgain(t *testing.T) {
	sbxThere(t, false, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	create, calls := creates(context.Canceled)
	if err := createOnceMore(ctx, "box", create); err == nil || *calls != 1 {
		t.Fatalf("err %v, calls %d", err, *calls)
	}
}

// A failure vibe doesn't know the words of is still said to be sbx's, without a guess at why.
func TestAnUnknownCreateFailureIsSaidToBeSbxsWithoutAGuess(t *testing.T) {
	sbxThere(t, true, nil)
	create, _ := creates(errors.New("exit status 1"))
	said := strings.Join(notesOf(func() { createOnceMore(context.Background(), "box", create) }), "\n")
	if !strings.Contains(said, "sbx couldn't create sandbox 'box'") || strings.Contains(said, "unpack") {
		t.Fatalf("said:\n%s", said)
	}
}
