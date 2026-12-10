package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"vibe/internal/cliargs"
	"vibe/internal/gittoken"
	"vibe/internal/prompt"
	"vibe/internal/state"
)

// asTyped gives every question vibe asks on the terminal one Terminal,
// fed keys, so a flow of questions is answered in turn as typed; once the
// keys run out, a question is quit. screen is what the questions drew.
func asTyped(t *testing.T, keys string) (screen func() string) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "screen")
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close(); in.Close() })
	tty := prompt.Keyed(keys, in, out)
	was := openTerminal
	openTerminal = func() (*prompt.Terminal, bool) { return tty, true }
	t.Cleanup(func() { openTerminal = was })
	return func() string {
		data, err := os.ReadFile(out.Name())
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
}

// withALineTerminal makes interactive() true, with line the answer to every question read a line at a time (confirmDefault's, or
// waitForEnter's): empty takes the default.
func withALineTerminal(t *testing.T, line string) {
	t.Helper()
	answer := filepath.Join(t.TempDir(), "line")
	if err := os.WriteFile(answer, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	was := openTerminalInput
	openTerminalInput = func() (*os.File, func(), bool) {
		f, err := os.Open(answer)
		if err != nil {
			t.Fatal(err)
		}
		return f, func() { f.Close() }, true
	}
	t.Cleanup(func() { openTerminalInput = was })
}

const (
	keyDown  = "j"
	keyEnter = "\r"
)

func downTo(n int) string { return strings.Repeat(keyDown, n) + keyEnter }

var someRepo = &gittoken.Repo{Owner: "someone", Name: "project"}

// The choices askGitAccess offers a sandbox without a token, nor any default or other sandbox's to take: none, a new one, one you have.
const (
	choiceNone = iota
	choiceGuided
	choicePaste
)

func TestASandboxIsGivenNoTokenUnlessTheUserSaysSo(t *testing.T) {
	stubGitAccess(t)
	screen := asTyped(t, keyEnter)
	access, choice, err := askGitAccess(t.TempDir(), "box", someRepo, nil, nil)
	if err != nil || access != nil || choice != gitNone {
		t.Errorf("askGitAccess = %v, %v, %v; want no access", access, choice, err)
	}
	if !strings.Contains(screen(), "no: you commit and push yourself") {
		t.Errorf("none wasn't offered: %q", screen())
	}
}

func TestAPastedTokenIsCheckedAndGivenWithTheRulesTicked(t *testing.T) {
	stubGitAccess(t)
	asTyped(t, downTo(choicePaste)+"good\r"+" "+keyEnter)
	access, choice, err := askGitAccess(t.TempDir(), "box", someRepo, nil, nil)
	if err != nil || choice != gitPaste || access == nil {
		t.Fatalf("askGitAccess = %v, %v, %v", access, choice, err)
	}
	want := &gitAccess{token: "good", source: gitTokenOwn, rules: []string{gittoken.RuleOrder[0]}, expires: fakeExpiry}
	if !reflect.DeepEqual(access, want) {
		t.Errorf("access = %+v, want %+v", access, want)
	}
}

func TestATokenThatIsNoTokenIsAskedForAgain(t *testing.T) {
	stubGitAccess(t)
	// Spaces no token has, then the same token pasted twice, then the token.
	out := stderrOf(t, func() {
		asTyped(t, downTo(choicePaste)+"go od\r"+"goodgood\r"+"good\r"+keyEnter)
		access, _, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, nil)
		if access == nil || access.token != "good" {
			t.Errorf("access = %+v, want the good token", access)
		}
	})
	for _, said := range []string{"doesn't look like a GitHub token", "the same token twice over"} {
		if !strings.Contains(out, said) {
			t.Errorf("didn't say %q: %q", said, out)
		}
	}
}

func TestGivingUpOnPastingLeavesTheSandboxAsItWas(t *testing.T) {
	stubGitAccess(t)
	asTyped(t, downTo(choicePaste)+keyEnter)
	if access, choice, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, nil); access != nil || choice != gitNone {
		t.Errorf("an empty paste gave %+v, %v", access, choice)
	}
	current := &state.Instance{Name: "box", GitToken: gitTokenOwn, GitTokenExpires: fakeExpiry.Add(60 * 24 * time.Hour)}
	// renew, keep, take away, a new one, paste
	asTyped(t, downTo(4)+keyEnter)
	if access, choice, _ := askGitAccess(t.TempDir(), "box", someRepo, current, nil); access != nil || choice != gitKeep {
		t.Errorf("an empty paste over a token gave %+v, %v; want it kept", access, choice)
	}
}

func TestARejectedTokenOffersTryingAgainUsingItAnywayOrGoingOn(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		want       *gitAccess
	}{
		{"try again", "bad\r" + keyEnter + "good\r" + keyEnter, &gitAccess{token: "good", source: gitTokenOwn, rules: []string{}, expires: fakeExpiry}},
		{"use it anyway", "bad\r" + downTo(1) + keyEnter, &gitAccess{token: "bad", source: gitTokenOwn, rules: []string{}}},
		{"go on without", "bad\r" + downTo(2), nil},
		{"quit", "bad\rq", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stubGitAccess(t)
			asTyped(t, downTo(choicePaste)+tt.keys)
			access, _, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, nil)
			if !reflect.DeepEqual(access, tt.want) {
				t.Errorf("access = %+v, want %+v", access, tt.want)
			}
		})
	}
}

func TestAReadOnlyTokenCanBeGivenReadOnlyWithoutAskingForPushRules(t *testing.T) {
	stubGitAccess(t)
	asTyped(t, downTo(choicePaste)+"readonly\r"+keyEnter)
	access, _, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, []string{gittoken.RuleFeatureBranch})
	want := &gitAccess{token: "readonly", source: gitTokenOwn, rules: []string{gittoken.RuleFeatureBranch}, expires: fakeExpiry, readOnly: true}
	if !reflect.DeepEqual(access, want) {
		t.Errorf("access = %+v, want %+v", access, want)
	}
	for _, tt := range []struct{ name, keys string }{{"try again, then give up", downTo(1) + keyEnter}, {"go on without", downTo(2)}} {
		t.Run(tt.name, func(t *testing.T) {
			asTyped(t, downTo(choicePaste)+"readonly\r"+tt.keys)
			if access, _, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, nil); access != nil {
				t.Errorf("access = %+v, want none", access)
			}
		})
	}
}

func TestANewTokenIsMadeOnGitHubsPageForTheLifetimePicked(t *testing.T) {
	stubGitAccess(t)
	withALineTerminal(t, "")
	// The lifetimes start on tokenDays; one down is the next longer.
	out := stderrOf(t, func() {
		asTyped(t, downTo(choiceGuided)+downTo(1)+"good\r"+keyEnter)
		access, choice, _ := askGitAccess(t.TempDir(), "box", someRepo, nil, nil)
		if choice != gitGuided || access == nil || access.token != "good" || access.source != gitTokenOwn {
			t.Errorf("access = %+v, %v", access, choice)
		}
	})
	u := gittoken.NewTokenURL("vibe box", tokenDescription("box", someRepo), "someone", 90)
	if !strings.Contains(out, u) {
		t.Errorf("the page for a 90-day token for someone/project wasn't given (%s): %q", u, out)
	}
	if !strings.Contains(out, "someone/project") || !strings.Contains(out, "Only select repositories") {
		t.Errorf("the steps on GitHub's page weren't said: %q", out)
	}
}

func TestQuittingTheLifetimeTakesTheUsualOne(t *testing.T) {
	asTyped(t, "q")
	if got := pickTokenDays(tokenDays); got != tokenDays {
		t.Errorf("pickTokenDays = %d, want %d", got, tokenDays)
	}
}

func saveDefaultToken(t *testing.T, home, token string, expires time.Time) {
	t.Helper()
	if !storeDefaultToken(home, token, expires) {
		t.Fatal("the default token wasn't stored")
	}
}

func TestTheDefaultTokenIsOfferedAndGivenAsTheDefault(t *testing.T) {
	stubGitAccess(t)
	home := t.TempDir()
	saveDefaultToken(t, home, "good", fakeExpiry)
	screen := asTyped(t, downTo(1)+keyEnter)
	access, choice, _ := askGitAccess(home, "box", someRepo, nil, nil)
	want := &gitAccess{token: "good", source: gitTokenDefault, rules: []string{}, expires: fakeExpiry}
	if choice != gitDefault || !reflect.DeepEqual(access, want) {
		t.Errorf("access = %+v, %v; want %+v", access, choice, want)
	}
	if !strings.Contains(screen(), "your default token") {
		t.Errorf("the default wasn't offered: %q", screen())
	}
}

func TestAnExpiredDefaultTokenIsNotOffered(t *testing.T) {
	stubGitAccess(t)
	home := t.TempDir()
	saveDefaultToken(t, home, "good", fakeNow.Add(-time.Hour))
	var screen func() string
	out := stderrOf(t, func() {
		screen = asTyped(t, keyEnter)
		askGitAccess(home, "box", someRepo, nil, nil)
	})
	if strings.Contains(screen(), "your default token") {
		t.Errorf("an expired default was offered: %q", screen())
	}
	if !strings.Contains(out, "'vibe --setup' renews it") {
		t.Errorf("didn't say how to renew it: %q", out)
	}
}

func TestADefaultTokenThatIsTurnedDownLeavesTheSandboxAsItWas(t *testing.T) {
	stubGitAccess(t)
	home := t.TempDir()
	saveDefaultToken(t, home, "bad", fakeExpiry)
	asTyped(t, downTo(1)+downTo(2))
	if access, choice, _ := askGitAccess(home, "box", someRepo, nil, nil); access != nil || choice != gitNone {
		t.Errorf("access = %+v, %v; want none", access, choice)
	}
}

func TestAnotherSandboxsTokenCanBeTaken(t *testing.T) {
	stubGitAccess(t)
	home := t.TempDir()
	if err := state.Save(home, state.Instance{Name: "other", Target: "/code/other", GitToken: gitTokenOwn, GitTokenExpires: fakeExpiry}); err != nil {
		t.Fatal(err)
	}
	if err := gittoken.Save(state.GitTokenPath(home, "other"), "good"); err != nil {
		t.Fatal(err)
	}
	// none, a new one, paste, another sandbox's; then the only sandbox.
	screen := asTyped(t, downTo(3)+keyEnter+keyEnter)
	access, choice, _ := askGitAccess(home, "box", someRepo, nil, nil)
	want := &gitAccess{token: "good", source: gitTokenOwn, rules: []string{}, expires: fakeExpiry}
	if choice != gitDonor || !reflect.DeepEqual(access, want) {
		t.Errorf("access = %+v, %v; want %+v", access, choice, want)
	}
	if !strings.Contains(screen(), "other — /code/other") {
		t.Errorf("the other sandbox wasn't offered: %q", screen())
	}
	asTyped(t, downTo(3)+"\x1b")
	if access, choice, _ := askGitAccess(home, "box", someRepo, nil, nil); access != nil || choice != gitNone {
		t.Errorf("quitting the sandboxes gave %+v, %v", access, choice)
	}
}

func TestASandboxWithATokenKeepsItUnlessItIsNearlyExpired(t *testing.T) {
	stubGitAccess(t)
	for _, tt := range []struct {
		name    string
		expires time.Time
		keys    string
		want    gitChoice
	}{
		{"enter keeps a token with time left", fakeNow.Add(60 * 24 * time.Hour), keyEnter, gitKeep},
		{"enter renews one nearly expired", fakeNow.Add(time.Hour), keyEnter, gitRenew},
		{"quitting keeps it", fakeNow.Add(time.Hour), "q", gitKeep},
		{"it can be taken away", fakeNow.Add(time.Hour), downTo(2), gitNone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			asTyped(t, tt.keys)
			current := &state.Instance{Name: "box", GitToken: gitTokenOwn, GitTokenExpires: tt.expires}
			if access, choice, _ := askGitAccess(t.TempDir(), "box", someRepo, current, nil); access != nil || choice != tt.want {
				t.Errorf("askGitAccess = %+v, %v; want %v", access, choice, tt.want)
			}
		})
	}
}

func TestANewTokenForASandboxThatHadOneKeepsItsRules(t *testing.T) {
	stubGitAccess(t)
	asTyped(t, downTo(4)+"good\r"+keyEnter)
	current := &state.Instance{Name: "box", GitToken: gitTokenOwn, GitTokenExpires: fakeExpiry, GitRules: []string{gittoken.RuleNoDefaultBranch}}
	access, _, _ := askGitAccess(t.TempDir(), "box", someRepo, current, nil)
	if access == nil || !reflect.DeepEqual(access.rules, []string{gittoken.RuleNoDefaultBranch}) {
		t.Errorf("access = %+v, want the rules it had", access)
	}
}

func TestQuittingTheRulesKeepsThoseTickedToStartWith(t *testing.T) {
	asTyped(t, "q")
	preset := []string{gittoken.RuleNoDefaultBranch}
	if got := pickGitRules(preset); !reflect.DeepEqual(got, preset) {
		t.Errorf("pickGitRules = %v, want %v", got, preset)
	}
	asTyped(t, " "+keyDown+" "+keyEnter)
	if got := pickGitRules(preset); !reflect.DeepEqual(got, []string{gittoken.RuleFeatureBranch}) {
		t.Errorf("pickGitRules = %v, want only the first ticked", got)
	}
}

func TestATokenThatReachesMoreThanItShouldIsTheUsersToTurnDown(t *testing.T) {
	stubGitAccess(t)
	broad := gittoken.Report{Login: "someone", Repo: someRepo, SeesRepo: true, CanPush: true, Expires: fakeExpiry, OtherRepos: []string{"someone/else"}}
	checkGitToken = func(string, *gittoken.Repo) gittoken.Report { return broad }
	for _, tt := range []struct {
		name, keys string
		want       vetVerdict
	}{
		{"use it as it is", downTo(1), vetUse},
		{"try a different one", downTo(2), vetRetry},
		{"go on without", downTo(3), vetSkip},
		{"quit", "q", vetSkip},
		{"check it again once narrowed", keyEnter + downTo(1), vetUse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			asTyped(t, tt.keys)
			if got, _ := vetGitToken("good", someRepo, true, false, skipWithoutToken); got != tt.want {
				t.Errorf("vetGitToken = %v, want %v", got, tt.want)
			}
		})
	}
}

func withSandboxThere(t *testing.T, there bool) {
	t.Helper()
	was := sandboxExists
	sandboxExists = func(string) (bool, error) { return there, nil }
	t.Cleanup(func() { sandboxExists = was })
}

func TestGitTokenIsRefusedWhereItCannotBeDone(t *testing.T) {
	stubGitAccess(t)
	home := t.TempDir()
	if err := doGitToken(home, cliargs.Args{GitTokenEnv: "T", NoGitToken: true}, "box", "/code/box"); err == nil || !strings.Contains(err.Error(), "contradict") {
		t.Errorf("both ways at once: %v", err)
	}
	withSandboxThere(t, false)
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err == nil || !strings.Contains(err.Error(), "no sandbox 'box' yet") {
		t.Errorf("no sandbox: %v", err)
	}
	withSandboxThere(t, true)
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err == nil || !strings.Contains(err.Error(), "no record") {
		t.Errorf("no record: %v", err)
	}
	if err := state.Save(home, state.Instance{Name: "box", Target: "/code/box"}); err != nil {
		t.Fatal(err)
	}
	if err := doGitToken(home, cliargs.Args{GitRules: "nonsense"}, "box", "/code/box"); err == nil {
		t.Error("an unknown rule was taken")
	}
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Errorf("no terminal: %v", err)
	}
}

func TestGitTokenGivesTheSandboxTheTokenPicked(t *testing.T) {
	git := stubGitAccess(t)
	withSandboxThere(t, true)
	withALineTerminal(t, "")
	home := t.TempDir()
	if err := state.Save(home, state.Instance{Name: "box", Target: "/code/box"}); err != nil {
		t.Fatal(err)
	}
	asTyped(t, downTo(choicePaste)+"good\r"+keyEnter)
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err != nil {
		t.Fatal(err)
	}
	if git.secrets["box"] != "good" {
		t.Errorf("sbx was given %q", git.secrets["box"])
	}
	inst, _, _ := state.Load(home, "box")
	if inst.GitToken != gitTokenOwn || !inst.GitTokenExpires.Equal(fakeExpiry) {
		t.Errorf("recorded %+v", inst)
	}

	// Asked again: enter keeps it; then take it away.
	asTyped(t, keyEnter)
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err != nil || git.secrets["box"] != "good" {
		t.Errorf("keeping it: %v, sbx has %q", err, git.secrets["box"])
	}
	// Keep is highlighted, a token with a week left being no reason to renew; take away is next.
	asTyped(t, downTo(1))
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err != nil {
		t.Fatal(err)
	}
	if _, has := git.secrets["box"]; has {
		t.Error("the token wasn't taken away")
	}
	if inst, _, _ := state.Load(home, "box"); inst.GitToken != "" {
		t.Errorf("still recorded: %+v", inst)
	}

	// With none, none stays none.
	asTyped(t, keyEnter)
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err != nil {
		t.Fatal(err)
	}
}

func TestGitTokenRenewsANearlyExpiredToken(t *testing.T) {
	git := stubGitAccess(t)
	withSandboxThere(t, true)
	withALineTerminal(t, "")
	home := t.TempDir()
	if err := state.Save(home, state.Instance{Name: "box", Target: "/code/box", GitToken: gitTokenOwn, GitTokenExpires: fakeNow.Add(time.Hour), GitRules: []string{gittoken.RuleFeatureBranch}}); err != nil {
		t.Fatal(err)
	}
	asTyped(t, keyEnter+"good\r")
	if err := doGitToken(home, cliargs.Args{}, "box", "/code/box"); err != nil {
		t.Fatal(err)
	}
	inst, _, _ := state.Load(home, "box")
	if git.secrets["box"] != "good" || !inst.GitTokenExpires.Equal(fakeExpiry) || !reflect.DeepEqual(inst.GitRules, []string{gittoken.RuleFeatureBranch}) {
		t.Errorf("sbx has %q, recorded %+v", git.secrets["box"], inst)
	}
}

// The choices --setup offers with a default token already stored.
const (
	setupKeep = iota
	setupRenew
	setupGuided
	setupPaste
	setupRemove
)

func TestSetupStoresADefaultTokenOnlyWhenAskedTo(t *testing.T) {
	stubGitAccess(t)
	withALineTerminal(t, "")
	home := t.TempDir()
	path := state.DefaultGitTokenPath(home)

	asTyped(t, keyEnter)
	setUpDefaultGitToken(home)
	if _, has, _ := gittoken.Load(path); has {
		t.Fatal("a default was stored unasked")
	}

	asTyped(t, downTo(2)+"good\r")
	setUpDefaultGitToken(home)
	if token, _, _ := gittoken.Load(path); token != "good" || !gittoken.LoadExpiry(path).Equal(fakeExpiry) {
		t.Errorf("stored %q expiring %v", token, gittoken.LoadExpiry(path))
	}

	asTyped(t, "q")
	setUpDefaultGitToken(home)
	asTyped(t, keyEnter)
	setUpDefaultGitToken(home)
	if _, has, _ := gittoken.Load(path); !has {
		t.Fatal("quitting or keeping lost the default")
	}

	asTyped(t, downTo(setupRemove))
	setUpDefaultGitToken(home)
	if _, has, _ := gittoken.Load(path); has {
		t.Error("the default wasn't removed")
	}
}

func TestSetupRenewsOrReplacesTheDefaultToken(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		want       string
	}{
		{"renew", downTo(setupRenew) + "good\r", "good"},
		{"a new one", downTo(setupGuided) + keyEnter + "good\r", "good"},
		{"one you have", downTo(setupPaste) + "good\r", "good"},
		{"giving up keeps it", downTo(setupPaste) + keyEnter, "old"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stubGitAccess(t)
			withALineTerminal(t, "")
			home := t.TempDir()
			// Far from expiring, so keep is highlighted, and the moves count from the top.
			saveDefaultToken(t, home, "old", fakeNow.Add(60*24*time.Hour))
			asTyped(t, tt.keys)
			setUpDefaultGitToken(home)
			if token, _, _ := gittoken.Load(state.DefaultGitTokenPath(home)); token != tt.want {
				t.Errorf("the default is %q, want %q", token, tt.want)
			}
		})
	}
}

func TestSetupOffersToRenewADefaultTokenNearlyExpired(t *testing.T) {
	stubGitAccess(t)
	withALineTerminal(t, "")
	home := t.TempDir()
	saveDefaultToken(t, home, "old", fakeNow.Add(time.Hour))
	asTyped(t, keyEnter+"good\r")
	setUpDefaultGitToken(home)
	if token, _, _ := gittoken.Load(state.DefaultGitTokenPath(home)); token != "good" {
		t.Errorf("enter didn't renew it: the default is %q", token)
	}
}

func batchOf(names ...string) []state.Instance {
	var picked []state.Instance
	for _, n := range names {
		picked = append(picked, state.Instance{Name: n, Target: "/code/" + n})
	}
	return picked
}

func TestABatchIsGivenTheTokenPicked(t *testing.T) {
	for _, tt := range []struct {
		name, keys, line string
		want             batchToken
	}{
		{"one you have", downTo(1) + "good\r", "", batchToken{token: "good", source: gitTokenOwn, expires: fakeExpiry}},
		{"one you have, kept as the default", downTo(1) + "good\r", "y", batchToken{token: "good", source: gitTokenDefault, expires: fakeExpiry, nowDefault: true}},
		{"a new one", keyEnter + keyEnter + "good\r", "", batchToken{token: "good", source: gitTokenOwn, expires: fakeExpiry}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stubGitAccess(t)
			withALineTerminal(t, tt.line)
			home := t.TempDir()
			asTyped(t, tt.keys)
			got, ok := askBatchToken(home, batchOf("one", "two"))
			if !ok || got != tt.want {
				t.Errorf("askBatchToken = %+v, %v; want %+v", got, ok, tt.want)
			}
			stored, _, _ := gittoken.Load(state.DefaultGitTokenPath(home))
			if tt.want.nowDefault != (stored == "good") {
				t.Errorf("the default is %q", stored)
			}
		})
	}
}

func TestABatchCanBeGivenTheDefaultOrAnotherSandboxsToken(t *testing.T) {
	stubGitAccess(t)
	withALineTerminal(t, "")
	home := t.TempDir()
	saveDefaultToken(t, home, "good", fakeExpiry)
	asTyped(t, keyEnter)
	if got, ok := askBatchToken(home, batchOf("one", "two")); !ok || got != (batchToken{token: "good", source: gitTokenDefault, expires: fakeExpiry}) {
		t.Errorf("the default: %+v, %v", got, ok)
	}

	home = t.TempDir()
	if err := state.Save(home, state.Instance{Name: "other", Target: "/code/other", GitToken: gitTokenOwn, GitTokenExpires: fakeExpiry}); err != nil {
		t.Fatal(err)
	}
	if err := gittoken.Save(state.GitTokenPath(home, "other"), "good"); err != nil {
		t.Fatal(err)
	}
	// a new one, one you have, another sandbox's; then the only sandbox.
	asTyped(t, downTo(2)+keyEnter)
	if got, ok := askBatchToken(home, batchOf("one", "two")); !ok || got != (batchToken{token: "good", source: gitTokenOwn, expires: fakeExpiry}) {
		t.Errorf("another sandbox's: %+v, %v", got, ok)
	}
}

func TestGivingUpOnABatchsTokenChangesNothing(t *testing.T) {
	stubGitAccess(t)
	withALineTerminal(t, "")
	home := t.TempDir()
	saveDefaultToken(t, home, "bad", fakeExpiry)
	for _, keys := range []string{"q", keyEnter + downTo(2), downTo(2) + keyEnter, downTo(2) + "\x1b"} {
		asTyped(t, keys)
		if got, ok := askBatchToken(home, batchOf("one", "two")); ok {
			t.Errorf("%q gave %+v", keys, got)
		}
	}
}
