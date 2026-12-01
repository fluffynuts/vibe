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
}

var signInTrialFeature = feature{func(s *Server) bool { return s.cfg.SignInTrial != nil },
	"this page can't try the agent's sign-in", 1 << 10}

// signInTrialRun tries the agent now, for Check now and after a key is stored: a few tokens, so only when asked.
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
