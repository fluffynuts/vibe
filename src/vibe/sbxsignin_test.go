package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"vibe/internal/sbxrun"
)

type fakeSbxSignIn struct {
	after    string // what sbx says after the sign-in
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
}

func (f *fakeSbxSignIn) run() bool {
	return offerSbxSignIn(context.Background(), sbxSignInSteps{
		choose: func(question string, labels []string, def int) (int, bool) {
			f.asked = append(f.asked, question+"\n"+strings.Join(labels, "\n"))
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
			if f.after == "[]" {
				return f.after, nil
			}
			return f.after, errors.New("exit 1")
		},
		say:     func(line string) { f.messages = append(f.messages, line) },
		explain: func(line string) { f.explained = append(f.explained, line) },
		clock:   func() string { return f.clockOff },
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
