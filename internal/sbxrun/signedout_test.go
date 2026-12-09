package sbxrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vibe/internal/sbxtest"
)

// signedOutSbx puts an sbx on PATH that says it isn't signed in to Docker until a file named signed-in is beside it, which
// the sign-in it returns makes (or, with works false, doesn't); calls counts the sbx commands run.
func signedOutSbx(t *testing.T, works bool) (signIn func() bool, offered *int, calls func() int) {
	t.Helper()
	// Whether it is signed in is settled before the call is counted: a test that waits on the count to sign in then knows each
	// call counted has already found it signed out. Counted first, a call could be counted, the sign-in made, and the call then
	// find itself signed in (macOS CI, 2026-12-09: 5 runs, not 6).
	dir := sbxtest.OnPath(t, `here="$(dirname "$0")"
if [ -f "$here/signed-in" ]; then in=1; else in=0; fi
echo x >>"$here/calls"
if [ "$in" = 0 ]; then echo "error: not signed in to Docker" >&2; echo "  try: sbx login" >&2; exit 1; fi
[ "$1" = ls ] && { echo '[]'; exit 0; }
echo "done $*"
exit 0
`)
	n := 0
	offered = &n
	signIn = func() bool {
		n++
		if works {
			os.WriteFile(filepath.Join(dir, "signed-in"), nil, 0o644)
		}
		return true
	}
	calls = func() int {
		data, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return strings.Count(string(data), "x")
	}
	return signIn, offered, calls
}

func withSignInOffered(t *testing.T, offer func() bool) {
	t.Helper()
	var was func() bool
	if p := signIn.Load(); p != nil {
		was = *p
	}
	SetSignIn(offer)
	resetSignInOffer()
	t.Cleanup(func() { SetSignIn(was); resetSignInOffer() })
}

// Try, fail, fix, retry once: an sbx command that finds sbx signed out of Docker offers the sign-in, and is run again once it
// has been made (the user: vibe -c refused for Docker's sign-in, which only a whole new vibe got past).
func TestACommandThatFindsSbxSignedOutOffersTheSignInAndRunsAgain(t *testing.T) {
	signIn, offered, calls := signedOutSbx(t, true)
	withSignInOffered(t, signIn)
	if _, err := Exists("box"); err != nil {
		t.Fatalf("got %v", err)
	}
	if *offered != 1 || calls() != 2 {
		t.Errorf("sign-in offered %d times, sbx run %d times: want once, then the command again", *offered, calls())
	}
}

// A sign-in that didn't mend it isn't offered again, nor any command run more than once again: the user is told, not kept going
// round. (The second command, finding the sign-in made, runs again once, as one beside the sign-in would: review #199.)
func TestASignInThatDoesNotMendItEndsWithWhatSbxSaidAndThatItWasTried(t *testing.T) {
	signIn, offered, calls := signedOutSbx(t, false)
	withSignInOffered(t, signIn)
	said, err := captureOutContext(t.Context(), "ls")
	if err == nil || !strings.Contains(said, "not signed in") || !strings.Contains(err.Error(), "signed in") || !strings.Contains(err.Error(), "again") {
		t.Fatalf("said %q, got %v", said, err)
	}
	if _, err := captureOutContext(t.Context(), "ls"); err == nil {
		t.Fatal("worked")
	}
	if *offered != 1 || calls() != 4 {
		t.Errorf("sign-in offered %d times, sbx run %d times: want one offer, and each command run again no more than once", *offered, calls())
	}
}

// Where nobody can be asked (the page, a headless vibe, -f), no sign-in is set: the command fails as sbx said, once.
func TestWithNobodyToAskASignedOutCommandFailsAsSbxSaid(t *testing.T) {
	_, _, calls := signedOutSbx(t, true)
	withSignInOffered(t, nil)
	if said, err := captureOutContext(t.Context(), "ls"); err == nil || !strings.Contains(said, "not signed in") {
		t.Fatalf("said %q, got %v", said, err)
	}
	if calls() != 1 {
		t.Errorf("sbx run %d times", calls())
	}
}

// Any other failure isn't a sign-in's to mend: nothing is offered, nothing run again.
func TestAnotherFailureOffersNoSignIn(t *testing.T) {
	sbxtest.OnPath(t, `echo "error: something else" >&2
exit 1
`)
	n := 0
	withSignInOffered(t, func() bool { n++; return true })
	if _, err := captureOutContext(t.Context(), "ls"); err == nil || n != 0 {
		t.Fatalf("got %v, offered %d times", err, n)
	}
}

// What a sandbox's command prints is the agent's to make: "not signed in" there (its own program's) is not sbx's, and offers nothing.
func TestASandboxsOwnWordsAboutSigningInOfferNothing(t *testing.T) {
	sbxtest.OnPath(t, `echo "you are not signed in to the app"
exit 1
`)
	n := 0
	withSignInOffered(t, func() bool { n++; return true })
	if _, err := ExecStdout(t.Context(), "box", "app"); err == nil || n != 0 {
		t.Fatalf("got %v, offered %d times", err, n)
	}
}

// A command attached to the terminal (stop, a session) is seen to fail for the sign-in too: sbx's words go to the terminal and
// are read as they pass.
func TestACommandOnTheTerminalThatFindsSbxSignedOutIsRunAgainAfterTheSignIn(t *testing.T) {
	signIn, offered, calls := signedOutSbx(t, true)
	withSignInOffered(t, signIn)
	code, err := Stop("box")
	if err != nil || code != 0 || *offered != 1 || calls() != 2 {
		t.Fatalf("code %d, err %v; offered %d, run %d times", code, err, *offered, calls())
	}
}

// Probe reads sbx's answer for callers that see to the sign-in themselves (the card, getting sbx ready): it offers none.
func TestAProbeOffersNoSignIn(t *testing.T) {
	signIn, offered, calls := signedOutSbx(t, true)
	withSignInOffered(t, signIn)
	if said, err := Probe(t.Context(), "ls"); err == nil || !strings.Contains(said, "not signed in") || *offered != 0 || calls() != 1 {
		t.Fatalf("said %q, err %v; offered %d, run %d times", said, err, *offered, calls())
	}
}

// Where no sign-in can be offered (the page is up, -f, no terminal), sbx's stderr is the terminal itself, as it was: a pipe
// can change what sbx, and the agent's terminal program it attaches, make of the terminal. Only where one can be offered is
// it read as it passes.
func TestSbxsStderrIsTheTerminalUnlessASignInCanBeOffered(t *testing.T) {
	var seen tail
	withSignInOffered(t, nil)
	if w := terminalStderr(&seen); w != os.Stderr {
		t.Errorf("with no sign-in to offer, sbx's stderr is %T, not the terminal", w)
	}
	withSignInOffered(t, func() bool { return true })
	if w := terminalStderr(&seen); w == os.Stderr {
		t.Error("with a sign-in to offer, sbx's stderr isn't read, so a signed-out sbx can't be seen")
	}
}

// Commands run side by side (--stop-all's stops) that find sbx signed out at once share one offer: the first asks, the others
// wait for its answer and then run again too, rather than failing at once with sbx's words (review #189). Run with -race, it
// also shows the offer is read and set without a race.
func TestCommandsThatFindSbxSignedOutAtOnceShareOneSignIn(t *testing.T) {
	signIn, offered, calls := signedOutSbx(t, true)
	// The sign-in is made once all three have found sbx signed out: no sleep standing in for that (review #199).
	afterAll := func() bool {
		for until := time.Now().Add(10 * time.Second); calls() < 3 && time.Now().Before(until); {
			time.Sleep(time.Millisecond)
		}
		return signIn()
	}
	withSignInOffered(t, afterAll)
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() { _, err := captureOutContext(t.Context(), "ls"); errs <- err }()
	}
	for i := 0; i < 3; i++ {
		if err := <-errs; err != nil {
			t.Errorf("a command failed: %v", err)
		}
	}
	if *offered != 1 || calls() != 6 {
		t.Errorf("offered %d times, sbx run %d times: want one offer, and each command run again once", *offered, calls())
	}
}

func resetSignInOffer() {
	signInOffer.mu.Lock()
	defer signInOffer.mu.Unlock()
	signInOffer.asking, signInOffer.answered, signInOffer.ok = nil, false, false
}

// Once the offer has been answered yes, a command that found sbx signed out before the sign-in ended (beside the one that asked)
// but asks after it is given that yes, and runs again, rather than failing though sbx is signed in now; nobody is asked twice
// (review #199).
func TestAnOfferAnsweredYesIsGivenToThoseWhoAskAfter(t *testing.T) {
	asked := 0
	withSignInOffered(t, func() bool { asked++; return true })
	if !OfferSignIn() || !OfferSignIn() {
		t.Fatal("a sign-in made was not given to the second asking")
	}
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}
}

// A command with a short deadline (how long sbx may take) whose sign-in outlasts it is run again with as long as it had at
// first, not with the deadline the sign-in used up: signed in, the user gets the answer, not "context deadline exceeded"
// (review #200).
func TestACommandWhoseSignInOutlastsItsDeadlineIsGivenItsTimeAgain(t *testing.T) {
	signIn, _, calls := signedOutSbx(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	withSignInOffered(t, func() bool {
		<-ctx.Done() // the user takes longer than the command was given
		return signIn()
	})
	if _, err := captureOutContext(ctx, "ls"); err != nil {
		t.Fatalf("got %v, want the command run again, with its time again", err)
	}
	if calls() != 2 {
		t.Errorf("sbx run %d times", calls())
	}
}

// A command whose caller gave up (cancelled, not timed out) during the sign-in isn't run again: it says sbx is signed in now,
// and that it wasn't run.
func TestACommandCancelledDuringTheSignInIsNotRunAgainAndSaysSo(t *testing.T) {
	signIn, _, calls := signedOutSbx(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	withSignInOffered(t, func() bool {
		cancel()
		return signIn()
	})
	_, err := captureOutContext(ctx, "ls")
	if err == nil || !strings.Contains(err.Error(), "signed in") || !strings.Contains(err.Error(), "wasn't run again") {
		t.Fatalf("got %v", err)
	}
	if calls() != 1 {
		t.Errorf("sbx run %d times", calls())
	}
}

// A command on the terminal that fails again after a sign-in says so as it always does, by its exit code alone: the second
// failure, wrapped as having followed a sign-in, is still read as an exit code (review #202).
func TestATerminalCommandFailingAgainAfterASignInGivesItsCodeAlone(t *testing.T) {
	signIn, _, _ := signedOutSbx(t, false)
	withSignInOffered(t, signIn)
	code, err := Stop("box")
	if code == 0 || err != nil {
		t.Errorf("code %d, err %v: want the exit code alone", code, err)
	}
}

// sbx create on the terminal is given the terminal itself as its stderr (its build progress is drawn there), so what it says
// isn't read: a signed-out sbx is said in its own words, with no sign-in offered here; the start looks at sbx just before
// creating instead (review #203).
func TestACreateOnTheTerminalHasTheTerminalItselfAndOffersNoSignIn(t *testing.T) {
	_, offered, _ := signedOutSbx(t, true)
	withSignInOffered(t, func() bool { *offered++; return true })
	if err := Create(t.Context(), CreateOpts{Name: "box", KitDir: t.TempDir(), Agent: "claude", Target: t.TempDir(), NoInput: true}); err == nil {
		t.Fatal("created though sbx is signed out")
	}
	if *offered != 0 {
		t.Errorf("offered a sign-in %d times from a create on the terminal, whose words aren't read", *offered)
	}
}

// A sign-in made earlier in the command that has lapsed since (a long wait at a question) is offered again where vibe looks on
// purpose, just before creating; one declined earlier isn't asked again (review #203).
func TestASignInMadeEarlierIsOfferedAgainOnceItHasLapsed(t *testing.T) {
	asked := 0
	answer := true
	withSignInOffered(t, func() bool { asked++; return answer })
	if !OfferSignIn() || asked != 1 {
		t.Fatalf("first offer: asked %d", asked)
	}
	if !OfferSignInAgain() || asked != 2 {
		t.Errorf("a sign-in made earlier, lapsed since, wasn't offered again: asked %d", asked)
	}
	resetSignInOffer()
	answer = false
	OfferSignIn()
	if OfferSignInAgain() || asked != 3 {
		t.Errorf("a sign-in declined earlier was asked again: asked %d", asked)
	}
}
