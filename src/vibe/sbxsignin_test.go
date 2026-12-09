package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"vibe/internal/running"
	"vibe/internal/sbxrun"
)

type fakeSbxSignIn struct {
	after string // what sbx says after the sign-in
	// afters, when set, is what sbx says at each look after a sign-in in turn, before after.
	afters   []string
	rechecks int
	picked   bool
	pick     int
	loginErr error
	// loginErrs, when set, is what each sign-in in turn fails with (nil: it works), before loginErr.
	loginErrs []error
	logins    int
	logouts   int
	asked     []string
	messages  []string
	// explained are the lines said so as to stand out (yellow, on a terminal).
	explained []string
	// clockOff is what the clock check says ("" for a clock that's right).
	clockOff string
	// picks, when set, answers each question in turn (pick after them); running is the vibe sessions a sign-out would end.
	picks    []int
	running  []string
	defaults []int
}

func (f *fakeSbxSignIn) run() bool {
	return offerSbxSignIn(context.Background(), sbxSignInSteps{
		choose: func(question string, labels []string, def int) (int, bool) {
			f.asked = append(f.asked, question+"\n"+strings.Join(labels, "\n"))
			f.defaults = append(f.defaults, def)
			if n := len(f.asked); n <= len(f.picks) {
				return f.picks[n-1], f.picked
			}
			return f.pick, f.picked
		},
		login: func() error {
			f.logins++
			if len(f.loginErrs) >= f.logins {
				return f.loginErrs[f.logins-1]
			}
			return f.loginErr
		},
		logout: func() error { f.logouts++; return nil },
		recheck: func(context.Context) (string, error) {
			f.rechecks++
			said := f.after
			if len(f.afters) >= f.rechecks {
				said = f.afters[f.rechecks-1]
			}
			if said == "[]" {
				return said, nil
			}
			return said, errors.New("exit 1")
		},
		say:     func(line string) { f.messages = append(f.messages, line) },
		explain: func(line string) { f.explained = append(f.explained, line) },
		clock:   func() string { return f.clockOff },
		running: func() []string { return f.running },
	})
}

func (f *fakeSbxSignIn) said() string { return strings.Join(f.messages, "\n") }

func TestSigningInIsOfferedAndGivenOnYes(t *testing.T) {
	f := &fakeSbxSignIn{after: "[]", picked: true, pick: 0}
	if !f.run() || f.logins != 1 {
		t.Fatalf("logins = %d", f.logins)
	}
	if !strings.Contains(f.said(), "signed in") {
		t.Errorf("it doesn't say it worked: %q", f.said())
	}
	q := f.asked[0]
	for _, want := range []string{"Docker", "Sign in now"} {
		if !strings.Contains(q, want) {
			t.Errorf("the question lacks %q:\n%s", want, q)
		}
	}
}

func TestDecliningLeavesSbxSignedOutAndSaysHowToByHand(t *testing.T) {
	f := &fakeSbxSignIn{picked: true, pick: 1}
	if f.run() || f.logins != 0 || !strings.Contains(f.said(), "sbx login") {
		t.Errorf("logins %d, said %q", f.logins, f.said())
	}
}

func TestNoAnswerAtAllIsTakenAsDeclining(t *testing.T) {
	f := &fakeSbxSignIn{picked: false}
	if f.run() || f.logins != 0 || !strings.Contains(f.said(), "sbx login") {
		t.Errorf("logins %d, said %q", f.logins, f.said())
	}
}

func TestASignInThatFailsIsAWarningWithTheReasonAndHowToByHand(t *testing.T) {
	f := &fakeSbxSignIn{picked: true, loginErr: errors.New("exit status 1")}
	if f.run() || !strings.Contains(f.said(), "WARNING") || !strings.Contains(f.said(), "exit status 1") || !strings.Contains(f.said(), "sbx login") {
		t.Errorf("said %q", f.said())
	}
}

func TestASignInThatSbxStillDoesNotAcceptIsSaidAndNotCountedAsDone(t *testing.T) {
	f := &fakeSbxSignIn{after: "error: not signed in to Docker", picked: true}
	if f.run() || !strings.Contains(f.said(), "WARNING") {
		t.Errorf("it called a sign-in that didn't take a success: %q", f.said())
	}
}

// sbx can say it signed in ("You are signed in [username: …]", "could not refresh sandbox policies in the running daemon") and
// still not be: sbx ls says "not signed in to Docker" (sbx v0.55 on Windows, 2026-12-09). Signing in again did nothing; signing
// out, then in, mended it. That is offered, asked first as it stops every running sandbox.
func TestASignInThatDoesNotTakeIsSignedOutOfThenSignedInAgain(t *testing.T) {
	f := &fakeSbxSignIn{afters: []string{"error: not signed in to Docker", "[]"}, picked: true, pick: 0}
	if !f.run() || f.logouts != 1 || f.logins != 2 {
		t.Fatalf("logouts %d, logins %d, said %q: want signed out once, then in again", f.logouts, f.logins, f.said())
	}
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "Sign sbx out") {
		t.Fatalf("the sign-out wasn't asked first: %q", f.asked)
	}
	why := strings.Join(f.explained, "\n")
	for _, want := range []string{"still isn't signed in", "signing out", "stops"} {
		if !strings.Contains(why, want) {
			t.Errorf("it doesn't say %q so as to stand out: explained %q", want, why)
		}
	}
}

// Answered no, nothing is signed out, and how to do it later is said.
func TestASignInThatDoesNotTakeSignsNothingOutWhenToldNo(t *testing.T) {
	f := &fakeSbxSignIn{afters: []string{"error: not signed in to Docker"}, picked: true, picks: []int{0, 1}}
	if f.run() || f.logouts != 0 || !strings.Contains(f.said(), "sbx logout") {
		t.Fatalf("logouts %d, said %q", f.logouts, f.said())
	}
}

// Signed out and in again and still not signed in: said, once, with no third sign-in.
func TestASignInThatStillDoesNotTakeAfterSigningOutIsSaidOnce(t *testing.T) {
	f := &fakeSbxSignIn{after: "error: not signed in to Docker", picked: true, pick: 0}
	if f.run() || f.logouts != 1 || f.logins != 2 || !strings.Contains(f.said(), "WARNING") {
		t.Fatalf("logouts %d, logins %d, said %q", f.logouts, f.logins, f.said())
	}
}

// sbx can't sign in over an expired sign-in it still holds ("completing login: token has invalid claims: token is expired"),
// and says nothing of the way out (docker/sbx-releases issue #958): vibe signs out first, then in again, for the user.
func TestAStaleSignInIsSignedOutOfThenSignedInAgain(t *testing.T) {
	f := &fakeSbxSignIn{after: "[]", picked: true, pick: 0, loginErrs: []error{fmt.Errorf("sbx login ended with exit code 1: %w", sbxrun.ErrStaleSignIn), nil}}
	if !f.run() || f.logouts != 1 || f.logins != 2 {
		t.Fatalf("logouts %d, logins %d, said %q: want signed out once, then in again", f.logouts, f.logins, f.said())
	}
	// It stands out among sbx's own lines (its WARNs and its sign-in's address and code), so the user sees why sbx is signed in
	// twice and why sandboxes stopped.
	why := strings.Join(f.explained, "\n")
	for _, want := range []string{"expired", "signing out", "stops", "#958"} {
		if !strings.Contains(why, want) {
			t.Errorf("it doesn't say %q so as to stand out: explained %q, said %q", want, why, f.said())
		}
	}
}

// Any other failure isn't taken for a stale sign-in: nothing is signed out.
func TestAnotherFailedSignInSignsNothingOut(t *testing.T) {
	f := &fakeSbxSignIn{picked: true, pick: 0, loginErr: errors.New("sbx login ended with exit code 1")}
	if f.run() || f.logouts != 0 {
		t.Errorf("logouts %d", f.logouts)
	}
}

// A clock that is off makes every token Docker hands out look expired on arrival ("token has invalid claims: token is
// expired"), the same words as a stale sign-in: signing out mends nothing then (and stops the sandboxes), so the clock is
// named instead (seen in a Windows VM whose timezone was wrong, signing in failing again and again).
func TestAnExpiredTokenWithTheClockOffNamesTheClockAndSignsNothingOut(t *testing.T) {
	f := &fakeSbxSignIn{after: "[]", picked: true, pick: 0, clockOff: "this machine's clock is about 10h0m0s behind the real time",
		loginErrs: []error{fmt.Errorf("sbx login ended with exit code 1: %w", sbxrun.ErrStaleSignIn)}}
	if f.run() || f.logouts != 0 || f.logins != 1 {
		t.Fatalf("logouts %d, logins %d: want no sign-out, and no second try", f.logouts, f.logins)
	}
	if why := strings.Join(f.explained, "\n"); !strings.Contains(why, "clock") {
		t.Errorf("the clock isn't named so as to stand out: explained %q, said %q", why, f.said())
	}
}

// Signing sbx out over a stale sign-in stops every running sandbox: it is asked first, its own question, naming the vibe
// sessions it would end (review #201); answered no, nothing is signed out, and how to do it later is said.
func TestSigningOutOverAStaleSignInIsAskedFirstNamingWhatItEnds(t *testing.T) {
	stale := fmt.Errorf("sbx login ended with exit code 1: %w", sbxrun.ErrStaleSignIn)
	f := &fakeSbxSignIn{after: "[]", picked: true, picks: []int{0, 1}, loginErrs: []error{stale},
		running: []string{"vibe in /work/a (PID 41)", "vibe in /work/b, headless (PID 42)"}}
	if f.run() || f.logouts != 0 || f.logins != 1 {
		t.Fatalf("logouts %d, logins %d: want no sign-out when told no", f.logouts, f.logins)
	}
	if len(f.asked) != 2 || !strings.Contains(f.asked[1], "stops every running sandbox") {
		t.Fatalf("asked %q: want a question of its own before signing out", f.asked)
	}
	for _, want := range []string{"/work/a", "/work/b"} {
		if !strings.Contains(f.said()+strings.Join(f.explained, "\n")+f.asked[1], want) {
			t.Errorf("%s isn't named as what signing out would end", want)
		}
	}
	if f.defaults[1] != 1 {
		t.Errorf("with sessions running, the question's default is %d: want no", f.defaults[1])
	}
	if !strings.Contains(f.said(), "sbx logout") || !strings.Contains(f.said(), "sbx login") {
		t.Errorf("doesn't say how to do it later: %q", f.said())
	}
}

// With nothing running, the question's default is yes: signing out ends nothing.
func TestSigningOutOverAStaleSignInWithNothingRunningDefaultsToYes(t *testing.T) {
	stale := fmt.Errorf("sbx login ended with exit code 1: %w", sbxrun.ErrStaleSignIn)
	f := &fakeSbxSignIn{after: "[]", picked: true, pick: 0, loginErrs: []error{stale, nil}}
	if !f.run() || f.logouts != 1 || f.logins != 2 {
		t.Fatalf("logouts %d, logins %d", f.logouts, f.logins)
	}
	if len(f.defaults) != 2 || f.defaults[1] != 0 {
		t.Errorf("defaults %v: want yes for the sign-out with nothing running", f.defaults)
	}
}

// The sessions a sign-out would end are the vibes in their folders, headless or not; a hold for a piece of work isn't one.
func TestTheSessionsASignOutWouldEndAreNamedByFolder(t *testing.T) {
	got := vibeSessions([]running.FolderClaim{
		{Folder: "/work/a", Claim: running.Claim{PID: 41}},
		{Folder: "/work/b", Claim: running.Claim{PID: 42, Headless: true}},
		{Folder: "/work/c", Claim: running.Claim{PID: 43, Work: "rebuilding sandbox 'c'"}},
	})
	if len(got) != 2 || got[0] != "vibe in /work/a (PID 41)" || got[1] != "vibe in /work/b, headless (PID 42)" {
		t.Errorf("got %q", got)
	}
}
