package main

import (
	"errors"
	"strings"
	"testing"

	"vibe/internal/running"
)

// restartStandIns stands in for the other vibe's page, the user and ending
// vibes, recording which were ended and whether the user was asked.
func restartStandIns(t *testing.T, answering, known, terminal, yes bool) (ended *[]int, asked *bool) {
	t.Helper()
	ended, asked = new([]int), new(bool)
	oldActivity, oldConfirm, oldStop, oldAsk := agentActivity, confirmEnding, stopVibe, canAsk
	t.Cleanup(func() { agentActivity, confirmEnding, stopVibe, canAsk = oldActivity, oldConfirm, oldStop, oldAsk })
	agentActivity = func(string, string) (agentWork, bool) { return agentWork{Answering: answering}, known }
	confirmEnding = func(string) bool { *asked = true; return yes }
	stopVibe = func(_ string, pid int) (bool, error) { *ended = append(*ended, pid); return false, nil }
	canAsk = func() bool { return terminal }
	return ended, asked
}

func TestRestartingAnIdleHeadlessVibeDoesntAsk(t *testing.T) {
	ended, asked := restartStandIns(t, false, true, true, false)
	if _, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false); err != nil {
		t.Fatal(err)
	}
	if *asked || len(*ended) != 1 || (*ended)[0] != 7 {
		t.Errorf("asked %v, ended %v; want it ended unasked", *asked, *ended)
	}
}

// Cutting off an agent's turn, or another terminal's session, is asked
// about first; saying no ends nothing.
func TestRestartingAsksBeforeInterruptingAnything(t *testing.T) {
	for _, tc := range []struct {
		name   string
		claims []running.Claim
		busy   bool
	}{
		{"an agent part-way through a turn", []running.Claim{{PID: 7, Headless: true}}, true},
		{"a terminal session", []running.Claim{{PID: 8}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ended, asked := restartStandIns(t, tc.busy, true, true, false)
			_, err := restart(t.TempDir(), "box", "/work", tc.claims, false)
			if !*asked || len(*ended) != 0 || err == nil || !strings.Contains(err.Error(), "nothing restarted") {
				t.Errorf("asked %v, ended %v, err %v; want asked, and nothing ended on a no", *asked, *ended, err)
			}
			ended, _ = restartStandIns(t, tc.busy, true, true, true)
			if _, err := restart(t.TempDir(), "box", "/work", tc.claims, false); err != nil || len(*ended) != 1 {
				t.Errorf("on a yes: ended %v, err %v", *ended, err)
			}
		})
	}
}

// An agent that has answered but has work running in the background loses that work when its vibe ends: asked about
// first too, saying how much (a restart ended five tasks unasked).
func TestRestartingAsksBeforeEndingTheAgentsBackgroundWork(t *testing.T) {
	ended, asked := restartStandIns(t, false, true, true, false)
	agentActivity = func(string, string) (agentWork, bool) { return agentWork{Background: 5}, true }
	_, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false)
	if !*asked || len(*ended) != 0 || err == nil {
		t.Errorf("asked %v, ended %v, err %v; want asked, and nothing ended on a no", *asked, *ended, err)
	}
	restartStandIns(t, false, true, false, true)
	agentActivity = func(string, string) (agentWork, bool) { return agentWork{Background: 5}, true }
	_, err = restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false)
	if err == nil || !strings.Contains(err.Error(), "5 tasks running in the background") {
		t.Errorf("with nobody to ask: err %v, want it refused, saying what it would end", err)
	}
}

func TestForceRestartsWithoutAsking(t *testing.T) {
	ended, asked := restartStandIns(t, true, true, false, false)
	if _, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 8}, {PID: 9, Headless: true}}, true); err != nil {
		t.Fatal(err)
	}
	if *asked || len(*ended) != 2 {
		t.Errorf("asked %v, ended %v; want both ended unasked", *asked, *ended)
	}
}

// With nobody to ask, what would be interrupted is said, and nothing is.
func TestRestartingWithNoTerminalRefusesToInterrupt(t *testing.T) {
	ended, _ := restartStandIns(t, false, false, false, true)
	_, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false)
	if err == nil || !strings.Contains(err.Error(), "couldn't be asked") || !strings.Contains(err.Error(), "-f") || len(*ended) != 0 {
		t.Errorf("err %v, ended %v", err, *ended)
	}
}

func TestAFolderBeingRebuiltIsntRestarted(t *testing.T) {
	ended, _ := restartStandIns(t, false, true, true, true)
	_, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Work: "rebuilding sandbox 'box'"}}, true)
	if err == nil || !strings.Contains(err.Error(), "rebuilding sandbox 'box'") || len(*ended) != 0 {
		t.Errorf("err %v, ended %v", err, *ended)
	}
}

func TestAVibeThatWontEndRestartsNothingAndSaysSo(t *testing.T) {
	restartStandIns(t, false, true, true, true)
	stopVibe = func(string, int) (bool, error) { return false, errors.New("no such process") }
	_, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, true)
	if err == nil || !strings.Contains(err.Error(), "PID 7") || !strings.Contains(err.Error(), "nothing was restarted") {
		t.Errorf("err = %v, want which vibe, and that nothing was restarted", err)
	}
}

func TestARestartRefusedForARebuildSaysToRestartOnceItsDone(t *testing.T) {
	restartStandIns(t, false, true, true, true)
	_, err := restart(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Work: "rebuilding sandbox 'box'"}}, false)
	if err == nil || !strings.Contains(err.Error(), "rebuilding sandbox 'box'") || !strings.HasSuffix(err.Error(), ", then restart") {
		t.Errorf("err = %v", err)
	}
}

// What the page's poll says is read as the agent's work: a turn, and the tasks it names (or one, where it says there is
// background work but names none).
func TestAgentWorkIsReadFromThePagesPoll(t *testing.T) {
	for _, tc := range []struct {
		body string
		want agentWork
	}{
		{`{"running":false,"background":false,"tasks":[]}`, agentWork{}},
		{`{"running":true,"background":false}`, agentWork{Answering: true}},
		{`{"running":false,"background":true,"tasks":[{"task_id":"a"},{"task_id":"b"}]}`, agentWork{Background: 2}},
		{`{"running":false,"background":true}`, agentWork{Background: 1}},
	} {
		got, err := agentWorkFrom(strings.NewReader(tc.body))
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v; want %+v", tc.body, got, err, tc.want)
		}
	}
	if _, err := agentWorkFrom(strings.NewReader("not json")); err == nil {
		t.Error("a body that isn't the poll's read as idle")
	}
}

// --stop ends the vibes attached to the sandbox too, so it asks first as --restart does: it had no such question, and
// stopped an agent part-way through a turn, or with work in the background, unasked.
func TestStoppingAsksBeforeInterruptingAnything(t *testing.T) {
	for _, tc := range []struct {
		name   string
		claims []running.Claim
		work   agentWork
	}{
		{"an agent part-way through a turn", []running.Claim{{PID: 7, Headless: true}}, agentWork{Answering: true}},
		{"an agent with work in the background", []running.Claim{{PID: 7, Headless: true}}, agentWork{Background: 2}},
		{"a terminal session", []running.Claim{{PID: 8}}, agentWork{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ended, asked := restartStandIns(t, false, true, true, false)
			agentActivity = func(string, string) (agentWork, bool) { return tc.work, true }
			err := stopFolder(t.TempDir(), "box", "/work", tc.claims, false)
			if !*asked || len(*ended) != 0 || err == nil || !strings.Contains(err.Error(), "nothing stopped") {
				t.Errorf("asked %v, ended %v, err %v; want asked, and nothing ended on a no", *asked, *ended, err)
			}
			ended, _ = restartStandIns(t, false, true, true, true)
			agentActivity = func(string, string) (agentWork, bool) { return tc.work, true }
			if err := stopFolder(t.TempDir(), "box", "/work", tc.claims, false); err != nil || len(*ended) != 1 {
				t.Errorf("on a yes: ended %v, err %v", *ended, err)
			}
		})
	}
}

func TestStoppingAnIdleHeadlessVibeOrNoneDoesntAsk(t *testing.T) {
	ended, asked := restartStandIns(t, false, true, true, false)
	if err := stopFolder(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false); err != nil {
		t.Fatal(err)
	}
	if err := stopFolder(t.TempDir(), "box", "/work", nil, false); err != nil {
		t.Fatal(err)
	}
	if *asked || len(*ended) != 1 {
		t.Errorf("asked %v, ended %v; want the idle one ended unasked", *asked, *ended)
	}
}

func TestForceStopsWithoutAsking(t *testing.T) {
	ended, asked := restartStandIns(t, true, true, false, false)
	if err := stopFolder(t.TempDir(), "box", "/work", []running.Claim{{PID: 8}, {PID: 9, Headless: true}}, true); err != nil {
		t.Fatal(err)
	}
	if *asked || len(*ended) != 2 {
		t.Errorf("asked %v, ended %v; want both ended unasked", *asked, *ended)
	}
}

func TestStoppingWithNoTerminalRefusesToInterrupt(t *testing.T) {
	ended, _ := restartStandIns(t, true, true, false, true)
	err := stopFolder(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Headless: true}}, false)
	if err == nil || !strings.Contains(err.Error(), "not stopping") || !strings.Contains(err.Error(), "-f to stop anyway") || len(*ended) != 0 {
		t.Errorf("err %v, ended %v", err, *ended)
	}
}

// The page's Stop is refused while a rebuild holds the folder; so is the command's, even with -f.
func TestAFolderBeingRebuiltIsntStopped(t *testing.T) {
	ended, _ := restartStandIns(t, false, true, true, true)
	err := stopFolder(t.TempDir(), "box", "/work", []running.Claim{{PID: 7, Work: "rebuilding sandbox 'box'"}}, true)
	if err == nil || !strings.HasSuffix(err.Error(), ", then stop") || len(*ended) != 0 {
		t.Errorf("err %v, ended %v", err, *ended)
	}
}
