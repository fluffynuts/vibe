package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"vibe/internal/companion"
	"vibe/internal/layout"
	"vibe/internal/running"
	"vibe/internal/sbxtest"
	"vibe/internal/signin"
)

// sayingThen stands in for the trial's exec: it says lines, then waits until it is ended (its context), as Claude retrying does.
func sayingThen(lines ...string) func(ctx context.Context, onLine func([]byte)) error {
	return func(ctx context.Context, onLine func([]byte)) error {
		for _, l := range lines {
			onLine([]byte(l))
		}
		<-ctx.Done()
		return ctx.Err()
	}
}

// A refused key is known at the first refused retry: the trial ends there rather than waiting out Claude's retries.
func TestATrialEndsAtTheFirstRefusal(t *testing.T) {
	began := time.Now()
	got := runTrial(context.Background(), sayingThen(`{"type":"system","subtype":"api_retry","attempt":3,"error_status":401,"error":"authentication_failed"}`))
	if got.State != signin.TrialRefused || time.Since(began) > 5*time.Second {
		t.Fatalf("got %+v after %s", got, time.Since(began))
	}
}

func TestATrialThatNeverAnswersEndsAtItsLimitSayingSo(t *testing.T) {
	was := trialWithin
	trialWithin = 50 * time.Millisecond
	t.Cleanup(func() { trialWithin = was })
	got := runTrial(context.Background(), sayingThen(`{"type":"system","subtype":"init"}`))
	if got.State != signin.TrialUnknown || got.Detail != "the agent didn't answer within 50ms" {
		t.Fatalf("got %+v", got)
	}
}

func TestATrialThatCannotBeRunSaysWhy(t *testing.T) {
	got := runTrial(context.Background(), func(context.Context, func([]byte)) error {
		return errors.New("sbx: sandbox not running\nmore")
	})
	if got.State != signin.TrialUnknown || got.Detail != "the check couldn't be run: sbx: sandbox not running" {
		t.Fatalf("got %+v", got)
	}
}

// The card shows the last trial of its sandbox's agent with what claude auth status says.
func TestTheCardShowsTheLastTrialOfItsSandbox(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	trials.record("box", signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"})
	status := checkSignIn(context.Background(), "box", "claude", signInProbes{
		sbx:     func(context.Context) (string, error) { return "NAME\nbox", nil },
		running: func(context.Context) (bool, bool) { return true, true },
		claude: func(context.Context) (string, string, error) {
			return "api-key", `{"loggedIn":true,"authMethod":"apiKey"}`, nil
		},
	})
	if status.AgentPart.State != signin.Refused {
		t.Fatalf("got %+v", status.AgentPart)
	}
}

// The trial at start is on unless the profile says not, and the choice is kept in the profile's preferences.
func TestTheTrialAtStartIsOnUntilTurnedOffAndTheChoiceIsKept(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	kept := profileChoice{lay: lay, profile: "p"}
	if on, err := kept.checkSignInAtStart(); err != nil || !on {
		t.Fatalf("by default: %v, %v", on, err)
	}
	if err := kept.setCheckSignInAtStart(false); err != nil {
		t.Fatal(err)
	}
	if on, err := kept.checkSignInAtStart(); err != nil || on {
		t.Fatalf("turned off: %v, %v", on, err)
	}
	if prefs, _ := os.ReadFile(lay.HomePath("profiles", "p", "user-preferences.yaml")); !strings.Contains(string(prefs), "checkSignIn: false") {
		t.Fatalf("preferences: %q", prefs)
	}
}

// At a start, the agent is tried (unless the profile says not), and what is wrong is said in vibe's log; a check that works says
// nothing.
func TestAStartTriesTheAgentAndSaysWhenItIsRefused(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	kept := profileChoice{lay: lay, profile: "p"}
	tried := 0
	try := func(found signin.Trial) func(context.Context) signin.Trial {
		return func(context.Context) signin.Trial { tried++; return found }
	}
	said := strings.Join(notesOf(func() {
		trySignInAtStart("box", kept, try(signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"}))
	}), "\n")
	if tried != 1 || !strings.Contains(said, "WARNING") || !strings.Contains(said, "refused") || !strings.Contains(said, "sbx secret rm anthropic -f") {
		t.Fatalf("tried %d, said:\n%s", tried, said)
	}
	if said := notesOf(func() { trySignInAtStart("box", kept, try(signin.Trial{State: signin.TrialWorks})) }); len(said) != 0 {
		t.Fatalf("a working agent said %q", said)
	}
	if err := kept.setCheckSignInAtStart(false); err != nil {
		t.Fatal(err)
	}
	trySignInAtStart("box", kept, try(signin.Trial{State: signin.TrialWorks}))
	if tried != 2 {
		t.Fatalf("tried %d times: want none once the profile says not", tried)
	}
}

// The card's sign-in opens no tab of its own in the host's browser: sbx's xdg-open is told there is no display, so the
// address is only the card's to offer.
func TestTheCardsSignInOpensNoBrowserTab(t *testing.T) {
	if !strings.HasPrefix(agentLoginCommand, "SBX_NO_DISPLAY=1 ") || !strings.HasSuffix(agentLoginCommand, "claude auth login") {
		t.Fatalf("the agent's sign-in is %q", agentLoginCommand)
	}
}

// A check that fails some other way than a refusal is warned of too: it said nothing, and every prompt failed (the VM, 2026-12-09).
func TestAStartSaysWhenTheAgentFailsItsCheck(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	said := strings.Join(notesOf(func() {
		trySignInAtStart("box", profileChoice{lay: lay, profile: "p"}, func(context.Context) signin.Trial {
			return signin.Trial{State: signin.TrialFailed, Detail: "couldn't verify your sign-in"}
		})
	}), "\n")
	if !strings.Contains(said, "WARNING") || !strings.Contains(said, "couldn't verify your sign-in") || !strings.Contains(said, "Sign-in") {
		t.Fatalf("said:\n%s", said)
	}
}

// A restart stops the sandbox under a terminal session in it: another vibe in the folder, not this headless one, nor a piece of
// work (a rebuild) another vibe holds the folder for.
func TestTerminalSessionsAreTheOtherVibesInTheFolder(t *testing.T) {
	claims := []running.Claim{{PID: 10, Headless: true}, {PID: 11}, {PID: 12, Work: "rebuilding sandbox 'box'"}}
	got := terminalSessions(claims, 10)
	if len(got) != 1 || got[0] != "a terminal session (vibe, PID 11)" {
		t.Fatalf("got %q", got)
	}
}

// A page served by a terminal vibe (not a headless one) is that terminal's session's: a restart for a sign-in would cut it off
// too, so it is named, as "this terminal's session", and the restart waits to be told (review #196).
func TestATerminalVibesOwnSessionIsNamedAsWhatARestartWouldStop(t *testing.T) {
	claims := []running.Claim{{PID: 11}, {PID: 13}}
	got := terminalSessions(claims, 13)
	if len(got) != 2 || got[0] != "a terminal session (vibe, PID 11)" || got[1] != "this terminal's session (vibe, PID 13)" {
		t.Fatalf("got %q", got)
	}
}

// What the card says a restart would stop is read with this vibe's own session in it: read without (as running.Claims does), a
// terminal vibe serving the page never named its own session, and the restart for a sign-in went ahead under its agent.
func TestTheCardsListOfWhatARestartStopsHasTheTerminalVibeServingIt(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	target := t.TempDir()
	s, err := running.Register(lay.Home, target)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Release()
	trial := signInTrialFor("box", "claude", target, profileChoice{lay: lay, profile: "p"})
	want := fmt.Sprintf("this terminal's session (vibe, PID %d)", os.Getpid())
	if got := trial.Busy(); len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want [%q]", got, want)
	}
}

// A terminal session's start tries the agent as a headless one's does, so its page's card doesn't go by the sign-in files
// alone, but says nothing on the terminal, which is the agent's own.
func TestATerminalStartTriesTheAgentWithoutSayingSo(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	kept := profileChoice{lay: lay, profile: "p"}
	tried := 0
	said := notesOf(func() {
		trySignInQuietlyAtStart("box", kept, func(context.Context) signin.Trial {
			tried++
			return signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"}
		})
	})
	if tried != 1 || len(said) != 0 {
		t.Fatalf("tried %d, said %q", tried, said)
	}
}

// A trial is recorded as checking while it runs, so the card says so in the meantime.
func TestATrialIsCheckingWhileItRuns(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	var during signin.Trial
	tryWith(context.Background(), "box", func(ctx context.Context, onLine func([]byte)) error {
		during, _ = trials.of("box")
		onLine([]byte(`{"type":"result","subtype":"success","is_error":false}`))
		return nil
	})
	if during.State != signin.TrialChecking {
		t.Fatalf("during the trial: %+v", during)
	}
	if after, _ := trials.of("box"); after.State != signin.TrialWorks {
		t.Fatalf("after it: %+v", after)
	}
}

// A sandbox found stopped and started again (sbx stops an idle one; the page wakes it) runs its start-up again: one whose last
// trial worked isn't tried again, as that costs tokens each wake; one refused, or never tried, is (a refusal costs none, and
// trying again is how a mended key is found).
func TestAStartUpAgainTriesTheAgentOnlyIfTheLastTrialDidNotWork(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	kept := profileChoice{lay: lay, profile: "p"}
	t.Cleanup(func() { trials.forget("box") })
	tried := 0
	try := func(context.Context) signin.Trial { tried++; return signin.Trial{State: signin.TrialWorks} }
	for _, last := range []signin.TrialState{signin.TrialRefused, signin.TrialSignedOut, signin.TrialUnknown} {
		trials.record("box", signin.Trial{State: last})
		tried = 0
		trySignInAtStart("box", kept, try)
		if tried != 1 {
			t.Errorf("last %s: tried %d times, want once", last, tried)
		}
	}
	trials.record("box", signin.Trial{State: signin.TrialWorks})
	tried = 0
	trySignInAtStart("box", kept, try)
	if tried != 0 {
		t.Errorf("last worked: tried %d times, want none", tried)
	}
}

// A shell open into the sandbox (vibe -c) is cut off by a restart: the restart for a new sign-in names it, and waits to be told.
func TestAShellInTheSandboxIsNamedAsWhatARestartWouldStop(t *testing.T) {
	if got := openShells([]int{4242}); len(got) != 1 || got[0] != "a shell in the sandbox (vibe -c, PID 4242)" {
		t.Fatalf("got %q", got)
	}
}

// A sandbox made while sbx held an API key (SBX_CRED_ANTHROPIC_MODE=apikey) is handed it for good: refused there, the card says
// that a sign-in takes effect only once the sandbox is rebuilt, beside the sign-in's own "Signed in." (the user: "Schrödinger's
// auth", Refused and Signed in at once).
func TestARefusalOnASandboxMadeForAnAPIKeySaysASignInNeedsARebuild(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	trials.record("box", signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"})
	card := func(mode string) signin.Part {
		return checkSignIn(context.Background(), "box", "claude", signInProbes{
			sbx:     func(context.Context) (string, error) { return "NAME\nbox", nil },
			running: func(context.Context) (bool, bool) { return true, true },
			claude: func(context.Context) (string, string, error) {
				return mode, `{"loggedIn":true,"authMethod":"claude.ai"}`, nil
			},
			held: func(context.Context) (string, error) { return "  (global)   service   anthropic   (stored)\n", nil },
		}).AgentPart
	}
	part := card("apikey")
	if part.State != signin.Refused || !strings.Contains(part.Detail, "API key") || !strings.Contains(part.Detail, "rebuil") {
		t.Fatalf("got %+v", part)
	}
	if part := card("none"); strings.Contains(part.Detail, "rebuil") {
		t.Errorf("a sandbox of another mode is told to rebuild: %+v", part)
	}
}

// A sandbox stopped, restarted or rebuilt from the page is no longer the one its last check was of: the check is forgotten, so
// the card reads it afresh and the start-up checks it again, rather than going on saying "a prompt was answered".
func TestChangingTheSandboxFromThePageForgetsItsLastCheck(t *testing.T) {
	sbxtest.OnPath(t, "echo 'sbx said no' >&2\nexit 1\n")
	t.Cleanup(func() { trials.forget("box") })
	trials.record("box", signin.Trial{State: signin.TrialWorks})
	a := &companionAdmin{lay: layout.New(t.TempDir(), t.TempDir()), name: "box", target: t.TempDir()}
	a.do(context.Background(), companion.AdminAction{Kind: companion.AdminStop})
	if t2, ok := trials.of("box"); ok {
		t.Errorf("still remembers %+v", t2)
	}
}

// The host keeps a refusal met mid-turn as the sandbox's last check: refused, whatever the check before it found.
func TestARefusalMidTurnIsKeptAsTheLastCheck(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	trials.record("box", signin.Trial{State: signin.TrialWorks})
	signInTrialFor("box", "claude", t.TempDir(), profileChoice{}).Refused()
	if got, _ := trials.of("box"); got.State != signin.TrialRefused {
		t.Errorf("got %+v", got)
	}
}

// After a restart or rebuild for a sign-in, the page checks the agent: the start-up that follows doesn't check it too, once
// (review #185); the start after that does as usual.
func TestTheStartUpAfterARestartForASignInLeavesTheCheckToThePage(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	kept := profileChoice{lay: lay, profile: "p"}
	t.Cleanup(func() { trials.forget("box"); pageChecksAfterRestart.Store(false) })
	tried := 0
	try := func(context.Context) signin.Trial { tried++; return signin.Trial{State: signin.TrialRefused} }
	pageChecksAfterRestart.Store(true)
	trySignInAtStart("box", kept, try)
	if tried != 0 {
		t.Errorf("checked %d times right after a restart for a sign-in", tried)
	}
	trySignInAtStart("box", kept, try)
	if tried != 1 {
		t.Errorf("checked %d times at the start after: want once", tried)
	}
}

// A restart for a sign-in that fails leaves no start-up to skip: the next start checks as usual.
func TestARestartForASignInThatFailsLeavesTheNextStartToCheck(t *testing.T) {
	sbxtest.OnPath(t, "echo 'sbx said no' >&2\nexit 1\n")
	t.Cleanup(func() { pageChecksAfterRestart.Store(false) })
	a := &companionAdmin{lay: layout.New(t.TempDir(), t.TempDir()), name: "box", target: t.TempDir()}
	if a.do(context.Background(), companion.AdminAction{Kind: companion.AdminRestart, ForSignIn: true}) == nil {
		t.Fatal("the restart worked with sbx saying no")
	}
	if pageChecksAfterRestart.Load() {
		t.Error("a failed restart left the next start-up's check skipped")
	}
}

// The check is the light one (no tools, no MCP servers, no customisations, a one-line system prompt: about 600 tokens, where
// the agent's whole set-up is about 35,000; review #186), and the full one only where Claude Code doesn't know a flag the light
// one uses (an older one): what was run is said in the order it was.
func TestTheCheckIsTheLightOneFallingBackToTheFullOnOnAnOlderClaude(t *testing.T) {
	answer := func(onLine func([]byte)) { onLine([]byte(`{"type":"result","is_error":false,"result":"OK"}`)) }
	var ran []string
	run := func(older bool) func(ctx context.Context, script string, onLine func([]byte)) error {
		return func(ctx context.Context, script string, onLine func([]byte)) error {
			ran = append(ran, script)
			if older && strings.Contains(script, "--safe-mode") {
				return errors.New("exit status 1: error: unknown option '--safe-mode'")
			}
			answer(onLine)
			return nil
		}
	}
	if got := runTrial(context.Background(), lightThenFull(run(false))); got.State != signin.TrialWorks || len(ran) != 1 || ran[0] != trialPrompt {
		t.Fatalf("got %+v, ran %q: want the light check alone", got, ran)
	}
	for _, flag := range []string{"--tools ''", "--strict-mcp-config", "--safe-mode", "--system-prompt"} {
		if !strings.Contains(trialPrompt, flag) {
			t.Errorf("the light check lacks %s: %s", flag, trialPrompt)
		}
	}
	ran = nil
	if got := runTrial(context.Background(), lightThenFull(run(true))); got.State != signin.TrialWorks || len(ran) != 2 || ran[1] != trialPromptFull {
		t.Fatalf("got %+v, ran %q: want the light check, then the full one", got, ran)
	}
}

// Only a flag Claude Code doesn't know has the full check run: any other failure is the check's answer.
func TestACheckThatFailsOtherwiseIsNotRunAgain(t *testing.T) {
	var ran int
	run := func(ctx context.Context, script string, onLine func([]byte)) error {
		ran++
		return errors.New("exit status 1: sbx exec failed")
	}
	runTrial(context.Background(), lightThenFull(run))
	if ran != 1 {
		t.Errorf("ran %d times", ran)
	}
}

// A check asked for while one runs (Check now beside the start-up's) joins it and is given its answer, rather than running a
// second at its cost in tokens (review #197).
func TestACheckAskedForWhileOneRunsJoinsIt(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	runs := 0
	var mu sync.Mutex
	run := func(ctx context.Context, onLine func([]byte)) error {
		mu.Lock()
		runs++
		mu.Unlock()
		started <- struct{}{}
		<-release
		onLine([]byte(`{"type":"result","subtype":"success","is_error":false}`))
		return nil
	}
	got := make(chan signin.Trial, 2)
	go func() { got <- tryWith(context.Background(), "box", run) }()
	<-started
	go func() { got <- tryWith(context.Background(), "box", run) }()
	waitFor(t, func() bool { return trialsJoining("box") == 1 })
	close(release)
	for i := 0; i < 2; i++ {
		if t2 := <-got; t2.State != signin.TrialWorks {
			t.Errorf("check %d: %+v", i, t2)
		}
	}
	if runs != 1 {
		t.Errorf("%d checks run for two asked at once", runs)
	}
}

// A turn that answers stands for a check that worked: a failed check (a blip at start-up) no longer leaves the card's Check
// failed and the Conversation tab's banner beside prompts that answer (review #207).
func TestAnAnsweredTurnClearsAFailedCheck(t *testing.T) {
	t.Cleanup(func() { trials.forget("box") })
	trials.record("box", signin.Trial{State: signin.TrialFailed, Detail: "couldn't verify your sign-in"})
	lay := layout.New(t.TempDir(), t.TempDir())
	signInTrialFor("box", "claude", t.TempDir(), profileChoice{lay: lay, profile: "p"}).Answered()
	if last, ok := trials.of("box"); !ok || last.State != signin.TrialWorks {
		t.Fatalf("last check %+v, %v", last, ok)
	}
	part := signin.WithTrial(signin.Part{State: signin.SignedIn}, mustLast(t, "box"))
	if part.State != signin.SignedIn {
		t.Errorf("the card reads %+v", part)
	}
}

func mustLast(t *testing.T, name string) signin.Trial {
	t.Helper()
	last, ok := trials.of(name)
	if !ok {
		t.Fatal("no last check")
	}
	return last
}
