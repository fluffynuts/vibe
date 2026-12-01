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
