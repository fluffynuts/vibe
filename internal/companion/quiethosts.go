package companion

import (
	"encoding/json"
	"net/http"
	"strings"
)

// QuietHosts is the hosts the user said never to be told are blocked, in any sandbox (see internal/quiethosts).
type QuietHosts interface {
	Load() ([]string, error)
	Change(add, remove []string) error
}

var quietFeature = feature{func(s *Server) bool { return s.cfg.QuietHosts != nil },
	"this page keeps no hosts never to tell of", 64 << 10}

// maxQuietChange bounds the hosts one change names: a notice names what's blocked, at most maxBlockedHosts.
const maxQuietChange = maxBlockedHosts

// aHost says whether h could be a host the network log names: a line of text, as long as a host and port can be.
func aHost(h string) bool {
	return h != "" && len(h) <= 260 && !strings.ContainsAny(h, "\r\n\x00")
}

// quietHostsChange adds the hosts asked to the list, or takes them off it, and answers with the list as it is then.
func (s *Server) quietHostsChange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Add)+len(body.Remove) == 0 || len(body.Add)+len(body.Remove) > maxQuietChange {
		writeError(w, http.StatusBadRequest, `expected {"add": [hosts]} or {"remove": [hosts]}`)
		return
	}
	for _, h := range append(append([]string{}, body.Add...), body.Remove...) {
		if !aHost(h) {
			writeError(w, http.StatusBadRequest, "that isn't a host the network log names")
			return
		}
	}
	if err := s.cfg.QuietHosts.Change(body.Add, body.Remove); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hosts, err := s.cfg.QuietHosts.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"quietHosts": hosts})
}
