package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"vibe/internal/running"
	"vibe/internal/state"
)

// agentWork is what the agent of a vibe is doing that ending that vibe would cut off: a turn part-way through, and the
// tasks it has running in the background, which end with it.
type agentWork struct {
	Answering  bool
	Background int
}

// agentActivity asks the companion page of the vibe running sandbox name
// what its agent is doing. known is false when the page couldn't be asked
// (it isn't served, say). A variable for tests.
var agentActivity = func(vibeHome, name string) (work agentWork, known bool) {
	inst, found, err := state.Load(vibeHome, name)
	if err != nil || !found || inst.CompanionPort == 0 {
		return agentWork{}, false
	}
	token, err := state.CompanionToken(vibeHome, name)
	if err != nil {
		return agentWork{}, false
	}
	// Asking for what comes after the end asks only how things stand.
	req, err := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/api/conversation?after=%d", inst.CompanionPort, 1<<31-1), nil)
	if err != nil {
		return agentWork{}, false
	}
	req.Host = fmt.Sprintf("localhost:%d", inst.CompanionPort)
	req.Header.Set("X-Vibe-Token", token)
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	res, err := client.Do(req)
	if err != nil {
		return agentWork{}, false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return agentWork{}, false
	}
	work, err = agentWorkFrom(res.Body)
	return work, err == nil
}

// agentWorkFrom reads the page's conversation poll as the agent's work. Background work the poll names no task for is
// counted as one: there is something to lose.
func agentWorkFrom(body io.Reader) (agentWork, error) {
	var poll struct {
		Running    bool              `json:"running"`
		Background bool              `json:"background"`
		Tasks      []json.RawMessage `json:"tasks"`
	}
	if err := json.NewDecoder(body).Decode(&poll); err != nil {
		return agentWork{}, err
	}
	work := agentWork{Answering: poll.Running, Background: len(poll.Tasks)}
	if poll.Background && work.Background == 0 {
		work.Background = 1
	}
	return work, nil
}

// confirmEnding asks question (whether to restart or stop after all), for
// what it would interrupt. A variable so tests can stand in for the user.
var confirmEnding = func(question string) bool {
	return confirmDefault(false, false, question)
}

// restartFolder is --restart's first half: whatever vibe has target, in a
// terminal or headless, is ended (saving its agent's memories), leaving the
// sandbox, for this one to take over (a new build of vibe, say, or a
// terminal on a headless sandbox). Ending one is asked about first when it
// interrupts something — another terminal's session, or an agent part-way
// through a turn — unless force; with no terminal to ask on, it's refused,
// saying why. A folder held for a rebuild is refused.
func restartFolder(vibeHome, name, target string, force bool) (runMode, error) {
	return restart(vibeHome, name, target, running.Claims(vibeHome, target), force)
}

// canAsk says whether there's a terminal to ask on. A variable for tests.
var canAsk = interactive

// restart is restartFolder, for the claims other vibes have on target. It
// says which mode the vibe it ended was in, for the new one to start in too.
func restart(vibeHome, name, target string, claims []running.Claim, force bool) (runMode, error) {
	if len(claims) == 0 {
		note("no vibe was running for %s — starting one", target)
		return modeNone, nil
	}
	if err := askBeforeEnding(vibeHome, name, target, claims, force, "restart", "restarting", "restarted", "Restart anyway?"); err != nil {
		return modeNone, err
	}
	if err := endVibes(vibeHome, claims, "nothing was restarted"); err != nil {
		return modeNone, err
	}
	return modeOf(claims), nil
}

// askBeforeEnding is the question before ending the vibes among claims, to verb (restart, stop) target's sandbox name:
// what that would interrupt is asked about first unless force, and refused with no terminal to ask on. A folder held
// for a rebuild is refused even with force.
func askBeforeEnding(vibeHome, name, target string, claims []running.Claim, force bool, verb, verbing, done, question string) error {
	interrupts, busy := interruptionsOf(vibeHome, name, target, claims)
	if busy != nil {
		return fmt.Errorf("%w, then %s", busy, verb)
	}
	if len(interrupts) == 0 || force {
		return nil
	}
	if !canAsk() {
		return fmt.Errorf("not %s: %s — run it again with -f to %s anyway", verbing, strings.Join(interrupts, "; "), verb)
	}
	for _, line := range interrupts {
		note("%s", line)
	}
	if !confirmEnding(question) {
		return fmt.Errorf("aborted — nothing %s", done)
	}
	return nil
}

// interruptionsOf is what ending the vibes among claims, for target's sandbox
// name, would interrupt: another terminal's session, an agent part-way
// through a turn, or one that couldn't be asked. A folder held for a rebuild
// can't have its vibes ended: that is busy, saying what to do (not what to do
// after, which is for what asked: a restart, or a stop).
func interruptionsOf(vibeHome, name, target string, claims []running.Claim) (interrupts []string, busy error) {
	for _, c := range claims {
		switch {
		case c.Work != "":
			return nil, fmt.Errorf("vibe (PID %d) is %s for %s — wait for that, or cancel it where it was started", c.PID, c.Work, target)
		case !c.Headless:
			interrupts = append(interrupts, fmt.Sprintf("vibe (PID %d) has a terminal session in %s: ending it ends that session, and whatever its agent is doing", c.PID, target))
		default:
			work, known := agentActivity(vibeHome, name)
			if !known {
				interrupts = append(interrupts, fmt.Sprintf("the headless vibe (PID %d) couldn't be asked whether its agent is part-way through a turn or has work running in the background", c.PID))
			}
			if work.Answering {
				interrupts = append(interrupts, fmt.Sprintf("the agent of the headless vibe (PID %d) is part-way through a turn: ending it cuts the turn off", c.PID))
			}
			switch {
			case work.Background == 1:
				interrupts = append(interrupts, fmt.Sprintf("the agent of the headless vibe (PID %d) has 1 task running in the background: ending the vibe ends it", c.PID))
			case work.Background > 1:
				interrupts = append(interrupts, fmt.Sprintf("the agent of the headless vibe (PID %d) has %d tasks running in the background: ending the vibe ends them", c.PID, work.Background))
			}
		}
	}
	return interrupts, nil
}
