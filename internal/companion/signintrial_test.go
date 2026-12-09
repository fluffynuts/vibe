package companion

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"vibe/internal/signin"
)

// trialServer is a page whose Sign-in card can try the agent: runs counts the trials asked for; atStart is the choice kept.
func trialServer(found signin.Trial) (s *Server, runs *int, atStart *bool) {
	s = newServer(&fakeSbx{})
	runs, atStart = new(int), new(bool)
	*atStart = true
	var last *signin.Trial
	s.cfg.SignInTrial = &SignInTrial{
		Run: func(context.Context) signin.Trial {
			*runs++
			last = &found
			return found
		},
		Last: func() (signin.Trial, bool) {
			if last == nil {
				return signin.Trial{}, false
			}
			return *last, true
		},
		AtStart:    func() (bool, error) { return *atStart, nil },
		SetAtStart: func(on bool) error { *atStart = on; return nil },
	}
	return s, runs, atStart
}

func TestCheckNowTriesTheAgentAndSaysWhatItFound(t *testing.T) {
	s, runs, _ := trialServer(signin.Trial{State: signin.TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"})
	code, body := send(t, s, "/api/signin/trial", `{}`)
	if code != http.StatusOK || body["state"] != "refused" || *runs != 1 {
		t.Fatalf("code %d, body %v, runs %d", code, body, *runs)
	}
}

// What the last trial found is in the page's state, which it polls: the Conversation tab can say so without asking sbx.
func TestThePagesStateCarriesTheLastTrial(t *testing.T) {
	s, _, _ := trialServer(signin.Trial{State: signin.TrialRefused, Detail: "refused"})
	if got := pageState(t, s)["agentTrial"]; got != nil {
		t.Fatalf("before any trial: %v", got)
	}
	send(t, s, "/api/signin/trial", `{}`)
	got, _ := pageState(t, s)["agentTrial"].(map[string]interface{})
	if got["state"] != "refused" {
		t.Fatalf("agentTrial = %v", pageState(t, s)["agentTrial"])
	}
}

func TestTheTrialAtStartCanBeTurnedOffAndOn(t *testing.T) {
	s, _, atStart := trialServer(signin.Trial{State: signin.TrialWorks})
	if _, body := get(t, s, "/api/signin/trial"); body["atStart"] != true {
		t.Fatalf("by default: %v", body)
	}
	if code, _ := send(t, s, "/api/signin/trial/at-start", `{"on":false}`); code != http.StatusOK || *atStart {
		t.Fatalf("code %d, at start %v", code, *atStart)
	}
	if _, body := get(t, s, "/api/signin/trial"); body["atStart"] != false {
		t.Fatalf("after turning it off: %v", body)
	}
	if code, _ := send(t, s, "/api/signin/trial/at-start", `{"on":"yes"}`); code != http.StatusBadRequest {
		t.Fatalf("a choice that isn't true or false: code %d", code)
	}
}

func TestAPageWithNoTrialSaysSo(t *testing.T) {
	s := newServer(&fakeSbx{})
	if code, _ := send(t, s, "/api/signin/trial", `{}`); code != http.StatusNotFound {
		t.Fatalf("code %d", code)
	}
	if pageState(t, s)["signinTrial"] != false {
		t.Fatal("want the page told it can't try the agent")
	}
}

func get(t *testing.T, s *Server, path string) (int, map[string]interface{}) {
	t.Helper()
	rec := do(t, s, req{path: path, headers: authed(nil)})
	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

// restartServer is a page with an Admin tab and a trial, whose host says busy is running in the sandbox besides the agent's work.
func restartServer(busy ...string) (*Server, *fakeAdmin) {
	f := &fakeAdmin{}
	s := adminServer(f, &fakeAgent{})
	s.cfg.SignInTrial = &SignInTrial{
		Run:        func(context.Context) signin.Trial { return signin.Trial{State: signin.TrialWorks} },
		Last:       func() (signin.Trial, bool) { return signin.Trial{}, false },
		AtStart:    func() (bool, error) { return true, nil },
		SetAtStart: func(bool) error { return nil },
		Busy:       func() []string { return busy },
	}
	return s, f
}

func restartsDone(t *testing.T, f *fakeAdmin) []string {
	t.Helper()
	var kinds []string
	waitFor(t, "the restart to be done", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		kinds = nil
		for _, a := range f.done {
			kinds = append(kinds, a.Kind)
		}
		return len(kinds) > 0
	})
	return kinds
}

// A sandbox keeps the credential it started with: a sign-in that changed sbx's (the user's subscription for a key) is only
// used once the sandbox restarts, which, with nothing else running, is done at once.
func TestARestartForANewSignInIsDoneWhenNothingIsRunning(t *testing.T) {
	s, f := restartServer()
	code, body := send(t, s, "/api/signin/restart", `{}`)
	if code != http.StatusAccepted {
		t.Fatalf("code %d, body %v", code, body)
	}
	if kinds := restartsDone(t, f); len(kinds) != 1 || kinds[0] != AdminRestart {
		t.Fatalf("done %v, want one restart", kinds)
	}
}

// What a restart would stop (a terminal session, work the agent left running) is said, and the restart waits to be told.
func TestARestartForANewSignInSaysWhatItWouldStopAndWaitsToBeTold(t *testing.T) {
	s, f := restartServer("a terminal session (vibe, PID 42)")
	code, body := send(t, s, "/api/signin/restart", `{}`)
	busy, _ := body["busy"].([]interface{})
	if code != http.StatusConflict || len(busy) != 1 || busy[0] != "a terminal session (vibe, PID 42)" {
		t.Fatalf("code %d, body %v", code, body)
	}
	f.mu.Lock()
	done := len(f.done)
	f.mu.Unlock()
	if done != 0 {
		t.Fatal("restarted without being told")
	}
	if code, body := send(t, s, "/api/signin/restart", `{"anyway":true}`); code != http.StatusAccepted {
		t.Fatalf("told to: code %d, body %v", code, body)
	}
	if kinds := restartsDone(t, f); len(kinds) != 1 || kinds[0] != AdminRestart {
		t.Fatalf("done %v", kinds)
	}
}

func TestARestartForANewSignInWaitsForWorkTheAgentLeftRunning(t *testing.T) {
	agent := &fakeAgent{linger: make(chan struct{})}
	defer close(agent.linger)
	f := &fakeAdmin{}
	s := adminServer(f, agent)
	s.cfg.SignInTrial = &SignInTrial{Run: func(context.Context) signin.Trial { return signin.Trial{} },
		Last: func() (signin.Trial, bool) { return signin.Trial{}, false }, AtStart: func() (bool, error) { return true, nil },
		SetAtStart: func(bool) error { return nil }}
	send(t, s, "/api/conversation/send", `{"prompt":"run the tests in the background"}`)
	waitFor(t, "the agent to leave work running", func() bool { return len(s.convo.backgroundTasks()) == 1 })
	code, body := send(t, s, "/api/signin/restart", `{}`)
	busy, _ := body["busy"].([]interface{})
	if code != http.StatusConflict || len(busy) != 1 || busy[0] != `the agent's background task "Run the tests"` {
		t.Fatalf("code %d, body %v", code, body)
	}
}

// A sandbox made while sbx held an API key keeps SBX_CRED_ANTHROPIC_MODE=apikey for good: sbx hands it that key whatever the
// agent signs in with, through restarts (seen on Windows, 2026-12-04: apikey after the card's sign-in, a restart, and a stop and
// start; none, and working, after a re-compose). A sign-in there rebuilds the sandbox instead.
func TestASignInOnASandboxMadeForAnAPIKeyRebuildsIt(t *testing.T) {
	s, f := restartServer()
	code, body := send(t, s, "/api/signin/restart", `{"signedIn":true}`)
	if code != http.StatusAccepted || body["rebuild"] != true {
		t.Fatalf("code %d, body %v", code, body)
	}
	if kinds := restartsDone(t, f); len(kinds) != 1 || kinds[0] != AdminReInit {
		t.Fatalf("done %v, want one rebuild", kinds)
	}
}

// A sign-in reaches the agent only once its sandbox is rebuilt, whatever the sandbox's mode: in every run on a Windows VM
// (2026-12-09, four with mode none, besides those with apikey) a restart after a sign-in never mended the agent, and a rebuild
// always did, so the restart is no longer tried first. A key stored on the card reaches the agent with a restart.
func TestASignInRebuildsTheSandboxWhateverItsModeAndAKeyRestartsIt(t *testing.T) {
	for _, c := range []struct {
		body    string
		rebuild bool
	}{{`{"signedIn":true}`, true}, {`{}`, false}} {
		s, f := restartServer()
		code, body := send(t, s, "/api/signin/restart", c.body)
		if code != http.StatusAccepted || body["rebuild"] != c.rebuild {
			t.Fatalf("%s: code %d, body %v", c.body, code, body)
		}
		want := AdminRestart
		if c.rebuild {
			want = AdminReInit
		}
		if kinds := restartsDone(t, f); len(kinds) != 1 || kinds[0] != want {
			t.Fatalf("%s: done %v, want one %s", c.body, kinds, want)
		}
	}
}

// Still refused after a restart, the page offers a rebuild, which is asked for outright; what it would stop is said first, as for
// a restart, and says it is a rebuild.
func TestARebuildCanBeAskedForAndWaitsForWhatIsRunning(t *testing.T) {
	s, f := restartServer("a terminal session (vibe, PID 42)")
	code, body := send(t, s, "/api/signin/restart", `{"rebuild":true}`)
	if code != http.StatusConflict || body["rebuild"] != true {
		t.Fatalf("code %d, body %v", code, body)
	}
	if code, _ := send(t, s, "/api/signin/restart", `{"rebuild":true,"anyway":true}`); code != http.StatusAccepted {
		t.Fatalf("told to: code %d", code)
	}
	if kinds := restartsDone(t, f); len(kinds) != 1 || kinds[0] != AdminReInit {
		t.Fatalf("done %v, want one rebuild", kinds)
	}
}

// The page checks the agent itself once a restart or rebuild for a sign-in is done: the job says it is for one, so the host's
// start-up doesn't check it as well (review #185: two checks at once, each costing tokens).
func TestARestartForASignInSaysItIsOne(t *testing.T) {
	s, f := restartServer()
	send(t, s, "/api/signin/restart", `{"signedIn":true}`)
	restartsDone(t, f)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.done) != 1 || !f.done[0].ForSignIn {
		t.Errorf("done %+v: want one action said to be for a sign-in", f.done)
	}
}

// The sign-in card's Try again, after its rebuild left no sandbox, is a rebuild said to be that try (see
// TestARebuildTriedAgainSaysSoAndAFirstOneDoesnt).
func TestASignInRebuildTriedAgainIsSaidToBe(t *testing.T) {
	s, f := restartServer()
	if code, body := send(t, s, "/api/signin/restart", `{"signedIn":true,"anyway":true,"again":true}`); code != http.StatusAccepted || body["rebuild"] != true {
		t.Fatalf("code %d, body %v", code, body)
	}
	restartsDone(t, f)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.done) != 1 || f.done[0].Kind != AdminReInit || !f.done[0].Again || !f.done[0].ForSignIn {
		t.Errorf("done %+v, want one rebuild for the sign-in, tried again", f.done)
	}
}
