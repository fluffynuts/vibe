package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"vibe/internal/companion"
	"vibe/internal/running"
	"vibe/internal/sbxrun"
	"vibe/internal/signin"
	"vibe/internal/userprefs"
)

// trialWithin bounds a trial of the agent's sign-in: one that hasn't answered by then is said not to have, never taken as
// working. A variable for tests.
var trialWithin = 90 * time.Second

// trialPrompt is the trial: the least a turn can be, on the cheapest model, kept out of the agent's sessions (and so out of the
// conversation and its history). stream-json is what says a refused key as it is retried; it needs --verbose with --print.
// It loads nothing of the agent's set-up (tools, MCP servers, instructions, plugins, Claude Code's own system prompt): about
// 600 tokens, where the whole set-up is about 35,000 (measured 2026-12-07, Claude Code 2.1.333). --bare would be lighter still,
// but never reads an OAuth sign-in, which is what is being tried.
const trialPrompt = "claude --print --no-session-persistence --model haiku --output-format stream-json --verbose " +
	`--tools '' --strict-mcp-config --mcp-config '{"mcpServers":{}}' --safe-mode --system-prompt 'Reply with OK.' 'Reply with OK'`

// trialPromptFull is the trial with the agent's whole set-up, for a Claude Code too old to know the light one's flags.
const trialPromptFull = "claude --print --no-session-persistence --model haiku --output-format stream-json --verbose 'Reply with OK'"

// trySignIn tries the sandbox's agent with a tiny prompt, run as the agent would run a turn, through sbx: what `claude auth
// status` can't say, whether Anthropic takes the credential. What it found is kept for the Sign-in card.
func trySignIn(ctx context.Context, name string) signin.Trial {
	return tryWith(ctx, name, lightThenFull(func(ctx context.Context, script string, onLine func([]byte)) error {
		return sbxrun.ExecStream(ctx, name, "", nil, onLine, asAgent(script)...)
	}))
}

// lightThenFull runs the light trial with run, and the full one where Claude Code didn't know a flag of the light one's.
func lightThenFull(run func(ctx context.Context, script string, onLine func([]byte)) error) func(ctx context.Context, onLine func([]byte)) error {
	return func(ctx context.Context, onLine func([]byte)) error {
		err := run(ctx, trialPrompt, onLine)
		if err != nil && strings.Contains(err.Error(), "unknown option") {
			return run(ctx, trialPromptFull, onLine)
		}
		return err
	}
}

// tryWith is trySignIn running the trial with run: recorded as checking while it runs (the card says so, rather than what
// claude auth status said), then as what it found.
// A check asked for while one runs for the same sandbox (Check now beside the start-up's) joins it and is given its answer,
// rather than running a second at its cost in tokens.
func tryWith(ctx context.Context, name string, run func(ctx context.Context, onLine func([]byte)) error) signin.Trial {
	checksUnderWay.mu.Lock()
	if under, ok := checksUnderWay.byName[name]; ok {
		under.joining++
		checksUnderWay.mu.Unlock()
		<-under.done
		checksUnderWay.mu.Lock()
		under.joining--
		checksUnderWay.mu.Unlock()
		return under.answer
	}
	under := &checkUnderWay{done: make(chan struct{})}
	if checksUnderWay.byName == nil {
		checksUnderWay.byName = map[string]*checkUnderWay{}
	}
	checksUnderWay.byName[name] = under
	checksUnderWay.mu.Unlock()
	trials.record(name, signin.Trial{State: signin.TrialChecking})
	under.answer = runTrial(ctx, run)
	trials.record(name, under.answer)
	checksUnderWay.mu.Lock()
	delete(checksUnderWay.byName, name)
	checksUnderWay.mu.Unlock()
	close(under.done)
	return under.answer
}

// checkUnderWay is a check of a sandbox's agent running: done is closed once answer is set; joining counts those waiting on it.
type checkUnderWay struct {
	done    chan struct{}
	answer  signin.Trial
	joining int
}

// checksUnderWay is the checks running, by sandbox.
var checksUnderWay struct {
	mu     sync.Mutex
	byName map[string]*checkUnderWay
}

// trialsJoining is how many wait on the check under way for sandbox name: for tests.
func trialsJoining(name string) int {
	checksUnderWay.mu.Lock()
	defer checksUnderWay.mu.Unlock()
	if under, ok := checksUnderWay.byName[name]; ok {
		return under.joining
	}
	return 0
}

// runTrial runs a trial with run, ending it as soon as its output tells the outcome (Claude retries a refused key for minutes),
// or at trialWithin.
func runTrial(ctx context.Context, run func(ctx context.Context, onLine func([]byte)) error) signin.Trial {
	ctx, cancel := context.WithTimeout(ctx, trialWithin)
	defer cancel()
	var mu sync.Mutex
	var told *signin.Trial
	err := run(ctx, func(line []byte) {
		mu.Lock()
		defer mu.Unlock()
		if told != nil {
			return
		}
		if t, done := signin.TrialLine(line); done {
			told = &t
			cancel()
		}
	})
	mu.Lock()
	defer mu.Unlock()
	switch {
	case told != nil:
		return *told
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return signin.Trial{State: signin.TrialUnknown, Detail: "the agent didn't answer within " + trialWithin.String()}
	case err != nil:
		why, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
		return signin.Trial{State: signin.TrialUnknown, Detail: "the check couldn't be run: " + why}
	}
	return signin.TrialUnanswered
}

// trialRecord is the last trial of each sandbox's agent this vibe made.
type trialRecord struct {
	mu   sync.Mutex
	last map[string]signin.Trial
}

var trials = &trialRecord{last: map[string]signin.Trial{}}

func (r *trialRecord) record(name string, t signin.Trial) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last[name] = t
}

func (r *trialRecord) of(name string) (signin.Trial, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.last[name]
	return t, ok
}

func (r *trialRecord) forget(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.last, name)
}

// signInTrialFor is the Sign-in card's trial of the sandbox's agent: only Claude's can be tried.
func signInTrialFor(name, agent, target string, kept profileChoice) *companion.SignInTrial {
	if agent != "claude" {
		return nil
	}
	return &companion.SignInTrial{
		Run:        func(ctx context.Context) signin.Trial { return trySignIn(ctx, name) },
		Last:       func() (signin.Trial, bool) { return trials.of(name) },
		AtStart:    kept.checkSignInAtStart,
		SetAtStart: kept.setCheckSignInAtStart,
		Busy: func() []string {
			return append(terminalSessions(running.AllClaims(kept.lay.Home, target), os.Getpid()), openShells(running.Shells(kept.lay.Home, target))...)
		},
		Refused: func() {
			trials.record(name, signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401) during a turn"})
		},
		Mode: func(ctx context.Context) (string, error) {
			// printenv fails for a variable that isn't set: that is a mode of none, not a failure to read it.
			mode, err := sbxrun.ExecStdout(ctx, name, "sh", "-c", "printenv SBX_CRED_ANTHROPIC_MODE || true")
			return strings.TrimSpace(mode), err
		},
	}
}

// terminalSessions are the vibes in the folder with a terminal on the sandbox, which a restart would stop under the user: not a
// headless one, nor one holding the folder for a piece of work. This vibe (self) is one of them when it is a terminal session
// (the page is then served from it), and is named so.
func terminalSessions(claims []running.Claim, self int) []string {
	var sessions []string
	for _, c := range claims {
		if c.Headless || c.Work != "" {
			continue
		}
		if c.PID == self {
			sessions = append(sessions, fmt.Sprintf("this terminal's session (vibe, PID %d)", c.PID))
			continue
		}
		sessions = append(sessions, fmt.Sprintf("a terminal session (vibe, PID %d)", c.PID))
	}
	return sessions
}

// checkSignInAtStart is whether the profile's sandboxes have their agent tried at each start: yes, unless it says not.
func (p profileChoice) checkSignInAtStart() (bool, error) {
	prefs, err := userprefs.Load(p.dir())
	if err != nil || prefs.CheckSignIn == nil {
		return true, err
	}
	return *prefs.CheckSignIn, nil
}

func (p profileChoice) setCheckSignInAtStart(on bool) error {
	if err := p.writable(); err != nil {
		return err
	}
	return userprefs.Update(p.dir(), func(u *userprefs.Prefs) { u.CheckSignIn = &on })
}

// trySignInAtStart tries the sandbox's agent with try, as a start does unless the profile says not, and says in vibe's log what
// is wrong: a refused credential or a missing sign-in fails every prompt from the page, which would otherwise only show its
// dots. One that works, or can't be told, says nothing here (the Sign-in card says it).
func trySignInAtStart(name string, kept profileChoice, try func(context.Context) signin.Trial) {
	t, tried := trySignInQuietlyAtStart(name, kept, try)
	if !tried {
		return
	}
	switch t.State {
	case signin.TrialRefused:
		noteWarning("WARNING: sandbox '%s''s agent can't answer: %s", name, t.Detail)
		note("  if sbx holds an API key for it, set a working one (the page's Admin tab, Sign-in), or remove it with 'sbx secret rm anthropic -f' and sign in")
	case signin.TrialSignedOut:
		noteWarning("WARNING: sandbox '%s''s agent isn't signed in, so prompts from the page will fail: sign in from the page's Admin tab", name)
	case signin.TrialFailed:
		noteWarning("WARNING: sandbox '%s''s agent failed its check, so prompts from the page may fail too: %s", name, t.Detail)
		note("  the page's Admin tab (Sign-in) can sign it in again, or check it again")
	}
}

// trySignInQuietlyAtStart is trySignInAtStart saying nothing, for a terminal session, whose terminal is the agent's own: the
// Sign-in card shows what it found, and the agent says it at the first prompt. tried is false when it wasn't tried.
//
// The start-up runs again each time the sandbox is found stopped and started (sbx stops an idle one, and the page wakes it):
// an agent whose last trial worked isn't tried again then, as a trial that answers costs tokens each time; one refused, or
// not tried by this vibe yet, is (a refusal costs none, and trying again is how a mended key is found). A credential that
// fails later is caught by the turn it fails (see the conversation's refused), and Check now tries it whenever asked.
func trySignInQuietlyAtStart(name string, kept profileChoice, try func(context.Context) signin.Trial) (t signin.Trial, tried bool) {
	if pageChecksAfterRestart.Swap(false) {
		return t, false
	}
	if on, err := kept.checkSignInAtStart(); err != nil || !on {
		return t, false
	}
	if last, ok := trials.of(name); ok && last.State == signin.TrialWorks {
		return t, false
	}
	return try(context.Background()), true
}

// pageChecksAfterRestart is set by a restart or rebuild for a sign-in (companion.AdminAction.ForSignIn): the page checks the
// agent once it is done, so the start-up it leads to doesn't check it as well. That start-up clears it, as does a job that fails.
var pageChecksAfterRestart atomic.Bool

// openShells names the shells open into the sandbox (vibe -c, by PID), which a restart would cut off.
func openShells(pids []int) []string {
	var shells []string
	for _, pid := range pids {
		shells = append(shells, fmt.Sprintf("a shell in the sandbox (vibe -c, PID %d)", pid))
	}
	return shells
}
