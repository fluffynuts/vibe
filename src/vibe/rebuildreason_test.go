package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/cliargs"
	"vibe/internal/layout"
	"vibe/internal/sbxtest"
	"vibe/internal/state"
)

// builtWithParts is sandbox "box" of profile "p", built now: its fingerprint and the parts it's made of recorded, as a build
// records them.
func builtWithParts(t *testing.T) (lay layout.Layout, inst state.Instance) {
	t.Helper()
	lay = updateLayout(t)
	inst = state.Instance{Name: "box", Profile: "p", Target: t.TempDir(), Agent: "claude"}
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	if inst.KitHash == "" || len(inst.KitParts) == 0 {
		t.Fatalf("want the fingerprint and its parts recorded, got %q and %d parts", inst.KitHash, len(inst.KitParts))
	}
	return lay, inst
}

// recordAsBuiltNow records in inst what its sandbox would be built from now, as a build does.
func recordAsBuiltNow(lay layout.Layout, inst *state.Instance) error {
	doc, merged, err := loadKit(lay, inst.Profile)
	if err != nil {
		return err
	}
	return recordBuild(lay, inst, doc, merged)
}

func TestRecordingWhatASandboxIsMadeOfLeavesItsFingerprintAsItWas(t *testing.T) {
	lay, inst := builtWithParts(t)
	want, err := kitFingerprint(lay, inst)
	if err != nil {
		t.Fatal(err)
	}
	if inst.KitHash != want {
		t.Fatal("the fingerprint recorded differs from kitFingerprint's: every sandbox would be taken as out of date")
	}
	if why, err := sandboxOutOfDate(lay, inst); err != nil || why != "" {
		t.Fatalf("just built: %q, %v", why, err)
	}
}

func TestANewStepNamesItselfAsWhatMadeTheSandboxOutOfDate(t *testing.T) {
	lay, inst := builtWithParts(t)
	writeFile(t, lay.HomePath("profiles", "p", "install-scripts", "99-pager"),
		"#!/bin/sh\n# vibe: description: Give git a pager the sandbox has\necho pager\n")
	why, err := sandboxOutOfDate(lay, inst)
	t.Log(why)
	if err != nil || !strings.Contains(why, "added") || !strings.Contains(why, "Give git a pager the sandbox has") {
		t.Fatalf("want the new step named as added, got %q, %v", why, err)
	}
}

func TestAChangedStepNamesItselfAsWhatMadeTheSandboxOutOfDate(t *testing.T) {
	lay, inst := builtWithParts(t)
	writeFile(t, lay.HomePath("profiles", "p", "install-scripts", "98-tools"),
		"#!/bin/sh\n# vibe: description: Install the tools\necho v1\n")
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	writeFile(t, lay.HomePath("profiles", "p", "install-scripts", "98-tools"),
		"#!/bin/sh\n# vibe: description: Install the tools\necho v2\n")
	why, err := sandboxOutOfDate(lay, inst)
	if err != nil || !strings.Contains(why, "changed") || !strings.Contains(why, "Install the tools") || strings.Contains(why, "added") {
		t.Fatalf("want the step named as changed, and nothing else, got %q, %v", why, err)
	}
}

func TestARemovedStepNamesItselfAsWhatMadeTheSandboxOutOfDate(t *testing.T) {
	lay, inst := builtWithParts(t)
	writeFile(t, lay.HomePath("profiles", "p", "install-scripts", "98-tools"),
		"#!/bin/sh\n# vibe: description: Install the tools\necho v1\n")
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lay.HomePath("profiles", "p", "install-scripts", "98-tools")); err != nil {
		t.Fatal(err)
	}
	why, err := sandboxOutOfDate(lay, inst)
	if err != nil || !strings.Contains(why, "removed") || !strings.Contains(why, "Install the tools") {
		t.Fatalf("want the step named as removed, got %q, %v", why, err)
	}
}

func TestAFolderNowGivenNamesItselfAsWhatMadeTheSandboxOutOfDate(t *testing.T) {
	lay := updateLayout(t)
	nuget := filepath.Join(t.TempDir(), "nuget")
	writeFile(t, lay.HomePath("profiles", "p", "settings.yaml"), "nugetDir: "+nuget+"\n")
	inst := state.Instance{Name: "box", Profile: "p", Target: t.TempDir(), Agent: "claude"}
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(nuget, "packages"), 0o755); err != nil {
		t.Fatal(err)
	}
	why, err := sandboxOutOfDate(lay, inst)
	if err != nil || !strings.Contains(why, "folder") || !strings.Contains(why, "nuget") {
		t.Fatalf("want the folder named, got %q, %v", why, err)
	}
}

func TestASandboxBuiltBeforeItsPartsWereRecordedSaysTheChangeCantBeNamed(t *testing.T) {
	lay, inst := builtWithParts(t)
	inst.KitParts = nil
	writeFile(t, lay.HomePath("profiles", "p", "install-scripts", "99-pager"), "#!/bin/sh\n# vibe: description: Give git a pager\necho pager\n")
	why, err := sandboxOutOfDate(lay, inst)
	if err != nil || !strings.Contains(why, "older vibe") {
		t.Fatalf("want it to say an older vibe built it, so the change can't be named, got %q, %v", why, err)
	}
}

// A sandbox up to date was built from what it would be built from now, so a session start records those parts for it, rebuilding
// nothing: its next change can then be named.
func TestAnUpToDateSandboxFromBeforePartsGainsThemWhenItsSessionStarts(t *testing.T) {
	lay := updateLayout(t)
	inst := sandboxFor(t, lay, true)
	if len(inst.KitParts) != 0 {
		t.Fatal("want a sandbox recorded without its parts, as an older vibe recorded them")
	}
	rebuilds, _ := standIns(t, 0)
	if err := autoUpdate(lay, cliargs.Args{}, "box", inst.Target); err != nil {
		t.Fatal(err)
	}
	if *rebuilds != 0 {
		t.Fatalf("want nothing rebuilt, got %d", *rebuilds)
	}
	got, _, err := state.Load(lay.Home, "box")
	if err != nil || len(got.KitParts) == 0 || got.KitHash != inst.KitHash {
		t.Fatalf("want its parts recorded and its fingerprint as it was, got %d parts, %v", len(got.KitParts), err)
	}
}

// What a sandbox's record says it was built from is what it was built from. A rebuild reads the profile before it removes
// the old sandbox, and sbx then takes minutes over a big kit: a change made in either time isn't in the sandbox, so it
// mustn't be in its record, or the sandbox would be taken as up to date with a change it hasn't.
func TestAProfileChangedWhileTheSandboxBuildsIsNotRecordedAsBuiltIn(t *testing.T) {
	for _, during := range []string{"rm", "create"} {
		t.Run("changed during sbx "+during, func(t *testing.T) {
			lay := updateLayout(t)
			inst := sandboxRecord(t, lay, "box", "p").inst
			settings := lay.HomePath("profiles", "p", "settings.yaml")
			dir := sbxtest.OnPath(t, "echo \"$*\" >>\"$(dirname \"$0\")/calls\"\n"+
				"[ \"$1\" = "+during+" ] && printf 'env:\\n  LATE_EDIT: \"1\"\\n' >>"+shellQuote(settings)+"\n"+
				"[ \"$1\" = ls ] && [ \"$2\" = --quiet ] && { printf 'box running\\n' | cut -d' ' -f1; exit 0; }\n"+
				sbxLsJSON("box running\\n")+"exit 0\n")
			if err := rebuildSandbox(context.Background(), lay, cliargs.Args{Force: true}, "box", inst.Target, true, false); err != nil {
				t.Fatal(err)
			}
			calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
			if !strings.Contains(string(calls), "\n"+during) && !strings.HasPrefix(string(calls), during) {
				t.Fatalf("sbx wasn't asked to %s: %s", during, calls)
			}
			after, _, err := state.Load(lay.Home, "box")
			if err != nil {
				t.Fatal(err)
			}
			why, err := sandboxOutOfDate(lay, after)
			if err != nil || !strings.Contains(why, "LATE_EDIT") {
				t.Fatalf("want the change made during the build said to be missing from the sandbox, got %q, %v", why, err)
			}
		})
	}
}

func TestASandboxRebuiltFromAnUnchangedProfileIsUpToDate(t *testing.T) {
	lay := updateLayout(t)
	inst := sandboxRecord(t, lay, "box", "p").inst
	sbxtest.OnPath(t, "[ \"$1\" = ls ] && [ \"$2\" = --quiet ] && { echo box; exit 0; }\n"+sbxLsJSON("box running\\n")+"exit 0\n")
	if err := rebuildSandbox(context.Background(), lay, cliargs.Args{Force: true}, "box", inst.Target, true, false); err != nil {
		t.Fatal(err)
	}
	after, _, err := state.Load(lay.Home, "box")
	if err != nil {
		t.Fatal(err)
	}
	if why, err := sandboxOutOfDate(lay, after); err != nil || why != "" || len(after.KitParts) == 0 {
		t.Fatalf("want it up to date with its parts recorded, got %q (%d parts), %v", why, len(after.KitParts), err)
	}
}

// A re-compose (vibe -C, or the page's) always rebuilds the sandbox, as asked: it says what the rebuild brings in, as a session
// start does for a sandbox found out of date, so the user isn't left to guess.
func TestReComposingSaysWhatTheRebuildBringsIn(t *testing.T) {
	lay, _ := instructionsFixture(t)
	inst := state.Instance{Name: "foo-browser", Profile: "foo-browser", Target: t.TempDir(), Agent: "claude"}
	// Composed once, as the sandbox was built from: the fixture's profile is written by hand, and its first re-compose changes it.
	if err := recomposeProfile(lay, cliargs.Args{Force: true, Profile: "foo-browser"}, "foo-browser", inst.Target, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(lay.Home, inst); err != nil {
		t.Fatal(err)
	}
	writeFile(t, lay.BundlePath("library", "dashboard", "install-scripts", "02-tool"), "#!/bin/sh\n# vibe: description: Install the new tool\necho tool\n")
	var err error
	said := strings.Join(notesOf(func() {
		err = recomposeProfile(lay, cliargs.Args{Force: true, Profile: "foo-browser"}, "foo-browser", inst.Target, false, nil)
	}), "\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(said, "sandbox 'foo-browser'") || !strings.Contains(said, "added install step “Install the new tool”") {
		t.Errorf("want the rebuild's change named, got:\n%s", said)
	}
}

func TestReComposingWithNothingChangedSaysSo(t *testing.T) {
	lay, _ := instructionsFixture(t)
	inst := state.Instance{Name: "foo-browser", Profile: "foo-browser", Target: t.TempDir(), Agent: "claude"}
	// Composed once, as the sandbox was built from: the fixture's profile is written by hand, and its first re-compose changes it.
	if err := recomposeProfile(lay, cliargs.Args{Force: true, Profile: "foo-browser"}, "foo-browser", inst.Target, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := recordAsBuiltNow(lay, &inst); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(lay.Home, inst); err != nil {
		t.Fatal(err)
	}
	said := strings.Join(notesOf(func() {
		if err := recomposeProfile(lay, cliargs.Args{Force: true, Profile: "foo-browser"}, "foo-browser", inst.Target, false, nil); err != nil {
			t.Error(err)
		}
	}), "\n")
	if !strings.Contains(said, "nothing it's built from has changed") {
		t.Errorf("want it said that the rebuild changes nothing, got:\n%s", said)
	}
}

func TestAChangeToTheKitsOtherSettingsIsNamedWithoutEmptyQuotes(t *testing.T) {
	got := whatChanged([]string{"agent: claude|", "the kit's other settings: |aaa"}, []string{"agent: claude|", "the kit's other settings: |bbb"})
	if got != "changed the kit's other settings" {
		t.Fatalf("got %q", got)
	}
}
