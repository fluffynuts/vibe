package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vibe/internal/cliargs"
	"vibe/internal/fscopy"
	"vibe/internal/sbxrun"
	"vibe/internal/signin"
)

// sbxReadyWithin bounds each sbx call made to get sbx ready.
const sbxReadyWithin = 30 * time.Second

// sbxReadySteps are what getting sbx ready does, apart so that tests can answer for them.
type sbxReadySteps struct {
	// probe is what `sbx ls` printed, and its error; policyProbe the same of `sbx policy ls`, which is where sbx asks for its
	// network policy once signed in (`sbx ls` doesn't).
	probe       func(ctx context.Context) (string, error)
	policyProbe func(ctx context.Context) (string, error)
	// policy asks for the network policy sbx is waiting for, and gives it; signIn offers to sign sbx in. Each says whether
	// it did what was needed (declining, or failing, is not).
	policy func(ctx context.Context) bool
	signIn func(ctx context.Context) bool
	// chosenBefore says vibe has had a policy chosen on this machine before (given, or sbx refused another as already chosen).
	chosenBefore func() bool
}

// policyWanted says, from what `sbx policy ls` printed (and its error), whether sbx has no network policy yet. With no
// terminal to ask on, sbx says "global network policy has not been initialized" (exit 1); with one it shows its menu; and a
// listing that works but lacks the local-policy row (the global one `sbx policy init` makes) is taken for none, unless vibe
// has had one chosen here before, in case a version of sbx names the row differently. Any other failure is left alone: it is
// not known to be this one.
func policyWanted(out string, err error, chosenBefore bool) bool {
	if signin.Docker(out, err, false).State == signin.NeedsPolicy {
		return true
	}
	return err == nil && !chosenBefore && !strings.Contains(out, "local-policy")
}

// maxSbxReadyRounds is how many things sbx may ask for, one after another: its policy, and its sign-in, and the policy again,
// since it may ask for either before the other.
const maxSbxReadyRounds = 3

// run looks at sbx, and while it is waiting for something vibe can give it (a network policy, a sign-in), gives it, and
// looks again. When sbx is ready that is an `sbx ls` and an `sbx policy ls`, and nothing said.
func (s sbxReadySteps) run(ctx context.Context) {
	for i := 0; i < maxSbxReadyRounds; i++ {
		out, err := s.probe(ctx)
		var done bool
		switch signin.Docker(out, err, ctx.Err() != nil).State {
		case signin.NeedsPolicy:
			done = s.policy(ctx)
		case signin.SignedOut:
			done = s.signIn(ctx)
		case signin.SignedIn:
			// Signed in; sbx may still be waiting to be told its policy, which it asks of `policy ls`.
			out, err = s.policyProbe(ctx)
			chosen := s.chosenBefore != nil && s.chosenBefore()
			if !policyWanted(out, err, chosen) {
				return
			}
			done = s.policy(ctx)
		default:
			return
		}
		if !done {
			return
		}
	}
}

// getsSbxReadyFirst says whether args start or make a sandbox (the plain start, a restart, a headless start, a rebuild),
// which is where the questions of getting sbx ready belong; the other commands act on what is there, and need none.
func getsSbxReadyFirst(args cliargs.Args) bool {
	return args.ExclusiveActions() == 0 || args.Rebuilds() || args.Headless
}

// ensureSbxReady gets sbx ready before anything is asked of it: the network policy it wants chosen, and its sign-in to
// Docker, offered on the terminal, rather than sbx's own error (or question, which a command with no one to answer
// fails). It does nothing without a terminal, or with -f, where nobody can be asked.
func ensureSbxReady() {
	if !sbxrun.Available() || !interactive() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	sbxReadySteps{
		probe:       func(ctx context.Context) (string, error) { return probeWithin(ctx, "ls") },
		policyProbe: func(ctx context.Context) (string, error) { return probeWithin(ctx, "policy", "ls") },
		policy:      func(ctx context.Context) bool { return askNetworkPolicy(ctx, realNetworkPolicySteps()) },
		signIn:      func(context.Context) bool { return sbxrun.OfferSignIn() },
	}.run(ctx)
}

// getSbxReady is ensureSbxReady, for a start; a variable so that tests can stand in for sbx's questions and see the start go on.
var getSbxReady = ensureSbxReady

// readyToCreate looks at sbx again just before a sandbox is created on the terminal: its sign-in may have lapsed during the
// questions asked since the start looked (a long wait at one), and sbx create, drawing its progress on the terminal itself,
// can't have its words read to catch that. A sign-in made earlier and lapsed since is offered again (sbxrun.OfferSignInAgain).
// A variable for tests.
var readyToCreate = func() {
	if !sbxrun.Available() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	sbxReadySteps{
		probe:       func(ctx context.Context) (string, error) { return probeWithin(ctx, "ls") },
		policyProbe: func(ctx context.Context) (string, error) { return probeWithin(ctx, "policy", "ls") },
		policy:      func(ctx context.Context) bool { return askNetworkPolicy(ctx, realNetworkPolicySteps()) },
		signIn:      func(context.Context) bool { return sbxrun.OfferSignInAgain() },
	}.run(ctx)
}

// canAskOnTerminal says whether there is a terminal to ask on; a variable for tests.
var canAskOnTerminal = interactive

// probeWithin is an sbx command, given sbxReadyWithin.
func probeWithin(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, sbxReadyWithin)
	defer cancel()
	out, err := sbxrun.Probe(ctx, args...)
	if ctx.Err() != nil {
		err = ctx.Err() // what killed it was the wait, not sbx
	}
	return out, err
}

// policyChosenFile is where vibe notes that a network policy has been chosen on this machine, so that a listing it can't
// read as having one doesn't have the question asked at every start.
func policyChosenFile() string { return filepath.Join(vibeHomeDir(), "sbx-policy-chosen") }

func policyChosenBefore() bool {
	_, err := os.Stat(policyChosenFile())
	return err == nil
}

func rememberPolicyChosen() {
	if err := os.MkdirAll(filepath.Dir(policyChosenFile()), 0o755); err == nil {
		fscopy.WriteWholeMode(policyChosenFile(), []byte("a network policy has been chosen for sbx on this machine\n"), 0o644)
	}
}
