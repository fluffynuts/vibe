package companion

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// fakeQuiet stands in for the list in vibe's home.
type fakeQuiet struct {
	hosts   []string
	loadErr error
	changed [][2][]string
}

func (f *fakeQuiet) Load() ([]string, error) { return f.hosts, f.loadErr }
func (f *fakeQuiet) Change(add, remove []string) error {
	f.changed = append(f.changed, [2][]string{add, remove})
	f.hosts = append(f.hosts, add...)
	return nil
}

func quietServer(q *fakeQuiet) *Server {
	s := newServer(&fakeSbx{})
	s.cfg.QuietHosts = q
	return s
}

func quietState(t *testing.T, s *Server) map[string]interface{} {
	t.Helper()
	var st map[string]interface{}
	json.Unmarshal(do(t, s, req{path: "/api/state", headers: authed(nil)}).Body.Bytes(), &st)
	return st
}

func TestTheStateCarriesTheHostsNeverToldOf(t *testing.T) {
	st := quietState(t, quietServer(&fakeQuiet{hosts: []string{"a.example:443"}}))
	if got := st["quietHosts"]; !reflect.DeepEqual(got, []interface{}{"a.example:443"}) {
		t.Errorf("quietHosts = %v", got)
	}
	if _, has := quietState(t, newServer(&fakeSbx{}))["quietHosts"]; has {
		t.Error("a page with no list says it has one")
	}
}

func TestAListThatCantBeReadIsSaidInTheState(t *testing.T) {
	st := quietState(t, quietServer(&fakeQuiet{loadErr: errors.New("~/.vibe/quiet-hosts.yaml can't be read")}))
	if got, _ := st["quietHostsError"].(string); !strings.Contains(got, "quiet-hosts.yaml") {
		t.Errorf("quietHostsError = %q", got)
	}
}

func TestHostsAreAddedToAndTakenOffTheList(t *testing.T) {
	q := &fakeQuiet{}
	s := quietServer(q)
	rec := do(t, s, post("/api/quiet-hosts", `{"add":["a.example:443","b"]}`))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "a.example:443") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(t, s, post("/api/quiet-hosts", `{"remove":["b"]}`)); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := [][2][]string{{{"a.example:443", "b"}, nil}, {nil, {"b"}}}
	if !reflect.DeepEqual(q.changed, want) {
		t.Errorf("changes %q, want %q", q.changed, want)
	}
}

func TestOnlyHostsAreTakenForTheList(t *testing.T) {
	q := &fakeQuiet{}
	s := quietServer(q)
	for _, body := range []string{`{}`, `{"add":[""]}`, `{"add":["a\nb"]}`, `{"add":["` + strings.Repeat("a", 300) + `"]}`, `not json`} {
		if rec := do(t, s, post("/api/quiet-hosts", body)); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if len(q.changed) != 0 {
		t.Errorf("changed %q", q.changed)
	}
	if rec := do(t, newServer(&fakeSbx{}), post("/api/quiet-hosts", `{"add":["a"]}`)); rec.Code != http.StatusNotFound {
		t.Errorf("no list: %d", rec.Code)
	}
	if rec := do(t, s, req{method: "POST", path: "/api/quiet-hosts", body: `{"add":["a"]}`}); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", rec.Code)
	}
}
