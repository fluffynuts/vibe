package main

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"vibe/internal/kitspec"
	"vibe/internal/layout"
	"vibe/internal/library"
)

// sbxStepWidth is as much of a step's description as sbx shows while it builds a sandbox: it cuts the rest to "…" ("Make sure
// the image has the tools the features and vibe's o…", seen on Windows), losing what the step is about.
const sbxStepWidth = 59

// Every step a kit gives sbx (an install step, a startup step, one vibe makes itself) says what it does in what sbx shows of it.
// Each library feature is composed onto the base ones in turn, as a profile would have it, and its kit built.
func TestEveryStepsDescriptionFitsWhatSbxShows(t *testing.T) {
	repo := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(repo, "library"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "base" || filepath.Ext(e.Name()) == ".example" {
			continue
		}
		root := t.TempDir()
		for _, name := range []string{"config.yaml", "settings.yaml", "defaults", "library"} {
			if err := os.Symlink(filepath.Join(repo, name), filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
		}
		lay := layout.New(t.TempDir(), repo)
		if err := library.Compose(append(lay.BaseFeatures(), e.Name()), lay.FeatureDir, filepath.Join(root, "profiles", bundledProfile)); err != nil {
			t.Fatalf("composing %s: %v", e.Name(), err)
		}
		doc, _, err := loadKit(layout.New(t.TempDir(), root), bundledProfile)
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		text, err := kitspec.MarshalV3(doc, "claude")
		if err != nil {
			t.Fatal(err)
		}
		var spec interface{}
		if err := yaml.Unmarshal(text, &spec); err != nil {
			t.Fatal(err)
		}
		for _, d := range stepDescriptions(spec) {
			if n := len([]rune(d)); n > sbxStepWidth && !seen[d] {
				seen[d] = true
				t.Errorf("%d characters, past sbx's %d (with %s): %q", n, sbxStepWidth, e.Name(), d)
			}
		}
	}
}

// stepDescriptions are the descriptions of the steps in a kit spec: whatever has a command and a description.
func stepDescriptions(v interface{}) []string {
	var found []string
	switch v := v.(type) {
	case map[string]interface{}:
		if _, ok := v["command"]; ok {
			if d, ok := v["description"].(string); ok {
				found = append(found, d)
			}
		}
		for _, inner := range v {
			found = append(found, stepDescriptions(inner)...)
		}
	case []interface{}:
		for _, inner := range v {
			found = append(found, stepDescriptions(inner)...)
		}
	}
	return found
}
