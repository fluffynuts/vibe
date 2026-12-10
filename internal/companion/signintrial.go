package companion

import (
	"context"
	"encoding/json"
	"net/http"

	"vibe/internal/signin"
)

// SignInTrial tries the agent's sign-in with a tiny prompt (see signin.Trial): `claude auth status` only says that a credential
// is set, a trial whether Anthropic takes it.
type SignInTrial struct {
	// Run tries it now (bounded by the host), keeping what it found for Last.
	Run func(ctx context.Context) signin.Trial
	// Last is what the last trial found, if there has been one.
	Last func() (signin.Trial, bool)
	// AtStart says whether one is made each time vibe starts the sandbox; SetAtStart keeps the choice.
	AtStart    func() (bool, error)
	SetAtStart func(on bool) error
	// Busy is what is running in the sandbox, besides what the agent left running, that a restart would stop (a terminal
	// session): said before one is made for a new sign-in.
	Busy func() []string
	// Refused keeps a refusal met mid-turn as the sandbox's last check: the newest word on its sign-in. Nil means it isn't kept.
	Refused func()
	// Answered keeps a turn that answered as the sandbox's last check, so a check that failed (a blip at start-up) no longer
	// stands beside prompts that answer (review #207). Called as the turn's result is taken in, under the conversation's lock:
	// it mustn't block, or call back into the page. Nil means it isn't kept.
	Answered func()
}

var signInTrialFeature = feature{func(s *Server) bool { return s.cfg.SignInTrial != nil },
	"this page can't try the agent's sign-in", 1 << 10}

// signInTrialRun tries the agent now, for Check now and after a key is stored: about 600 tokens, so only when asked.
func (s *Server) signInTrialRun(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfg.SignInTrial.Run(r.Context()))
}

func (s *Server) signInTrialState(w http.ResponseWriter, r *http.Request) {
	atStart, err := s.cfg.SignInTrial.AtStart()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"atStart": atStart, "last": s.lastTrial()})
}

func (s *Server) signInTrialAtStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.On == nil {
		writeError(w, http.StatusBadRequest, `expected {"on": true} or {"on": false}`)
		return
	}
	if err := s.cfg.SignInTrial.SetAtStart(*req.On); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"atStart": *req.On})
}

// lastTrial is what the last trial of the agent found, for the page's state; nil when there is none to say.
func (s *Server) lastTrial() *signin.Trial {
	if s.cfg.SignInTrial == nil {
		return nil
	}
	if t, ok := s.cfg.SignInTrial.Last(); ok {
		return &t
	}
	return nil
}

// signInRestart restarts the sandbox so that it uses a key stored since it started (a sandbox keeps the credential it started
// with), or rebuilds it: after a sign-in (signedIn), which only a rebuild brings to the agent, or when asked to (rebuild), once a
// restart didn't do. At once when nothing else is running in it, else saying what it would stop, and waiting to be told (anyway).
func (s *Server) signInRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Anyway   bool `json:"anyway"`
		SignedIn bool `json:"signedIn"`
		Rebuild  bool `json:"rebuild"`
		Again    bool `json:"again"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, `expected {} or {"anyway": true}, with "signedIn" or "rebuild"`)
		return
	}
	if s.cfg.Admin == nil {
		writeError(w, http.StatusNotFound, "this page can't restart the sandbox")
		return
	}
	// A sign-in reaches the agent only once the sandbox is rebuilt, whatever its mode: a restart after one never mended it (every
	// run on a Windows VM, 2026-12-09), a rebuild always did. A key stored on the card reaches the agent with a restart.
	rebuild := req.Rebuild || req.SignedIn
	if busy := s.runningBesidesTheAgent(); len(busy) > 0 && !req.Anyway {
		writeJSON(w, http.StatusConflict, map[string]interface{}{"error": "restarting the sandbox would stop what is running in it", "busy": busy, "rebuild": rebuild})
		return
	}
	kind := AdminRestart
	if rebuild {
		kind = AdminReInit
	}
	if err := s.beginAdmin(AdminAction{Kind: kind, ForSignIn: true, Again: req.Again && rebuild}, true); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"restarting": true, "rebuild": rebuild})
}

// runningBesidesTheAgent is what a restart would stop: the work the agent left running, and what the host says is running.
func (s *Server) runningBesidesTheAgent() []string {
	var busy []string
	for _, t := range s.convo.backgroundTasks() {
		name := t.Label
		if name == "" {
			name = t.Description
		}
		if name == "" {
			name = t.ID
		}
		busy = append(busy, "the agent's background task \""+name+"\"")
	}
	if s.cfg.SignInTrial.Busy != nil {
		busy = append(busy, s.cfg.SignInTrial.Busy()...)
	}
	return busy
}
