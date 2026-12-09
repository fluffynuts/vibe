package signin

import (
	"reflect"
	"testing"
)

// sbx secret ls as sbx prints it (seen 2026-12-08): an API key is "(stored)", a subscription sign-in "(oauth configured)".
const (
	heldKey     = "\n  SCOPE      TYPE      NAME        SECRET\n  (global)   service   anthropic   (stored)\n\n"
	heldSignIn  = "\n  SCOPE      TYPE      NAME        SECRET\n  (global)   service   anthropic   (oauth configured)\n\n"
	heldNothing = "\n  SCOPE      TYPE      NAME        SECRET\n\n"
)

func TestWhatSbxHoldsForClaudeIsReadFromItsSecrets(t *testing.T) {
	for _, c := range []struct{ out, want string }{
		{heldKey, HeldKey},
		{heldSignIn, HeldSignIn},
		{heldNothing, ""},
		{"\n  SCOPE   TYPE   NAME   SECRET\n  (global)   service   github   (stored)\n", ""},
		{"something sbx has never printed", ""},
	} {
		if got := HeldBySbx(c.out, "box"); got != c.want {
			t.Errorf("%q: got %q, want %q", c.out, got, c.want)
		}
	}
}

// A secret set for one sandbox is the one sbx hands it, over a global one; another sandbox's is nothing to this one.
func TestASandboxsOwnSecretIsTheOneItIsHanded(t *testing.T) {
	out := "  SCOPE   TYPE   NAME   SECRET\n  (global)   service   anthropic   (oauth configured)\n  box   service   anthropic   (stored)\n  other   service   anthropic   (stored)\n"
	if got := HeldBySbx(out, "box"); got != HeldKey {
		t.Errorf("box: got %q", got)
	}
	if got := HeldBySbx(out, "third"); got != HeldSignIn {
		t.Errorf("third: got %q", got)
	}
}

// A sandbox made while sbx held an API key is handed that key until it is rebuilt: once sbx holds a sign-in instead, the
// agent fails however it is signed in, not always with a 401, and only a rebuild mends it. That is said whatever the card
// read, unless a prompt was answered since.
func TestASandboxMadeForAKeyWhileSbxHoldsASignInNeedsARebuild(t *testing.T) {
	signedIn := Part{State: SignedIn, Detail: "me@x.org · the last check failed: couldn't verify your sign-in"}
	got := WithHeld(signedIn, "apikey", HeldSignIn, Trial{State: TrialFailed})
	if got.State != NeedsRebuild || got.Detail == signedIn.Detail {
		t.Fatalf("got %+v", got)
	}
	for _, c := range []struct {
		mode, held string
		trial      TrialState
	}{
		{"apikey", HeldKey, TrialFailed},
		{"oauth", HeldSignIn, TrialFailed},
		{"apikey", "", TrialFailed},
		{"apikey", HeldSignIn, TrialWorks},
	} {
		if got := WithHeld(signedIn, c.mode, c.held, Trial{State: c.trial}); !reflect.DeepEqual(got, signedIn) {
			t.Errorf("%+v: got %+v", c, got)
		}
	}
}
