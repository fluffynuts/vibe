package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vibe/internal/companion"
	"vibe/internal/layout"
	"vibe/internal/sbxrun"
	"vibe/internal/sbxtest"
	"vibe/internal/state"
)

// sandboxRecord saves a record of sandbox name on profile, with a folder
// that exists, and returns how the inventory would see it, in sbx.
func sandboxRecord(t *testing.T, lay layout.Layout, name, profile string, recs ...state.PublishRecord) inventorySandbox {
	t.Helper()
	inst := state.Instance{Name: name, Profile: profile, Target: t.TempDir(), Publish: recs}
	if err := state.Save(lay.Home, inst); err != nil {
		t.Fatal(err)
	}
	return inventorySandbox{inst: inst, inSbx: true}
}

// remover stands in for sbx rm, failing for the names in failing, and
// recording what it was asked to remove.
func remover(t *testing.T, removed *[]string, failing ...string) func(string, bool) error {
	return func(name string, force bool) error {
		if !force {
			t.Errorf("%s should be force-removed: it was picked knowing whether it was running", name)
		}
		*removed = append(*removed, name)
		if slices.Contains(failing, name) {
			return fmt.Errorf("container is wedged")
		}
		return nil
	}
}

func TestCleanupRowsTickTheLikelyTrash(t *testing.T) {
	gone := inventorySandbox{inst: state.Instance{Name: "old", Profile: "trash", Target: "/gone"}, folderGone: true, inSbx: true}
	live := inventorySandbox{inst: state.Instance{Name: "live", Profile: "keep", Target: "/live"}, inSbx: true}
	inv := inventory{
		profiles: []inventoryProfile{
			{name: "keep", exists: true, sandboxes: []inventorySandbox{live}},
			{name: "trash", exists: true, sandboxes: []inventorySandbox{gone}},
			{name: "unused", exists: true},
			{name: "golden", exists: true, bundled: true, sandboxes: []inventorySandbox{{inst: state.Instance{Name: "g", Profile: "golden"}, inSbx: false}}},
		},
		unknown: []sbxrun.Status{{Name: "handmade", Running: true}},
	}
	rows, kept := cleanupRows(inv)
	got := map[string]bool{}
	for _, r := range rows {
		got[r.id] = r.ticked
	}
	want := map[string]bool{
		"profile:keep": false, "sandbox:live": false,
		"profile:trash": true, "sandbox:old": false, // ticked through its profile
		"profile:unused":   true,
		"sandbox:g":        true, // the bundled profile isn't offered; its trash sandbox is
		"unknown:handmade": false,
	}
	for id, ticked := range want {
		if have, ok := got[id]; !ok || have != ticked {
			t.Errorf("row %s: offered %v, ticked %v; want offered, ticked %v", id, ok, have, ticked)
		}
	}
	if _, ok := got["profile:golden"]; ok || len(rows) != len(want) || len(kept) != 0 {
		t.Errorf("rows = %+v, kept = %v", rows, kept)
	}
}

func TestWhatCantBeDeletedIsntOfferedAndSaysWhy(t *testing.T) {
	attached := inventorySandbox{inst: state.Instance{Name: "busy", Profile: "p", Target: "/work/busy"}, inSbx: true, attached: true}
	inv := inventory{profiles: []inventoryProfile{{name: "p", exists: true, sandboxes: []inventorySandbox{attached}}}}
	rows, kept := cleanupRows(inv)
	if len(rows) != 0 {
		t.Errorf("rows = %+v, want nothing offered", rows)
	}
	joined := strings.Join(kept, "\n")
	for _, want := range []string{"profile 'p': its sandbox 'busy' can't be deleted", "sandbox 'busy': a vibe is attached to it", "vibe --stop /work/busy"} {
		if !strings.Contains(joined, want) {
			t.Errorf("kept doesn't say %q:\n%s", want, joined)
		}
	}
}

func TestPlanningARemovalRefusesWhatCantGo(t *testing.T) {
	own := inventorySandbox{inst: state.Instance{Name: "mine", Profile: "p"}, inSbx: true}
	other := inventorySandbox{inst: state.Instance{Name: "other", Profile: "p"}, inSbx: true}
	inv := inventory{profiles: []inventoryProfile{
		{name: "p", exists: true, sandboxes: []inventorySandbox{own, other}},
		{name: "golden", exists: true, bundled: true},
	}}
	for ids, want := range map[string]string{
		"profile:golden": "ships with vibe",
		"sandbox:mine":   "the sandbox this page is for",
		"profile:p":      "its sandbox 'mine' can't be deleted",
		"profile:nope":   "no profile 'nope'",
		"sandbox:nope":   "no record of a sandbox 'nope'",
		"unknown:nope":   "no unrecorded sandbox 'nope'",
		"other:x":        "isn't something that can be picked",
	} {
		if _, err := planRemoval(inv, []string{ids}, "mine"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("planRemoval(%s) = %v, want an error saying %q", ids, err, want)
		}
	}
	if d, err := planRemoval(inv, []string{"sandbox:other"}, "mine"); err != nil || len(d.sandboxes) != 1 {
		t.Errorf("planRemoval(sandbox:other) = %+v, %v", d, err)
	}
}

func TestASandboxPickedWithItsProfileGoesOnce(t *testing.T) {
	s := inventorySandbox{inst: state.Instance{Name: "a", Profile: "p"}, inSbx: true}
	inv := inventory{profiles: []inventoryProfile{{name: "p", exists: true, sandboxes: []inventorySandbox{s}}}}
	d, err := planRemoval(inv, []string{"sandbox:a", "profile:p", "profile:p"}, "")
	if err != nil || len(d.profiles) != 1 || len(d.sandboxes) != 0 {
		t.Errorf("planRemoval = %+v, %v; want the profile once, and the sandbox only through it", d, err)
	}
}

// Deleting a profile kills all of it: the profile, its sandboxes, and
// everything vibe keeps for them. Another profile is left alone.
func TestDeletingAProfileDeletesEverythingOfIt(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	writeFile(t, lay.HomePath("profiles", "keep", "config.yaml"), "name: keep\n")
	s := sandboxRecord(t, lay, "a", "p")
	keep := sandboxRecord(t, lay, "k", "keep")
	for _, name := range []string{"a", "k"} {
		writeFile(t, filepath.Join(lay.HomePath("memories"), name, "MEMORY.md"), "remember\n")
		writeFile(t, filepath.Join(state.ClipboardPath(lay.Home, name), "1.txt"), "pasted\n")
		writeFile(t, state.ConversationPath(lay.Home, name), "[]")
	}
	writeFile(t, lay.HomePath("backup", "a-2026-10-01_120000.zip"), "zip")
	writeFile(t, lay.HomePath("backup", "p-2026-10-02_120000.zip"), "zip")
	writeFile(t, lay.HomePath("backup", "k-2026-10-01_120000.zip"), "zip")

	p := inventoryProfile{name: "p", exists: true, sandboxes: []inventorySandbox{s}}
	d := removal{profiles: []inventoryProfile{p}}
	described := strings.Join(d.describe(lay), "\n")
	for _, want := range []string{"profile 'p'", "2 backup(s)", "sandbox 'a'", "agent memories", "clipboard history", "conversation"} {
		if !strings.Contains(described, want) {
			t.Errorf("the description doesn't mention %q:\n%s", want, described)
		}
	}

	var removed []string
	if err := d.run(lay, remover(t, &removed)); err != nil {
		t.Fatal(err)
	}
	if strings.Join(removed, ",") != "a" {
		t.Errorf("sbx was asked to remove %v, want [a]", removed)
	}
	for _, path := range []string{
		lay.HomePath("profiles", "p"), filepath.Join(lay.HomePath("memories"), "a"), state.ClipboardPath(lay.Home, "a"),
		state.ConversationPath(lay.Home, "a"), lay.HomePath("backup", "a-2026-10-01_120000.zip"), lay.HomePath("backup", "p-2026-10-02_120000.zip"),
	} {
		if fileExists(path) {
			t.Errorf("%s is still there", path)
		}
	}
	if _, found, _ := state.Load(lay.Home, "a"); found {
		t.Error("sandbox a's record is still there")
	}
	for _, path := range []string{
		lay.HomePath("profiles", "keep"), filepath.Join(lay.HomePath("memories"), "k"), state.ClipboardPath(lay.Home, "k"),
		lay.HomePath("backup", "k-2026-10-01_120000.zip"),
	} {
		if !fileExists(path) {
			t.Errorf("%s, of another profile, was deleted", path)
		}
	}
	if _, found, _ := state.Load(lay.Home, keep.inst.Name); !found {
		t.Error("another profile's sandbox record was deleted")
	}
}

// A record outliving its sandbox would hold the sandbox's published ports
// against every sandbox made after it.
func TestDeletingASandboxFreesItsPublishedPorts(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	base := freeBase(t, 4)
	s := sandboxRecord(t, lay, "old", "p", state.PublishRecord{Name: "dashboard", ContainerPort: base, HostPort: base})
	var removed []string
	if err := (removal{sandboxes: []inventorySandbox{s}}).run(lay, remover(t, &removed)); err != nil {
		t.Fatal(err)
	}
	mappings, err := allocatePublishFor(t, lay.Home, "new", publishOne(base))
	if err != nil {
		t.Fatal(err)
	}
	if got := hostPorts(mappings); len(got) != 1 || got[0] != base {
		t.Errorf("host ports = %v, want [%d] — the deleted sandbox is still holding its port", got, base)
	}
}

// One wedged sandbox doesn't strand the rest of what was confirmed, and
// what couldn't go is named. Its profile stays, so deleting can be tried
// again; so does its record, as the sandbox is still there.
func TestARemovalCarriesOnPastAFailure(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	stuck := sandboxRecord(t, lay, "stuck", "p")
	first := sandboxRecord(t, lay, "first", "q")
	last := sandboxRecord(t, lay, "last", "q")
	d := removal{
		profiles:  []inventoryProfile{{name: "p", exists: true, sandboxes: []inventorySandbox{stuck}}},
		sandboxes: []inventorySandbox{first, last},
		unknown:   []string{"orphan"},
	}
	var removed []string
	err := d.run(lay, remover(t, &removed, "stuck"))
	if err == nil || !strings.Contains(err.Error(), "sandbox 'stuck'") || !strings.Contains(err.Error(), "profile 'p'") {
		t.Errorf("error = %v, want it to name the sandbox and profile left over", err)
	}
	if strings.Join(removed, ",") != "stuck,first,last,orphan" {
		t.Errorf("removed = %v, want every one tried", removed)
	}
	if !fileExists(lay.HomePath("profiles", "p")) {
		t.Error("profile p was deleted, though its sandbox couldn't be")
	}
	if _, found, _ := state.Load(lay.Home, "stuck"); !found {
		t.Error("'stuck' wasn't removed, so its record should remain")
	}
	for _, name := range []string{"first", "last"} {
		if _, found, _ := state.Load(lay.Home, name); found {
			t.Errorf("'%s' was removed but kept its record", name)
		}
	}
}

// A sandbox sbx no longer has is only a record: sbx isn't asked to remove
// it.
func TestARecordWhoseSandboxIsGoneIsJustForgotten(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	s := sandboxRecord(t, lay, "ghost", "p")
	s.inSbx = false
	var removed []string
	if err := (removal{sandboxes: []inventorySandbox{s}}).run(lay, remover(t, &removed)); err != nil || len(removed) != 0 {
		t.Errorf("run = %v, removed %v; want the record forgotten, sbx not asked", err, removed)
	}
	if _, found, _ := state.Load(lay.Home, "ghost"); found {
		t.Error("the record is still there")
	}
}

// A memory store that isn't a folder of the sandbox's own is never deleted.
func TestAMemoryStoreSharedWithOthersIsntDeleted(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	shared := filepath.Join(t.TempDir(), "everything")
	writeFile(t, filepath.Join(shared, "precious"), "x")
	s := sandboxRecord(t, lay, "a", "p")
	s.inst.MemoryStore = shared
	var removed []string
	if err := (removal{sandboxes: []inventorySandbox{s}}).run(lay, remover(t, &removed)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shared, "precious")); err != nil {
		t.Error("a memory store that isn't the sandbox's own was deleted")
	}
}

func TestTheProfilesPageKeepsClearOfEverySandboxsPorts(t *testing.T) {
	instances := []state.Instance{
		{Name: "a", CompanionPort: companionBasePort},
		{Name: "b", Publish: []state.PublishRecord{{HostPort: companionBasePort + 1}}},
	}
	if port, _, err := chooseManagePort(instances, 0, never, never); err != nil || port != companionBasePort+2 {
		t.Errorf("chooseManagePort = %d, %v; want the first port no sandbox has", port, err)
	}
	if port, _, _ := chooseManagePort(instances, companionBasePort+9, never, never); port != companionBasePort+9 {
		t.Errorf("chooseManagePort = %d; want the port it had last time", port)
	}
	if _, served, _ := chooseManagePort(nil, companionBasePort+9, always, always); !served {
		t.Error("the page served by another vibe wasn't recognised")
	}
}

func TestTheProfilesTabShowsEverythingAndRefusesItsOwnSandbox(t *testing.T) {
	lay := updateLayout(t)
	record(t, lay, "box", "p", t.TempDir())
	record(t, lay, "other", "p", filepath.Join(t.TempDir(), "gone"))
	sbxListing(t, "box running\\nother stopped\\nhandmade running\\n")
	m := &companionManager{lay: lay, own: "box"}

	inv := m.Inventory()
	if inv.Error != "" {
		t.Fatal(inv.Error)
	}
	found := false
	for _, mp := range inv.Profiles {
		if mp.Name != "p" {
			continue
		}
		found = true
		if !strings.Contains(mp.Kept, "this page is for") {
			t.Errorf("profile p kept: %q, want it kept, as it holds this page's sandbox", mp.Kept)
		}
		if len(mp.Sandboxes) != 2 || !mp.Sandboxes[0].Own || mp.Sandboxes[0].Kept == "" || !mp.Sandboxes[1].Trash {
			t.Errorf("profile p's sandboxes = %+v", mp.Sandboxes)
		}
	}
	if !found {
		t.Error("profile p isn't listed")
	}
	if len(inv.Unknown) != 1 || inv.Unknown[0].ID != "unknown:handmade" {
		t.Errorf("unknown = %+v", inv.Unknown)
	}
	if _, err := m.Plan([]string{"sandbox:box"}); err == nil {
		t.Error("the page's own sandbox could be planned for deletion")
	}
	lines, err := m.Plan([]string{"sandbox:other"})
	if err != nil || !strings.Contains(strings.Join(lines, "\n"), "sandbox 'other'") {
		t.Errorf("Plan = %v, %v", lines, err)
	}
}

func TestWhatEachSandboxOffersToDo(t *testing.T) {
	base := state.Instance{Name: "a", Profile: "p"}
	for _, tc := range []struct {
		name string
		s    inventorySandbox
		want string
	}{
		{"gone from sbx", inventorySandbox{inst: base}, ""},
		{"this page's", inventorySandbox{inst: state.Instance{Name: "mine"}, inSbx: true, running: true}, ""},
		{"attached", inventorySandbox{inst: base, inSbx: true, running: true, attached: true}, "stop restartvibe"},
		{"attached, though sbx says it's stopped", inventorySandbox{inst: base, inSbx: true, attached: true}, "stop restartvibe"},
		{"being rebuilt", inventorySandbox{inst: base, inSbx: true, running: true, attached: true, rebuilding: "rebuilding sandbox 'a'"}, ""},
		{"folder gone, stopped", inventorySandbox{inst: base, inSbx: true, folderGone: true}, ""},
		{"running", inventorySandbox{inst: base, inSbx: true, running: true}, "stop startvibe rebuild"},
		// Start is vibe's, which starts the sandbox too: a sandbox started alone has no page, and sbx stops it again about a
		// minute later with nothing attached, so it isn't offered.
		{"stopped, out of date", inventorySandbox{inst: base, inSbx: true, outOfDate: "changed"}, "startvibe rebuild update"},
	} {
		if got := strings.Join(sandboxActions(tc.s, "mine"), " "); got != tc.want {
			t.Errorf("%s: actions = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestWhatEachProfileOffersToDo(t *testing.T) {
	stale := inventorySandbox{inst: state.Instance{Name: "a"}, inSbx: true, outOfDate: "changed"}
	for _, tc := range []struct {
		name string
		p    inventoryProfile
		want string
	}{
		{"vibe's own", inventoryProfile{exists: true, bundled: true}, ""},
		{"hand-written", inventoryProfile{exists: true, standing: profileOutcome{state: profileNotComposed}}, ""},
		{"features gone", inventoryProfile{exists: true, standing: profileOutcome{state: profileMissingFeatures}}, ""},
		{"up to date", inventoryProfile{exists: true}, "recompose"},
		{"out of date", inventoryProfile{exists: true, standing: profileOutcome{state: profileOutOfDate}}, "recompose update"},
		{"a sandbox out of date", inventoryProfile{exists: true, sandboxes: []inventorySandbox{stale}}, "recompose update"},
	} {
		if got := strings.Join(profileActions(tc.p), " "); got != tc.want {
			t.Errorf("%s: actions = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTheProfilesTabRefusesWhatARowDoesntOffer(t *testing.T) {
	lay := updateLayout(t)
	record(t, lay, "box", "p", t.TempDir())
	record(t, lay, "other", "p", t.TempDir())
	sbxListing(t, "box running\\nother stopped\\n")
	m := &companionManager{lay: lay, own: "box"}
	for _, tc := range []struct{ kind, id, want string }{
		{"rebuild", "sandbox:box", "this page's sandbox"},
		{"stop", "sandbox:other", "can't be stopped now"},
		{"rebuild", "sandbox:nope", "there's no sandbox 'nope' any more"},
	} {
		if err := m.CanDo(companion.ManageAction{Kind: tc.kind, ID: tc.id}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("CanDo(%s %s) = %v, want it to say %q", tc.kind, tc.id, err, tc.want)
		}
	}
	if err := m.CanDo(companion.ManageAction{Kind: "rebuild", ID: "sandbox:other"}); err != nil {
		t.Errorf("CanDo(rebuild other) = %v", err)
	}
}

// Re-composing a profile rebuilds its sandboxes that can be, leaving the
// rest as they are and saying why.
func TestReComposingAProfileFromThePageRebuildsItsSandboxes(t *testing.T) {
	lay := updateLayout(t)
	record(t, lay, "box", "p", t.TempDir())
	record(t, lay, "idle", "p", t.TempDir())
	record(t, lay, "lost", "p", filepath.Join(t.TempDir(), "gone"))
	sbxListing(t, "box running\\nidle stopped\\nlost stopped\\n")
	did := batchStandIns(t)
	changeLibrary(t, lay)
	m := &companionManager{lay: lay, own: "box"}

	var lines []string
	err := m.Do(context.Background(), companion.ManageAction{Kind: "recompose", ID: "profile:p"}, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mineScript(t, lay), "v2") {
		t.Error("the profile wasn't re-composed")
	}
	if strings.Join(*did, ",") != "rebuild idle,stop idle" {
		t.Errorf("did %v, want just idle rebuilt, and stopped again", *did)
	}
	log := strings.Join(lines, "\n")
	for _, want := range []string{"sandbox 'box' left as it is: it's this page's sandbox", "sandbox 'lost' left as it is: its folder"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log doesn't say %q:\n%s", want, log)
		}
	}
}

// Stopping a sandbox a vibe is working in ends that vibe first (saving its
// agent's memories), then stops the sandbox.
func TestStoppingASandboxFromThePageEndsTheVibeAttachedToIt(t *testing.T) {
	lay := updateLayout(t)
	inst := sandboxRecord(t, lay, "busy", "p").inst
	calls := loggingSbx(t, "busy running\\n")
	var ended []int
	old := stopVibe
	t.Cleanup(func() { stopVibe = old })
	stopVibe = func(_ string, pid int) (bool, error) {
		if data, _ := os.ReadFile(calls); strings.Contains(string(data), "stop busy") {
			t.Error("the sandbox was stopped before the vibe attached to it ended")
		}
		ended = append(ended, pid)
		return false, nil
	}
	m := &companionManager{lay: lay}
	s := &inventorySandbox{inst: inst, inSbx: true, attached: true, vibes: []int{4242}}
	if err := m.do(context.Background(), "stop", &inventoryProfile{name: "p"}, s); err != nil {
		t.Fatal(err)
	}
	if len(ended) != 1 || ended[0] != 4242 {
		t.Errorf("ended vibes %v, want [4242]", ended)
	}
	if data, _ := os.ReadFile(calls); !strings.Contains(string(data), "stop busy") {
		t.Errorf("the sandbox wasn't stopped; sbx was asked:\n%s", data)
	}
}

func TestAVibeThatWontEndLeavesThePagesSandboxRunningAndSaysSo(t *testing.T) {
	lay := updateLayout(t)
	inst := sandboxRecord(t, lay, "busy", "p").inst
	calls := loggingSbx(t, "busy running\\n")
	old := stopVibe
	t.Cleanup(func() { stopVibe = old })
	stopVibe = func(string, int) (bool, error) { return false, errors.New("no such process") }
	m := &companionManager{lay: lay}
	s := &inventorySandbox{inst: inst, inSbx: true, attached: true, vibes: []int{4242}}
	err := m.do(context.Background(), "stop", &inventoryProfile{name: "p"}, s)
	if err == nil || !strings.Contains(err.Error(), "PID 4242") || !strings.Contains(err.Error(), "sandbox 'busy' was left running") {
		t.Errorf("err = %v, want which vibe, and that the sandbox was left running", err)
	}
	if data, _ := os.ReadFile(calls); strings.Contains(string(data), "stop busy") {
		t.Error("the sandbox was stopped though its vibe didn't end")
	}
}

// The branches on the Profiles tab's rows come from vibe's records and the folders alone: sbx (stood in for by one that leaves a
// mark when run) is never asked, as it can be slow.
func TestTheProfilesTabsBranchesAskNoSbx(t *testing.T) {
	lay := updateLayout(t)
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "feat/x").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	record(t, lay, "box", "p", repo)
	record(t, lay, "other", "p", filepath.Join(t.TempDir(), "gone"))
	record(t, lay, "plain", "p", t.TempDir())
	asked := filepath.Join(t.TempDir(), "sbx-asked")
	sbxtest.OnPath(t, "touch '"+asked+"'\nexit 1\n")
	m := &companionManager{lay: lay, own: "box"}
	got, err := m.Branches()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("sbx was asked")
	}
	if got["sandbox:box"].Name != "feat/x" || !got["sandbox:other"].Gone || !got["sandbox:plain"].NotRepo || len(got) != 3 {
		t.Errorf("branches = %+v", got)
	}
}
