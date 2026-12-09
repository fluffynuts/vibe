package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"vibe/internal/cliargs"
	"vibe/internal/companion"
	"vibe/internal/layout"
	"vibe/internal/sbxrun"
	"vibe/internal/state"
)

func TestCompanionMode(t *testing.T) {
	cases := []struct {
		noCompanion bool
		setting     string
		want        string
		wantErr     bool
	}{
		{false, "", "open", false},
		{false, "open", "open", false},
		{false, "serve", "serve", false},
		{false, "off", "off", false},
		{false, " Serve ", "serve", false},
		{true, "", "off", false},
		{true, "open", "off", false},
		{true, "bogus", "off", false},
		{false, "bogus", "", true},
		{false, "true", "", true},
	}
	for _, c := range cases {
		got, err := companionMode(c.noCompanion, c.setting)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("companionMode(%v, %q) = %q, %v; want %q (error: %v)", c.noCompanion, c.setting, got, err, c.want, c.wantErr)
		}
	}
}

func never(int) bool  { return false }
func always(int) bool { return true }

func TestCompanionPortStartsAtTheBase(t *testing.T) {
	port, served, err := chooseCompanionPort(nil, "vibe", never, never)
	if err != nil || served || port != companionBasePort {
		t.Errorf("port = %d, served = %v, err = %v", port, served, err)
	}
}

func TestCompanionPortKeepsTheOneItHad(t *testing.T) {
	instances := []state.Instance{{Name: "vibe", CompanionPort: 10033}}
	port, served, err := chooseCompanionPort(instances, "vibe", never, never)
	if err != nil || served || port != 10033 {
		t.Errorf("port = %d, served = %v, err = %v", port, served, err)
	}
}

func TestCompanionPortHeldByItsOwnPageIsServed(t *testing.T) {
	instances := []state.Instance{{Name: "vibe", CompanionPort: 10033}}
	port, served, err := chooseCompanionPort(instances, "vibe",
		func(p int) bool { return p == 10033 },
		func(p int) bool { return p == 10033 })
	if err != nil || !served || port != 10033 {
		t.Errorf("port = %d, served = %v, err = %v", port, served, err)
	}
}

func TestCompanionPortHeldBySomethingElseMovesOn(t *testing.T) {
	instances := []state.Instance{{Name: "vibe", CompanionPort: 10033}}
	port, served, err := chooseCompanionPort(instances, "vibe",
		func(p int) bool { return p == 10033 }, never)
	if err != nil || served || port == 10033 || port != companionBasePort {
		t.Errorf("port = %d, served = %v, err = %v", port, served, err)
	}
}

func TestCompanionPortAvoidsEveryOtherSandboxs(t *testing.T) {
	instances := []state.Instance{
		{Name: "vibe"},
		{Name: "a", CompanionPort: companionBasePort},
		{Name: "b", CompanionPort: companionBasePort + 1},
		{Name: "c", Publish: []state.PublishRecord{{Name: "x", HostPort: companionBasePort + 2}}},
	}
	port, _, err := chooseCompanionPort(instances, "vibe", never, never)
	if err != nil || port != companionBasePort+3 {
		t.Errorf("port = %d, err = %v", port, err)
	}
}

func TestCompanionPortDoesNotTakeAnotherSandboxsEvenIfRemembered(t *testing.T) {
	instances := []state.Instance{
		{Name: "vibe", CompanionPort: 10001},
		{Name: "other", CompanionPort: 10001},
	}
	port, _, err := chooseCompanionPort(instances, "vibe", never, never)
	if err != nil || port == 10001 {
		t.Errorf("port = %d, err = %v; took the one another sandbox has", port, err)
	}
}

func TestCompanionPortGivesUpWhenThereIsNoRoom(t *testing.T) {
	if _, _, err := chooseCompanionPort(nil, "vibe", always, never); err == nil {
		t.Error("expected an error")
	}
}

func companionFixture(t *testing.T, settingsYAML string) (layout.Layout, string) {
	t.Helper()
	home := t.TempDir()
	profileDir := filepath.Join(home, "profiles", "p")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "config.yaml"), []byte("name: p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if settingsYAML != "" {
		if err := os.WriteFile(filepath.Join(profileDir, "settings.yaml"), []byte(settingsYAML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name := "companion-test"
	if err := state.Save(home, state.Instance{Name: name, Profile: "p"}); err != nil {
		t.Fatal(err)
	}
	return layout.New(home, t.TempDir()), name
}

func TestStartCompanionServesAndRemembersItsPort(t *testing.T) {
	lay, name := companionFixture(t, "companion: serve\n")
	stop, _, _, _ := startCompanion(lay, cliargs.Args{}, name)

	inst, _, err := state.Load(lay.Home, name)
	if err != nil {
		t.Fatal(err)
	}
	if inst.CompanionPort == 0 {
		stop()
		t.Fatal("the port was not remembered")
	}
	if !companion.Running(inst.CompanionPort, name) {
		stop()
		t.Fatalf("nothing serves the page on %d", inst.CompanionPort)
	}

	// A second vibe for the same sandbox finds the first one's page and
	// leaves it be.
	second, _, _, _ := startCompanion(lay, cliargs.Args{}, name)
	second()
	if !companion.Running(inst.CompanionPort, name) {
		t.Error("the second vibe took the first one's page down")
	}

	stop()
	if companion.Running(inst.CompanionPort, name) {
		t.Error("the page is still served after stopping")
	}

	// And the next start has the same port.
	again, _, _, _ := startCompanion(lay, cliargs.Args{}, name)
	defer again()
	inst2, _, _ := state.Load(lay.Home, name)
	if inst2.CompanionPort != inst.CompanionPort {
		t.Errorf("port changed from %d to %d between starts", inst.CompanionPort, inst2.CompanionPort)
	}
}

func TestStartCompanionDoesNothingWhenOff(t *testing.T) {
	for name, c := range map[string]struct {
		yaml string
		args cliargs.Args
	}{
		"setting": {"companion: off\n", cliargs.Args{}},
		"flag":    {"companion: serve\n", cliargs.Args{NoCompanion: true}},
		"typo":    {"companion: sometimes\n", cliargs.Args{}},
	} {
		lay, sandbox := companionFixture(t, c.yaml)
		stop, _, _, _ := startCompanion(lay, c.args, sandbox)
		stop()
		inst, _, _ := state.Load(lay.Home, sandbox)
		if inst.CompanionPort != 0 {
			t.Errorf("%s: a page was set up on %d", name, inst.CompanionPort)
		}
		if _, err := os.Stat(filepath.Join(lay.Home, "companion", sandbox+".token")); err == nil {
			t.Errorf("%s: a token was made for a page that isn't served", name)
		}
	}
}

// keepAwakeStandIns stands in for sbx's answer to whether the sandbox is
// running, and for starting it, recording the starts.
func keepAwakeStandIns(t *testing.T, running, startWorks bool) *int {
	t.Helper()
	starts := new(int)
	oldRunning, oldStart := runningNow, startSandboxForPage
	t.Cleanup(func() {
		runningNow, startSandboxForPage = oldRunning, oldStart
		stoppedOnPurpose.Store(false)
		sandboxBeingChanged.Store(false)
		sandboxGone.Store(false)
		setAttached(false)
	})
	runningNow = func(context.Context, string) bool { return running }
	startSandboxForPage = func(context.Context, string) error {
		*starts++
		if startWorks {
			return nil
		}
		return errors.New("sbx said no")
	}
	return starts
}

func TestKeepingAwakeStartsASandboxSbxStoppedWhileThePageWasAway(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	if said := keepAwakeFor("box")(); *starts != 1 || !strings.Contains(said, "started it again") {
		t.Errorf("starts %d, said %q", *starts, said)
	}
}

// A headless vibe holds for the sandbox to come back, and runs its start-up (the published URLs the status band reads,
// the agent's instructions, the timezone) when it is released. The page waking a sandbox sbx stopped for being idle is
// the sandbox coming back like any other: without it, the clipboard's address stays the one confirmed before the
// stop, which `clipboard-url --if-ready` takes for stale, and the band says "(starting)" until the next session.
func TestKeepingAwakeResumesAHeldSessionWhenItStartsTheSandboxAgain(t *testing.T) {
	keepAwakeStandIns(t, false, true)
	old := hold
	hold = &sessionHold{}
	t.Cleanup(func() { hold = old })
	hold.begin()
	resume := hold.waiting()
	keepAwakeFor("box")()
	select {
	case <-resume:
	default:
		t.Error("the held session wasn't released, so it won't run its start-up again")
	}
}

func TestKeepingAwakeLeavesASessionHeldWhenTheSandboxWontStart(t *testing.T) {
	keepAwakeStandIns(t, false, false)
	old := hold
	hold = &sessionHold{}
	t.Cleanup(func() { hold = old })
	hold.begin()
	resume := hold.waiting()
	keepAwakeFor("box")()
	select {
	case <-resume:
		t.Error("the session was released although the sandbox didn't start")
	default:
	}
}

func TestKeepingAwakeLeavesASandboxStoppedOnPurpose(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	stoppedOnPurpose.Store(true)
	if said := keepAwakeFor("box")(); *starts != 0 || said != "" {
		t.Errorf("starts %d, said %q; want it left stopped", *starts, said)
	}
}

// While the Admin tab rebuilds, re-composes, restores or restarts the sandbox, it is gone or stopped on purpose for a while:
// the page waking it then tried to start one sbx had removed, and said "couldn't be started again for the page: … not found
// … please report this" (seen on Windows, during a re-compose).
func TestKeepingAwakeLeavesASandboxBeingChangedAlone(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	sandboxBeingChanged.Store(true)
	if said := keepAwakeFor("box")(); *starts != 0 || said != "" {
		t.Errorf("starts %d, said %q; want it left to the change under way", *starts, said)
	}
}

// A rebuild from the page that failed after removing the sandbox (sbx couldn't unpack its image, on Windows 2026-12-09) leaves
// none to wake: the job said so, and what to do. The page waking it then said "not found … sbx start: unknown command …
// please report this", twice.
func TestKeepingAwakeLeavesASandboxAFailedChangeTookAway(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	sandboxGone.Store(true)
	if said := keepAwakeFor("box")(); *starts != 0 || said != "" {
		t.Errorf("starts %d, said %q; want it left to the failed job's own word", *starts, said)
	}
}

// A failed action that leaves no sandbox is noted as such; one that leaves it there (stopped, say) isn't.
func TestAFailedActionThatLeavesNoSandboxNotesItGone(t *testing.T) {
	old := sandboxExists
	t.Cleanup(func() { sandboxExists = old; sandboxGone.Store(false) })
	for _, there := range []bool{false, true} {
		sandboxGone.Store(false)
		sandboxExists = func(string) (bool, error) { return there, nil }
		(&companionAdmin{name: "box"}).settle()
		if sandboxGone.Load() == there {
			t.Errorf("sandbox there: %v, noted gone: %v", there, sandboxGone.Load())
		}
	}
	sandboxGone.Store(false)
	sandboxExists = func(string) (bool, error) { return false, errors.New("sbx didn't answer") }
	(&companionAdmin{name: "box"}).settle()
	if sandboxGone.Load() {
		t.Error("noted gone on sbx not answering")
	}
}

func TestKeepingAwakeDoesNothingWithATerminalAttached(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	setAttached(true)
	if said := keepAwakeFor("box")(); *starts != 0 || said != "" {
		t.Errorf("starts %d, said %q", *starts, said)
	}
}

func TestKeepingAwakeSaysWhenTheSandboxWontStart(t *testing.T) {
	keepAwakeStandIns(t, false, false)
	if said := keepAwakeFor("box")(); !strings.Contains(said, "couldn't be started again") {
		t.Errorf("said %q", said)
	}
}

// A running sandbox is touched, which is what keeps sbx from stopping it.
func TestKeepingAwakeTouchesARunningSandbox(t *testing.T) {
	calls := loggingSbx(t, "box running\\n")
	keepAwakeStandIns(t, true, true)
	keepAwakeFor("box")()
	if data, _ := os.ReadFile(calls); !strings.Contains(string(data), "exec box -- true") {
		t.Errorf("sbx was asked:\n%s", data)
	}
}

// A sandbox sbx lists as running means sbx is signed in: what waking it found of sbx being signed out is no longer so.
func TestKeepingAwakeARunningSandboxClearsWhatWakingFoundOfSbxBeingSignedOut(t *testing.T) {
	foundSbxSignedOut(t)
	loggingSbx(t, "box running\\n")
	keepAwakeStandIns(t, true, true)
	keepAwakeFor("box")()
	if sbxrun.NotSignedInSeen() {
		t.Error("a sandbox is running and the page is still told sbx was found signed out")
	}
}

// The page asks for the theme's colour every minute; for a stopped sandbox,
// asking it would start it again, so the profile's record stands in.
func TestTheThemeOfAStoppedSandboxDoesntStartIt(t *testing.T) {
	lay := layout.New(t.TempDir(), t.TempDir())
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	calls := loggingSbx(t, "box stopped\\n")
	desk := themeDeskFor(lay, "box", state.Instance{Name: "box", Profile: "p"}, "claude")
	desk.color()
	checked(t, desk)
	if data, _ := os.ReadFile(calls); strings.Contains(string(data), "exec") {
		t.Errorf("a stopped sandbox was asked for its theme:\n%s", data)
	}
}

func TestARunningSandboxIsReadyForATurnAsItIs(t *testing.T) {
	starts := keepAwakeStandIns(t, true, true)
	var said []string
	if err := readyForTurn("box")(context.Background(), func(s string) { said = append(said, s) }); err != nil {
		t.Fatal(err)
	}
	if *starts != 0 || len(said) != 0 {
		t.Errorf("started %d times, said %v; want neither", *starts, said)
	}
}

// sbx exec starts a stopped sandbox itself, but can give up while it boots
// ("context deadline exceeded"): the turn waits for it to be up instead.
func TestAStoppedSandboxIsStartedForATurnSayingSo(t *testing.T) {
	starts := keepAwakeStandIns(t, false, true)
	stoppedOnPurpose.Store(true)
	var said []string
	if err := readyForTurn("box")(context.Background(), func(s string) { said = append(said, s) }); err != nil {
		t.Fatal(err)
	}
	if *starts != 1 || len(said) != 1 || !strings.Contains(said[0], "starting") {
		t.Errorf("started %d times, said %v", *starts, said)
	}
	if stoppedOnPurpose.Load() {
		t.Error("started for a turn, it's still taken as stopped on purpose, so the page won't keep it awake")
	}
}

func TestATurnSaysWhenTheSandboxWontStart(t *testing.T) {
	keepAwakeStandIns(t, false, false)
	err := readyForTurn("box")(context.Background(), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "sbx said no") {
		t.Errorf("err = %v, want sbx's own reason", err)
	}
}

func TestATurnSaysWhenNoVMCanStart(t *testing.T) {
	keepAwakeStandIns(t, false, true)
	want := noKVM(t)
	if err := readyForTurn("box")(context.Background(), func(string) {}); !errors.Is(err, want) {
		t.Errorf("err = %v, want the KVM advice", err)
	}
}

// A sandbox's folder inside a repository, not at its top, gets a review of
// the whole repository, which the agent's git can't see from the sandbox:
// vibe says so, and where to start it instead.
func TestAFolderBelowItsRepositorysTopIsWarnedAbout(t *testing.T) {
	need(t, "git")
	top := t.TempDir()
	if out, err := exec.Command("git", "-C", top, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	sub := filepath.Join(top, "sub")
	os.MkdirAll(sub, 0o755)
	notes := strings.Join(notesOf(func() { reviewTabFor(t.TempDir(), "box", state.Instance{Target: sub}) }), "\n")
	if !strings.Contains(notes, sub) || !strings.Contains(notes, "start vibe in "+top) {
		t.Errorf("notes: %q", notes)
	}
	if notes := notesOf(func() { reviewTabFor(t.TempDir(), "box", state.Instance{Target: top}) }); len(notes) != 0 {
		t.Errorf("at the top: %q", notes)
	}
}

// Reached through a link (as macOS's /var is /private/var), the top is
// named as the user reaches it, not as git resolves it.
func TestTheRepositorysTopIsNamedAsTheUserReachesIt(t *testing.T) {
	need(t, "git")
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	real := t.TempDir()
	if out, err := exec.Command("git", "-C", real, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	notes := strings.Join(notesOf(func() { reviewTabFor(t.TempDir(), "box", state.Instance{Target: filepath.Join(link, "sub")}) }), "\n")
	if !strings.Contains(notes, "start vibe in "+link+".") {
		t.Errorf("notes: %q", notes)
	}
}

// Git for the page's "new branch" runs in the sandbox, on its folder, and
// never waits for a credential nobody is there to give.
func TestTheSandboxsGitRunsThereOnItsFolderWithoutPrompting(t *testing.T) {
	calls := loggingSbx(t, "box running\\n")
	if _, err := sandboxGitFor("box", "/work/here")(context.Background(), "status", "--porcelain=v1"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(calls)
	want := "exec box -- env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes git -C /work/here status --porcelain=v1"
	if !strings.Contains(string(data), want) {
		t.Errorf("sbx was called with:\n%s\nwant %q", data, want)
	}
}

func TestNoFolderMeansNoGitInTheSandbox(t *testing.T) {
	if sandboxGitFor("box", "") != nil {
		t.Error("a sandbox with no folder on record got git to run")
	}
}

// In a folder below its repository's top, the agent may comment on the
// folder's files, and no others.
func TestTheAgentMayCommentOnlyOnTheFoldersFiles(t *testing.T) {
	need(t, "git")
	top := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = top
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	folder := filepath.Join(top, "sub")
	os.MkdirAll(folder, 0o755)
	may := agentMayComment(folder)
	if err := may("sub/a.go"); err != nil {
		t.Errorf("a file in the folder: %v", err)
	}
	if err := may("secret.txt"); err == nil || !strings.Contains(err.Error(), "isn't in the sandbox's folder") {
		t.Errorf("a file outside it: %v", err)
	}
}

func TestAPageStartedByARestartFromThePageIsServedButNotOpenedAgain(t *testing.T) {
	t.Setenv(companionNoOpenEnv, "1")
	for setting, want := range map[string]string{"": companionServe, "open": companionServe, "serve": companionServe, "off": companionOff} {
		if got, err := companionMode(false, setting); err != nil || got != want {
			t.Errorf("setting %q: %q, %v, want %q", setting, got, err, want)
		}
	}
	if got, _ := companionMode(true, ""); got != companionOff {
		t.Errorf("-N: %q", got)
	}
}

func TestWithoutThatOnlyTheSettingDecidesWhetherThePageIsOpened(t *testing.T) {
	t.Setenv(companionNoOpenEnv, "")
	if got, _ := companionMode(false, ""); got != companionOpen {
		t.Errorf("%q", got)
	}
}

func TestKeepingAwakeSaysWhySbxCouldNotStartTheSandbox(t *testing.T) {
	keepAwakeStandIns(t, false, false)
	if said := keepAwakeFor("box")(); !strings.Contains(said, "sbx said no") {
		t.Errorf("said %q, want sbx's reason", said)
	}
}

func TestKeepingAwakeSaysSbxIsSignedOutAndWhereToSignIn(t *testing.T) {
	keepAwakeStandIns(t, false, true)
	startSandboxForPage = func(context.Context, string) error {
		return &sbxrun.NotSignedInError{URL: "https://login.docker.com/activate?user_code=AAAA-BBBB", Code: "AAAA-BBBB"}
	}
	said := keepAwakeFor("box")()
	if !strings.Contains(said, "signed out") || !strings.Contains(said, "Admin tab") || !strings.Contains(said, "AAAA-BBBB") {
		t.Errorf("said %q", said)
	}
}

func TestATurnThatCannotStartTheSandboxBecauseSbxIsSignedOutSaysSoWithoutTheFixedWait(t *testing.T) {
	keepAwakeStandIns(t, false, true)
	startSandboxForPage = func(context.Context, string) error {
		return &sbxrun.NotSignedInError{URL: "https://login.docker.com/activate?user_code=AAAA-BBBB", Code: "AAAA-BBBB"}
	}
	err := readyForTurn("box")(context.Background(), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "isn't signed in to Docker") || strings.Contains(err.Error(), "3m0s") {
		t.Errorf("err = %v", err)
	}
}

// The page can wake the sandbox twice at once (New conversation's Start pressed while its options wake it; a turn while keeping it
// awake starts it): the second waits for the first's start rather than starting it again, and is told how it went.
func TestTwoWakesAtOnceStartTheSandboxOnce(t *testing.T) {
	turn := func() error { return readyForTurn("box")(context.Background(), func(string) {}) }
	awake := func() error {
		if said := keepAwakeFor("box")(); said != "" {
			return errors.New("keeping it awake said " + said + ", though another wake started it")
		}
		return nil
	}
	for name, second := range map[string]func() error{"a turn": turn, "keeping it awake": awake} {
		t.Run(name, func(t *testing.T) { twoWakesAtOnce(t, turn, second) })
	}
}

func twoWakesAtOnce(t *testing.T, first, second func() error) {
	keepAwakeStandIns(t, false, true)
	oldVM, oldJoined := vmCheck, joinedStart
	t.Cleanup(func() { vmCheck, joinedStart = oldVM, oldJoined })
	vmCheck = func() error { return nil }
	var starts atomic.Int32
	started, again, gate, joined := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	startSandboxForPage = func(context.Context, string) error {
		switch starts.Add(1) {
		case 1:
			close(started)
		case 2:
			close(again)
		}
		<-gate
		return nil
	}
	joinedStart = func() { close(joined) }
	a, b := make(chan error, 1), make(chan error, 1)
	go func() { a <- first() }()
	<-started
	go func() { b <- second() }()
	select {
	case <-joined:
	case <-again:
		t.Error("the second wake started the sandbox again")
	}
	close(gate)
	if err := <-a; err != nil {
		t.Errorf("the first wake: %v", err)
	}
	if err := <-b; err != nil {
		t.Errorf("the second wake: %v", err)
	}
	if n := starts.Load(); n != 1 {
		t.Errorf("started %d times", n)
	}
}
