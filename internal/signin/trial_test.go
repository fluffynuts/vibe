package signin

import "testing"

// trialOf reads lines as a check's output would come, and gives what it made of them, and after which.
func trialOf(lines ...string) (Trial, int) {
	for i, l := range lines {
		if t, done := TrialLine([]byte(l)); done {
			return t, i + 1
		}
	}
	return TrialUnanswered, len(lines)
}

func TestATrialThatIsAnsweredWorks(t *testing.T) {
	got, _ := trialOf(`{"type":"system","subtype":"init"}`, `{"type":"assistant","message":{"content":[{"type":"text","text":"OK"}]}}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"OK"}`)
	if got.State != TrialWorks {
		t.Fatalf("got %+v", got)
	}
}

// Claude retries a refused key for minutes: the first refused retry it reports is the answer, and the check can end there.
func TestATrialIsRefusedAtTheFirstRefusedRetry(t *testing.T) {
	got, after := trialOf(`{"type":"system","subtype":"init"}`,
		`{"type":"system","subtype":"api_retry","attempt":3,"max_retries":10,"error_status":401,"error":"authentication_failed"}`,
		`{"type":"system","subtype":"api_retry","attempt":4,"max_retries":10,"error_status":401,"error":"authentication_failed"}`)
	if got.State != TrialRefused || after != 2 {
		t.Fatalf("got %+v after %d lines, want refused after the first refused retry", got, after)
	}
}

// An expired or missing sign-in is said at once, as an error on the agent's answer (the page's signed-out turn).
func TestATrialWithNoSignInIsSignedOut(t *testing.T) {
	got, _ := trialOf(`{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"Not logged in · Please run /login"}]}}`)
	if got.State != TrialSignedOut {
		t.Fatalf("got %+v", got)
	}
}

func TestATrialThatRetriesForAnotherReasonIsNotRefused(t *testing.T) {
	got, after := trialOf(`{"type":"system","subtype":"api_retry","attempt":3,"max_retries":10,"error_status":529,"error":"overloaded"}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"OK"}`)
	if got.State != TrialWorks || after != 2 {
		t.Fatalf("got %+v after %d lines: an overloaded API is retried, then answers", got, after)
	}
}

func TestATrialThatEndsInAnErrorFailedSayingWhy(t *testing.T) {
	got, _ := trialOf(`{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["the model is unavailable"]}`)
	if got.State != TrialFailed || got.Detail != "the model is unavailable" {
		t.Fatalf("got %+v", got)
	}
}

// A check that ends without an answer either way (cut short, or the agent printing nothing it knows) says it couldn't tell: never
// "works" on a guess, nor "refused".
func TestATrialWithNoAnswerCouldNotTell(t *testing.T) {
	got, _ := trialOf(`{"type":"system","subtype":"init"}`, `not json`)
	if got.State != TrialUnknown {
		t.Fatalf("got %+v", got)
	}
}

// What `claude auth status` says only that a credential is set: a trial that Anthropic refused it overrules "signed in".
func TestARefusedTrialOverrulesSignedIn(t *testing.T) {
	part := WithTrial(Part{State: SignedIn, Detail: "API key", Manual: claudeManual}, Trial{State: TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"})
	if part.State != Refused || part.Detail != "Anthropic refused the agent's credentials (401)" || len(part.Manual) == 0 {
		t.Fatalf("got %+v", part)
	}
}

func TestASignedOutTrialIsSignedOut(t *testing.T) {
	part := WithTrial(Part{State: Unknown, Manual: claudeManual}, Trial{State: TrialSignedOut, Detail: "the agent isn't signed in"})
	if part.State != SignedOut {
		t.Fatalf("got %+v", part)
	}
}

// A credential that sbx supplies can't be seen by claude (Unknown): an answered trial says it works.
func TestAWorkingTrialSaysSignedInWhereClaudeCouldNotTell(t *testing.T) {
	part := WithTrial(Part{State: Unknown, Detail: "sbx supplies this agent's credentials itself"}, Trial{State: TrialWorks})
	if part.State != SignedIn || part.Detail != "a prompt was answered" {
		t.Fatalf("got %+v", part)
	}
	kept := WithTrial(Part{State: SignedIn, Detail: "me@example.com"}, Trial{State: TrialWorks})
	if kept.State != SignedIn || kept.Detail != "me@example.com · a prompt was answered" {
		t.Fatalf("got %+v", kept)
	}
}

// A trial that couldn't tell changes nothing it doesn't know: it is said beside.
func TestATrialThatCouldNotTellChangesNothingButIsSaid(t *testing.T) {
	part := WithTrial(Part{State: SignedIn, Detail: "me@example.com"}, Trial{State: TrialUnknown, Detail: "the agent ended without answering"})
	if part.State != SignedIn || part.Detail != "me@example.com · the last check couldn't tell: the agent ended without answering" {
		t.Fatalf("got %+v", part)
	}
}

// A trial that failed is said as such, over a claude that says it is signed in: kept beside "Signed in", it left the card with
// no Sign in and the Conversation tab silent while every prompt failed (the VM, 2026-12-09: "couldn't verify your sign-in").
func TestATrialThatFailedIsACheckThatFailed(t *testing.T) {
	part := WithTrial(Part{State: SignedIn, Detail: "me@example.com"}, Trial{State: TrialFailed, Detail: "couldn't verify your sign-in"})
	if part.State != CheckFailed || part.Detail != "me@example.com · the last check failed: couldn't verify your sign-in" {
		t.Fatalf("got %+v", part)
	}
	// claude saying it is signed out says more: that is what to put right.
	if part := WithTrial(Part{State: SignedOut}, Trial{State: TrialFailed, Detail: "x"}); part.State != SignedOut {
		t.Fatalf("got %+v", part)
	}
}

// While a trial runs, the card says so, rather than what claude auth status said before it (a credential is set).
func TestATrialUnderWaySaysChecking(t *testing.T) {
	part := WithTrial(Part{State: SignedIn, Detail: "API key"}, Trial{State: TrialChecking})
	if part.State != Checking || part.Detail != "trying the agent with a tiny prompt…" {
		t.Fatalf("got %+v", part)
	}
}

// A check that worked says what was so then: claude saying now that it isn't signed in (a sign-out, a rebuild since) is not
// overruled by it.
func TestAWorkingTrialDoesNotOverruleASignedOutReading(t *testing.T) {
	part := WithTrial(Part{State: SignedOut, Manual: claudeManual}, Trial{State: TrialWorks})
	if part.State != SignedOut {
		t.Fatalf("got %+v", part)
	}
}
