package companion

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"vibe/internal/folderbranch"
)

// Manager is what the Profiles tab works on: every profile and sandbox on
// the machine, not just this page's. Nil means the page has no such tab.
// Everything it does, 'vibe --cleanup' does too.
type Manager interface {
	// Inventory takes stock. It may be slow (it asks sbx), but should give
	// up within seconds, saying why in its Error.
	Inventory() ManageInventory
	// Branches is what each sandbox's folder has checked out, by the sandbox's ID: read from vibe's records and the folders,
	// without sbx, and apart from Inventory, which is polled.
	Branches() (map[string]folderbranch.Branch, error)
	// Plan says, line by line, everything deleting what ids pick would
	// delete, by name and path; or why it can't be deleted.
	Plan(ids []string) ([]string, error)
	// Delete deletes what ids pick, saying what it does through log. ctx
	// ending (Cancel, or 'vibe --cancel') ends it.
	Delete(ctx context.Context, ids []string, log func(string)) error
	// CanDo says why action can't be done now; nil when it can.
	CanDo(action ManageAction) error
	// Do carries out action, as Delete does.
	Do(ctx context.Context, action ManageAction, log func(string)) error
}

// What the Profiles tab can do to a row, besides deleting it. The row's
// Actions say which it offers.
const (
	ManageStop      = "stop"      // stop a sandbox, as 'vibe --stop' does
	ManageRebuild   = "rebuild"   // rebuild a sandbox from its profile, leaving it running or stopped as it was
	ManageUpdate    = "update"    // bring a sandbox, or a profile and its sandboxes, up to date
	ManageRecompose = "recompose" // compose a profile afresh, then rebuild its sandboxes
	// These two are the power menu's (see Power): the page does them with its
	// calls, and the row only says it can be offered them.
	ManageStartVibe   = "startvibe"   // start a headless vibe for a sandbox
	ManageRestartVibe = "restartvibe" // end the vibe of a sandbox and start a headless one
)

// manageWords name the actions for people, and manageSlowAfter is far
// longer than each should take.
var (
	manageWords = map[string]string{
		ManageStop: "stop", ManageRebuild: "rebuild", ManageUpdate: "update", ManageRecompose: "re-compose",
	}
	manageSlowAfter = map[string]time.Duration{
		ManageStop: 3 * time.Minute, ManageRebuild: 15 * time.Minute,
		// Updating or re-composing a profile rebuilds each of its sandboxes.
		ManageUpdate: 45 * time.Minute, ManageRecompose: 45 * time.Minute,
	}
)

// ManageAction is an action the Profiles tab asked for, on the row ID picks.
type ManageAction struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// ManageInventory is every profile, with its sandboxes, and the sandboxes
// vibe has no record of.
type ManageInventory struct {
	Profiles []ManageProfile `json:"profiles"`
	Unknown  []ManageUnknown `json:"unknown"`
	Error    string          `json:"error,omitempty"`
}

// ManageProfile is a profile, as the Profiles tab shows it.
type ManageProfile struct {
	// ID is what picks it for deleting.
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Features []string `json:"features"`
	// Flags are what's worth knowing at a glance when deciding whether
	// it's trash.
	Flags []string `json:"flags"`
	// Trash says it's likely trash: Select likely trash ticks it.
	Trash bool `json:"trash"`
	// Kept says why it can't be deleted; "" when it can.
	Kept string `json:"kept,omitempty"`
	// Actions are what can be done to it now, besides deleting it.
	Actions   []string        `json:"actions"`
	Sandboxes []ManageSandbox `json:"sandboxes"`
}

// ManageSandbox is a sandbox vibe has a record of.
type ManageSandbox struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Folder string   `json:"folder"`
	Flags  []string `json:"flags"`
	Trash  bool     `json:"trash"`
	Kept   string   `json:"kept,omitempty"`
	// Own is the sandbox this page is for.
	Own bool `json:"own,omitempty"`
	// Attached says a vibe is working in it, which stopping it ends too.
	Attached bool     `json:"attached,omitempty"`
	Actions  []string `json:"actions"`
}

// ManageUnknown is a sandbox sbx has that vibe has no record of.
type ManageUnknown struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Running bool   `json:"running"`
}

// manageSlow is far longer than deleting even many sandboxes should take.
const manageSlow = 10 * time.Minute

func (s *Server) manageState(w http.ResponseWriter, r *http.Request) {
	// Asked for every few seconds by each tab showing it, and it asks sbx:
	// they share one.
	inv := cached(s.cache, "manage", 3*time.Second, s.cfg.Manage.Inventory)
	writeJSON(w, http.StatusOK, map[string]interface{}{"inventory": inv, "job": s.jobSnapshot()})
}

// picked reads the IDs a call picks.
func picked(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "expected {\"ids\": [...]}, picking at least one")
		return nil, false
	}
	return body.IDs, true
}

func (s *Server) manageBranches(w http.ResponseWriter, r *http.Request) {
	branches, err := s.cfg.Manage.Branches()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"branches": branches})
}

func (s *Server) managePlan(w http.ResponseWriter, r *http.Request) {
	ids, ok := picked(w, r)
	if !ok {
		return
	}
	lines, err := s.cfg.Manage.Plan(ids)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"lines": lines})
}

func (s *Server) manageDelete(w http.ResponseWriter, r *http.Request) {
	ids, ok := picked(w, r)
	if !ok {
		return
	}
	// Refused before it starts, with why, rather than failing in the log.
	if _, err := s.cfg.Manage.Plan(ids); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.admin.mu.Lock()
	defer s.admin.mu.Unlock()
	if s.admin.job != nil && s.admin.job.Running {
		writeError(w, http.StatusConflict, "something is already being done: wait for it to finish")
		return
	}
	s.startJob("delete", "the Profiles tab's delete", manageSlow, func(ctx context.Context, log func(string)) error {
		return s.cfg.Manage.Delete(ctx, ids, log)
	})
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) manageDo(w http.ResponseWriter, r *http.Request) {
	var action ManageAction
	if err := json.NewDecoder(r.Body).Decode(&action); err != nil || action.ID == "" {
		writeError(w, http.StatusBadRequest, "expected {\"kind\": ..., \"id\": ...}")
		return
	}
	words, known := manageWords[action.Kind]
	if !known {
		writeError(w, http.StatusBadRequest, "there is no such action")
		return
	}
	if err := s.cfg.Manage.CanDo(action); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.admin.mu.Lock()
	defer s.admin.mu.Unlock()
	if s.admin.job != nil && s.admin.job.Running {
		writeError(w, http.StatusConflict, "something is already being done: wait for it to finish")
		return
	}
	s.startJob(action.Kind, "the Profiles tab's "+words, manageSlowAfter[action.Kind], func(ctx context.Context, log func(string)) error {
		return s.cfg.Manage.Do(ctx, action, log)
	})
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

// jobSnapshot is a copy of the page's job, safe to send.
func (s *Server) jobSnapshot() *adminJob {
	s.admin.mu.Lock()
	defer s.admin.mu.Unlock()
	if s.admin.job == nil {
		return nil
	}
	copied := *s.admin.job
	copied.Lines = append([]string{}, s.admin.job.Lines...)
	return &copied
}

// managed answers only on a page with a Profiles tab.
func (s *Server) managed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Manage == nil {
			writeError(w, http.StatusNotFound, "this page has no Profiles tab")
			return
		}
		next(w, r)
	}
}
