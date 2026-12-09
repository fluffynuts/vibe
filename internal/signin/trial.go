package signin

import (
	"encoding/json"
	"strings"
)

// TrialState is what a trial of the agent's sign-in came to: a tiny prompt, run as the agent would run a turn, through sbx,
// with whichever kind of sign-in the sandbox uses. `claude auth status` only says a credential is set; a trial says whether
// Anthropic takes it.
type TrialState string

const (
	TrialWorks     TrialState = "works"
	TrialRefused   TrialState = "refused"
	TrialSignedOut TrialState = "signed-out"
	TrialFailed    TrialState = "failed"
	TrialUnknown   TrialState = "unknown"
	// TrialChecking is a trial under way: no answer yet.
	TrialChecking TrialState = "checking"
)

// Trial is a trial's outcome, and in Detail what was said of it.
type Trial struct {
	State  TrialState `json:"state"`
	Detail string     `json:"detail,omitempty"`
}

// TrialLine reads one line of a trial's output (the agent's stream-json), and says the outcome as soon as a line tells it (done),
// so the trial can be ended there: Claude retries a refused key for minutes.
func TrialLine(line []byte) (Trial, bool) {
	var l struct {
		Type        string   `json:"type"`
		Subtype     string   `json:"subtype"`
		Error       string   `json:"error"`
		ErrorStatus int      `json:"error_status"`
		IsError     bool     `json:"is_error"`
		Errors      []string `json:"errors"`
		Result      string   `json:"result"`
	}
	if json.Unmarshal(line, &l) != nil {
		return Trial{}, false
	}
	switch {
	case l.Type == "system" && l.Subtype == "api_retry" && (l.ErrorStatus == 401 || l.Error == "authentication_failed"):
		return Trial{State: TrialRefused, Detail: "Anthropic refused the agent's credentials (401)"}, true
	case l.Type == "assistant" && l.Error == "authentication_failed":
		return Trial{State: TrialSignedOut, Detail: "the agent isn't signed in"}, true
	case l.Type == "result" && !l.IsError:
		return Trial{State: TrialWorks}, true
	case l.Type == "result":
		why := l.Result
		if len(l.Errors) > 0 {
			why = l.Errors[0]
		}
		if line, _, _ := strings.Cut(strings.TrimSpace(why), "\n"); line != "" {
			why = line
		} else {
			why = "the agent reported an error"
		}
		return Trial{State: TrialFailed, Detail: why}, true
	}
	return Trial{}, false
}

// TrialUnanswered is the outcome of a trial whose output ended without telling: it couldn't be told.
var TrialUnanswered = Trial{State: TrialUnknown, Detail: "the agent ended without answering"}

// WithTrial is part, the agent's sign-in as `claude auth status` says it, with what a trial of it found: a refusal, a missing
// sign-in or a failure overrules it (a failure not over a sign-in claude says is gone, which is what to put right), an answer
// confirms it (but never a sign-in claude says is gone), and a trial that couldn't tell is said beside it, changing nothing.
func WithTrial(part Part, t Trial) Part {
	switch t.State {
	case TrialChecking:
		part.State, part.Detail = Checking, "trying the agent with a tiny prompt…"
	case TrialRefused:
		part.State, part.Detail = Refused, t.Detail
	case TrialSignedOut:
		part.State, part.Detail = SignedOut, t.Detail
	case TrialWorks:
		// What claude says now of a sign-in that is gone (a sign-out, a rebuild since) is newer than an answer before it.
		if part.State == SignedOut {
			break
		}
		if part.State != SignedIn {
			part.State, part.Detail = SignedIn, ""
		}
		part.Detail = joinDetail(part.Detail, "a prompt was answered")
	case TrialFailed:
		if part.State != SignedOut {
			part.State = CheckFailed
		}
		part.Detail = joinDetail(part.Detail, "the last check failed: "+t.Detail)
	default:
		part.Detail = joinDetail(part.Detail, "the last check couldn't tell: "+t.Detail)
	}
	return part
}

func joinDetail(a, b string) string {
	if a == "" {
		return b
	}
	return a + " · " + b
}
