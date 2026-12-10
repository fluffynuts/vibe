package companion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"vibe"
)

// Admin is what the page's Admin tab can do to the sandbox; nil means the
// page has no such tab. Everything it does, the CLI can too: the page only
// saves going to a terminal for it.
type Admin interface {
	// Status is the sandbox as the tab shows it. It may be slow (it asks
	// sbx, and a running sandbox for its memory and disk use).
	Status() AdminStatus
	// Upgrades says what newer releases of vibe and Docker SBX there are,
	// and the versions installed, checking afresh when fresh, and otherwise
	// saying what the last check found. It may be slow.
	Upgrades(fresh bool) UpgradeCheck
	// Do carries out an action, saying what it does as it goes through log.
	// ctx ending (the tab's Cancel, or 'vibe --cancel') ends it.
	Do(ctx context.Context, action AdminAction, log func(string)) error
}

// UpgradeCheck is what a check for upgrades found.
type UpgradeCheck struct {
	// Found are the newer releases there are, as lines to show.
	Found []string `json:"found"`
	// SbxUpgrade says one of Found is Docker SBX's, which --upgrade -f stops
	// every running sandbox for (this one too).
	SbxUpgrade bool `json:"sbxUpgrade"`
	// Sbx is the version of Docker SBX installed ("v0.54.0"), and
	// VibeInstalled that of the vibe installed: newer or older than the one
	// serving the page after an --upgrade or --downgrade, until it restarts.
	// Each is "" when it couldn't be told.
	Sbx           string `json:"sbx"`
	VibeInstalled string `json:"vibeInstalled"`
}

// What the tab can ask for.
const (
	AdminStart     = "start"     // start the sandbox, and attach the terminal again
	AdminStop      = "stop"      // stop it, keeping vibe and this page up
	AdminReInit    = "reinit"    // rebuild it from its profile, as vibe -r
	AdminReCompose = "recompose" // compose its profile afresh, then rebuild, as vibe -C
	AdminRestore   = "restore"   // put a backup of its profile back, then re-compose
	AdminMemories  = "memories"  // copy the agent's memories out now
	// AdminRestart stops the sandbox and starts it again: a sandbox keeps the credential it started with, so a sign-in that
	// changed sbx's is only used after one (see signInRestart).
	AdminRestart = "restart"
)

// adminKinds are the actions, and whether each takes the sandbox away from
// under the agent.
var adminKinds = map[string]bool{
	AdminStart: false, AdminStop: true, AdminReInit: true, AdminReCompose: true, AdminRestore: true, AdminMemories: false,
	AdminRestart: true,
}

// TakesTheSandboxAway says whether the Admin tab's action kind stops or removes the sandbox for a while (a stop, a restart, a
// rebuild): what the host does on its own (the page's wake) leaves it alone until the action ends.
func TakesTheSandboxAway(kind string) bool { return adminKinds[kind] }

// adminSlow is, for each action, many times how long it normally takes.
// Past it, the tab says the action may be stuck and what to check — and
// keeps waiting: stopping sbx half-way through a rebuild could leave a
// broken sandbox, worse than a slow one. A variable for tests.
var adminSlow = map[string]time.Duration{
	AdminStart: 3 * time.Minute, AdminStop: 3 * time.Minute, AdminMemories: 3 * time.Minute,
	AdminReInit: 15 * time.Minute, AdminReCompose: 15 * time.Minute, AdminRestore: 15 * time.Minute,
	AdminRestart: 6 * time.Minute,
}

// AdminAction is an action the tab asked for.
type AdminAction struct {
	Kind string `json:"kind"`
	// Features is what to compose the profile from, for AdminReCompose.
	Features []string `json:"features,omitempty"`
	// Backup is which backup to put back, for AdminRestore: an ID from
	// AdminStatus.Backups.
	Backup string `json:"backup,omitempty"`
	// ForSignIn says it is a restart or rebuild for a sign-in, after which the page checks the agent itself (see signInRestart).
	ForSignIn bool `json:"forSignIn,omitempty"`
	// Again says it is the page's Try again of a rebuild whose create failed, leaving no sandbox: the page offers only one, and
	// after it says how to look further, rather than loop on a create that fails the same way each time.
	Again bool `json:"again,omitempty"`
}

// AdminStatus is the sandbox as the Admin tab shows it.
type AdminStatus struct {
	Exists  bool `json:"exists"`
	Running bool `json:"running"`
	// Info is what vibe --info prints for it.
	Info    string `json:"info"`
	Profile string `json:"profile"`
	// Guided says the profile records the features it was composed from,
	// which is what re-composing needs.
	Guided   bool           `json:"guided"`
	Features []AdminFeature `json:"features"`
	Backups  []AdminBackup  `json:"backups"`
	GitToken AdminGitToken  `json:"gitToken"`
	// Commands are the CLI's ways to do what the tab does, by action
	// (and "upgrade").
	Commands map[string]string `json:"commands"`
	Error    string            `json:"error,omitempty"`
	// SbxUnknown says Error is sbx's: it didn't answer, so whether the sandbox is there isn't known (Exists is false for want of
	// an answer). Any other Error came before sbx was asked.
	SbxUnknown bool `json:"sbxUnknown,omitempty"`
}

// AdminFeature is a feature a profile can be composed from.
type AdminFeature struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	// On says the profile has it now.
	On bool `json:"on"`
}

// AdminBackup is a backup of the profile.
type AdminBackup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// AdminTokenSoon is another sandbox whose GitHub token has expired, or is about to.
type AdminTokenSoon struct {
	Name    string `json:"name"`
	Expiry  string `json:"expiry"`
	Expired bool   `json:"expired,omitempty"`
}

// AdminGitToken is what the tab shows of the sandbox's GitHub token. It is
// only ever shown: a token is given to vibe in the terminal, not here.
type AdminGitToken struct {
	// Others are the other sandboxes whose token has expired or is about to, from vibe's records: 'vibe --batch-git-token'
	// renews several at once.
	Others []AdminTokenSoon `json:"others,omitempty"`
	Has    bool             `json:"has"`
	// ReadOnly says the token can read the repository but not push.
	ReadOnly bool     `json:"readOnly,omitempty"`
	Source   string   `json:"source,omitempty"`
	Rules    []string `json:"rules,omitempty"`
	Expiry   string   `json:"expiry,omitempty"`
	Expired  bool     `json:"expired,omitempty"`
	Expiring bool     `json:"expiring,omitempty"`
	// NewTokenURL is GitHub's form for a new token, filled in as far as a
	// URL can; RenewURL the page of tokens to regenerate one on.
	NewTokenURL string `json:"newTokenUrl,omitempty"`
	RenewURL    string `json:"renewUrl,omitempty"`
	// TokenName is what the token is called on GitHub, Days how long the
	// form's token lasts, and Repo the repository to pick there ("" when
	// the folder's remote isn't on GitHub): what the steps the tab gives
	// name.
	TokenName string `json:"tokenName,omitempty"`
	// Permissions are those the form is filled with, as GitHub names them, for the user to check there.
	Permissions string `json:"permissions,omitempty"`
	Days        int    `json:"days,omitempty"`
	Repo        string `json:"repo,omitempty"`
	Command     string `json:"command"`
}

// maxJobLines bounds what an action's log keeps.
const maxJobLines = 500

// adminJob is the action running or last run, from the Admin tab or the
// Profiles tab: the page runs one at a time.
type adminJob struct {
	Kind string `json:"kind"`
	// words name it for people, as 'vibe --cancel' says what it ended.
	words   string
	Running bool     `json:"running"`
	Lines   []string `json:"lines"`
	Error   string   `json:"error,omitempty"`
	// Warning says the action has run far longer than it should.
	Warning string `json:"warning,omitempty"`
	// Cancelled says it was cancelled (the tab's Cancel, or --cancel).
	Cancelled bool `json:"cancelled,omitempty"`
	// Again is AdminAction.Again: the job is the page's Try again.
	Again   bool  `json:"again,omitempty"`
	Started int64 `json:"started"`
	Ended   int64 `json:"ended,omitempty"`
}

// admin is the server's side of the tab: the action in hand, and what the
// upgrade check last found.
type admin struct {
	mu       sync.Mutex
	job      *adminJob
	cancel   context.CancelFunc // ends job, while it runs
	upgrades UpgradeCheck
	checked  bool
	checking bool
}

// startUpgradeCheck checks for upgrades in the background, unless a check
// is under way.
func (s *Server) startUpgradeCheck(fresh bool) {
	s.admin.mu.Lock()
	if s.admin.checking {
		s.admin.mu.Unlock()
		return
	}
	s.admin.checking = true
	s.admin.mu.Unlock()
	go func() {
		found := s.cfg.Admin.Upgrades(fresh)
		s.admin.mu.Lock()
		s.admin.upgrades, s.admin.checked, s.admin.checking = found, true, false
		s.admin.mu.Unlock()
	}()
}

func (s *Server) adminState(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Admin == nil {
		writeError(w, http.StatusNotFound, "this page has no admin tab")
		return
	}
	// The status is asked for every few seconds, by every tab showing it;
	// it costs several sbx calls, so they share one.
	status := cached(s.cache, "admin-status", 3*time.Second, s.cfg.Admin.Status)
	s.admin.mu.Lock()
	var job *adminJob
	if s.admin.job != nil {
		copied := *s.admin.job
		copied.Lines = append([]string{}, s.admin.job.Lines...)
		job = &copied
	}
	// This vibe's version is known without asking anything: shown at once.
	upgrades := map[string]interface{}{
		"found": append([]string{}, s.admin.upgrades.Found...), "checked": s.admin.checked, "checking": s.admin.checking,
		"sbxUpgrade": s.admin.upgrades.SbxUpgrade, "sbx": s.admin.upgrades.Sbx, "vibeInstalled": s.admin.upgrades.VibeInstalled,
		"vibe": vibe.FullVersion(),
	}
	s.admin.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": status, "job": job, "upgrades": upgrades})
}

func (s *Server) adminCheckUpgrades(w http.ResponseWriter, r *http.Request) {
	s.startUpgradeCheck(true)
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) adminDo(w http.ResponseWriter, r *http.Request) {
	var action AdminAction
	if err := json.NewDecoder(r.Body).Decode(&action); err != nil {
		writeError(w, http.StatusBadRequest, "expected {\"kind\": ...}")
		return
	}
	destructive, known := adminKinds[action.Kind]
	if !known {
		writeError(w, http.StatusBadRequest, "there is no such action")
		return
	}
	if err := s.beginAdmin(action, destructive); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

// beginAdmin starts action in the background, unless another is running or
// the agent is answering: taking the sandbox from under it would lose what
// it was doing, so it has to be stopped first. What the agent left running
// after answering is ended, quietly, as the next prompt would.
func (s *Server) beginAdmin(action AdminAction, destructive bool) error {
	s.admin.mu.Lock()
	defer s.admin.mu.Unlock()
	if s.admin.job != nil && s.admin.job.Running {
		return errors.New("something is already being done: wait for it to finish")
	}
	if destructive && s.convo.answeringNow() {
		return errors.New("the agent is answering: stop it first")
	}
	if destructive {
		if _, ok := s.convo.supersede(); !ok {
			return errors.New("the agent is answering: stop it first")
		}
	}
	s.startJob(action.Kind, adminWords[action.Kind], adminSlow[action.Kind], func(ctx context.Context, log func(string)) error {
		return s.cfg.Admin.Do(ctx, action, log)
	})
	s.admin.job.Again = action.Again
	return nil
}

// startJob runs do in the background as the page's job, kind (words, for
// people), warning once it has run past slow. s.admin.mu is held.
func (s *Server) startJob(kind, words string, slow time.Duration, do func(ctx context.Context, log func(string)) error) {
	job := &adminJob{Kind: kind, words: words, Running: true, Lines: []string{}, Started: time.Now().UnixMilli()}
	ctx, cancel := context.WithCancel(context.Background())
	s.admin.job, s.admin.cancel = job, cancel
	go s.runJob(ctx, job, slow, do)
}

// cancelAdmin cancels the action under way, saying what it was, in words,
// and whether there was one.
func (s *Server) cancelAdmin() (string, bool) {
	s.admin.mu.Lock()
	defer s.admin.mu.Unlock()
	if s.admin.job == nil || !s.admin.job.Running || s.admin.cancel == nil {
		return "", false
	}
	s.admin.job.Cancelled = true
	s.admin.job.Lines = append(s.admin.job.Lines, "", "cancelling…")
	s.admin.cancel()
	return s.admin.job.words, true
}

func (s *Server) adminCancel(w http.ResponseWriter, r *http.Request) {
	words, ok := s.cancelAdmin()
	writeJSON(w, http.StatusOK, map[string]interface{}{"cancelled": ok, "kind": words})
}

// Cancel ends whatever the page has under way — the agent's turn, an Admin
// action — as its Stop and Cancel buttons do, and says what it ended (in
// words, for 'vibe --cancel' to print); none, when nothing was running.
func (s *Server) Cancel() []string {
	var ended []string
	if s.convo.stop() {
		ended = append(ended, "the agent's turn")
	}
	if words, ok := s.cancelAdmin(); ok {
		ended = append(ended, words)
	}
	return ended
}

// adminWords name the actions for people.
var adminWords = map[string]string{
	AdminStart: "the Admin tab's start", AdminStop: "the Admin tab's stop", AdminReInit: "the Admin tab's rebuild",
	AdminReCompose: "the Admin tab's re-compose", AdminRestore: "the Admin tab's restore", AdminMemories: "the Admin tab's memory save",
	AdminRestart: "the restart for a new sign-in",
}

func (s *Server) runJob(ctx context.Context, job *adminJob, slow time.Duration, do func(ctx context.Context, log func(string)) error) {
	log := func(line string) {
		line = strings.TrimRight(line, "\n")
		s.admin.mu.Lock()
		defer s.admin.mu.Unlock()
		job.Lines = append(job.Lines, line)
		if over := len(job.Lines) - maxJobLines; over > 0 {
			job.Lines = append([]string{}, job.Lines[over:]...)
		}
	}
	warning := time.AfterFunc(slow, func() {
		s.admin.mu.Lock()
		defer s.admin.mu.Unlock()
		if !job.Running {
			return
		}
		job.Warning = fmt.Sprintf("This has been running for %s, far longer than it should — sbx may be stuck. "+
			"vibe is still waiting for it; 'sbx ls' in a terminal shows the sandboxes' state.", slow)
		job.Lines = append(job.Lines, "", "⚠ "+job.Warning)
	})
	defer warning.Stop()
	err := do(ctx, log)
	s.admin.mu.Lock()
	job.Running = false
	job.Ended = time.Now().UnixMilli()
	if err != nil {
		job.Error = err.Error()
	}
	s.admin.mu.Unlock()
	// What the action changed shows at once, not when the cache runs out.
	s.cache.forget("admin-status")
	s.cache.forget("manage")
}
