package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/instructions"
	"vibe/internal/kitspec"
	"vibe/internal/layout"
	"vibe/internal/pathresolve"
	"vibe/internal/state"
)

// Every guided sandbox lets its agent install a tool it needs from apt without stopping to ask (the user had been adding this to
// each sandbox by hand), and only from apt: npm, PyPI and the like have had malicious packages, so those are the user's to allow.
// What it has to say is pinned.
func TestEverySandboxMayInstallToolsFromAptAndOnlyFromApt(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "library", "base", "apt-tools", "agent-instructions.md"))
	if err != nil {
		t.Fatalf("the base feature that tells agents so: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "## "+instructions.AptToolsHeading+"\n") {
		t.Fatalf("the feature has no %q section for the pointer to name:\n%s", instructions.AptToolsHeading, text)
	}
	for what, want := range map[string]string{
		"that it needn't ask": "without stopping to ask",
		"how":                 "sudo apt-get install -y",
		"only the repositories already configured": "already configured",
		"no new sources": "don't add a repository",
		"no other installers without the user's say-so": "unless the user has said you may",
		"that a rebuild loses what it installed":        "rebuilt",
		"to say what it installed":                      "Tell the user what you installed",
		"that a blocked host is the user's to allow":    "don't work around it",
		"that the project's own dependencies are apart": "project's own dependencies",
		"where the user says so":                        "~/.vibe/profiles/<profile>/agent-instructions.md",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the instruction doesn't say %s (%q):\n%s", what, want, text)
		}
	}
}

// Kit instructions are read when the agent thinks a kit is relevant, and one about to stop and ask for a tool doesn't: the rule is
// in what it always loads, for a profile with the feature.
func TestTheInstructionsAnAgentAlwaysLoadsLetItInstallFromApt(t *testing.T) {
	feature, err := os.ReadFile(filepath.Join(repoRoot(t), "library", "base", "apt-tools", "agent-instructions.md"))
	if err != nil {
		t.Fatal(err)
	}
	lay := layout.New(t.TempDir(), t.TempDir())
	if err := state.Save(lay.Home, state.Instance{Name: "box", Profile: "p"}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, lay.HomePath("profiles", "p", "config.yaml"), "name: p\n")
	writeFile(t, lay.HomePath("profiles", "p", "kit-instructions.md"), "## Other\n\nThings.\n\n"+string(feature))
	merged, _, err := instructionsFor(lay, "box")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, "without stopping to ask") {
		t.Errorf("the always-loaded instructions don't let it install from apt:\n%s", merged)
	}
	if mine := pathresolve.Tilde(lay.HomePath("profiles", "p", instructions.File)); !strings.Contains(merged, "("+mine+")") {
		t.Errorf("the rule doesn't name this profile's own instructions file (%s), where the user allows other installers:\n%s", mine, merged)
	}
	writeFile(t, lay.HomePath("profiles", "p", "kit-instructions.md"), "")
	if merged, _, _ := instructionsFor(lay, "box"); strings.Contains(merged, "without stopping to ask") {
		t.Errorf("a profile without the feature is given its rule:\n%s", merged)
	}
}

func TestEveryProfilesKitLetsItsAgentInstallFromApt(t *testing.T) {
	root, _ := goldenBundle(t)
	doc, _, err := loadKit(layout.New(t.TempDir(), root), bundledProfile)
	if err != nil {
		t.Fatal(err)
	}
	text, err := kitspec.MarshalV3(doc, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), instructions.AptToolsHeading) {
		t.Error("the kit's instructions don't let the agent install from apt")
	}
}
