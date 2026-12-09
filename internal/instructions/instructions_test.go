package instructions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, path string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func TestEnsureFileCreatesAnEmptyOneAndLeavesAnExistingOneAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deeper", File)
	if created, err := EnsureFile(path); err != nil || !created {
		t.Fatalf("first: created %v, %v", created, err)
	}
	if got, ok := read(t, path); !ok || got != "" {
		t.Errorf("created %q, %v", got, ok)
	}
	os.WriteFile(path, []byte("mine"), 0o644)
	if created, err := EnsureFile(path); err != nil || created {
		t.Errorf("again: created %v, %v", created, err)
	}
	if got, _ := read(t, path); got != "mine" {
		t.Errorf("an existing file became %q", got)
	}
}

func TestAGuidedProfilesKitTextMovesOutOfTheWayOnce(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte("## Dashboard\nuse it"), 0o644)
	moved, err := MigrateProfile(dir, true)
	if err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if got, _ := read(t, filepath.Join(dir, KitFile)); got != "## Dashboard\nuse it" {
		t.Errorf("kit file = %q", got)
	}
	if got, ok := read(t, filepath.Join(dir, File)); !ok || got != "" {
		t.Errorf("the user's file = %q, %v; want a blank one", got, ok)
	}

	// Once moved, the user's own words are never taken for the kits'.
	os.WriteFile(filepath.Join(dir, File), []byte("mine"), 0o644)
	if moved, err := MigrateProfile(dir, true); err != nil || moved {
		t.Errorf("again: moved %v, %v", moved, err)
	}
	if got, _ := read(t, filepath.Join(dir, File)); got != "mine" {
		t.Errorf("the user's file became %q", got)
	}
}

func TestAHandMadeProfilesInstructionsAreItsAuthors(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte("written by hand"), 0o644)
	if moved, err := MigrateProfile(dir, false); err != nil || moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if got, _ := read(t, filepath.Join(dir, File)); got != "written by hand" {
		t.Errorf("file = %q", got)
	}
	if _, ok := read(t, filepath.Join(dir, KitFile)); ok {
		t.Error("a kit file was made")
	}
}

func TestAProfileWithNoInstructionsGetsABlankFile(t *testing.T) {
	for _, guided := range []bool{true, false} {
		dir := t.TempDir()
		if moved, err := MigrateProfile(dir, guided); err != nil || moved {
			t.Errorf("guided %v: moved %v, %v", guided, moved, err)
		}
		if got, ok := read(t, filepath.Join(dir, File)); !ok || got != "" {
			t.Errorf("guided %v: file = %q, %v", guided, got, ok)
		}
	}
}

func TestMergeIsUniversalThenProjectAndLeavesOutWhatIsBlank(t *testing.T) {
	both := Merge("Use British spelling.\r\n", "  This project uses Go.\n\n")
	want := "Universal instructions\n----------------------\n\nUse British spelling.\n\n" +
		"Project-specific instructions\n-----------------------------\n\nThis project uses Go.\n"
	if both != want {
		t.Errorf("both:\n%q\nwant\n%q", both, want)
	}
	if got := Merge(" \n", "Go."); strings.Contains(got, "Universal") || !strings.Contains(got, "Go.") {
		t.Errorf("blank universal: %q", got)
	}
	if got := Merge("British.", ""); strings.Contains(got, "Project-specific") {
		t.Errorf("blank project: %q", got)
	}
	if got := Merge("\r\n", " "); got != "" {
		t.Errorf("both blank: %q", got)
	}
}

func TestVibesBlockIsAddedReplacedAndRemovedLeavingTheRestAlone(t *testing.T) {
	theirs := "# Memory\n\n- the user likes tabs\n"
	added := WithBlock(theirs, "@/home/agent/.claude/vibe-instructions.md")
	if !strings.HasPrefix(added, theirs) || !strings.Contains(added, BeginMarker+"\n@/home/agent/.claude/vibe-instructions.md\n"+EndMarker) {
		t.Fatalf("added:\n%s", added)
	}
	// Claude adds a memory after vibe's part; vibe's part changes.
	later := added + "\n- remember: run make check\n"
	replaced := WithBlock(later, "inline text")
	for _, want := range []string{"# Memory", "- the user likes tabs", "- remember: run make check", BeginMarker + "\ninline text\n" + EndMarker} {
		if !strings.Contains(replaced, want) {
			t.Errorf("replaced is missing %q:\n%s", want, replaced)
		}
	}
	if strings.Count(replaced, BeginMarker) != 1 || strings.Contains(replaced, "vibe-instructions.md") {
		t.Errorf("the old part wasn't replaced:\n%s", replaced)
	}
	removed := WithBlock(replaced, "")
	if strings.Contains(removed, BeginMarker) || strings.Contains(removed, "inline text") {
		t.Errorf("removed:\n%s", removed)
	}
	if !strings.Contains(removed, "- the user likes tabs") || !strings.Contains(removed, "- remember: run make check") {
		t.Errorf("removing vibe's part took the rest with it:\n%s", removed)
	}
	if got := WithBlock("", ""); got != "" {
		t.Errorf("nothing, nothing: %q", got)
	}
	if got := WithBlock(WithBlock("", "x"), ""); got != "" {
		t.Errorf("a file that was only vibe's part, emptied: %q", got)
	}
}

func TestAgentsThatImportGetOneLineTheOthersTheText(t *testing.T) {
	if got := Agents["claude"].Block("/home/agent", "text"); got != "@/home/agent/.claude/vibe-instructions.md" {
		t.Errorf("claude: %q", got)
	}
	if got := Agents["codex"].Block("/home/agent", "text"); got != "text" {
		t.Errorf("codex: %q", got)
	}
	if got := Agents["claude"].Block("/home/agent", " \n"); got != "" {
		t.Errorf("nothing to give: %q", got)
	}
}

func TestOptimisePromptGivesTheOtherFileAsContextOnly(t *testing.T) {
	p := OptimisePrompt(false, "Use Go.\nUse British spelling.", "Use British spelling.")
	for _, want := range []string{"universal instructions, below, already say", "For context only", "Use British spelling.", "The file to rewrite:\n<document>\nUse Go."} {
		if !strings.Contains(p, want) {
			t.Errorf("project prompt lacks %q:\n%s", want, p)
		}
	}
	if u := OptimisePrompt(true, "Be brief.", ""); strings.Contains(u, "For context only") || !strings.Contains(u, "keep it general") {
		t.Errorf("universal prompt with no project file:\n%s", u)
	}
}

func TestOnlyOneTaggedDocumentIsTakenFromTheReply(t *testing.T) {
	doc, err := ExtractDocument("Sure! Here it is:\r\n<document>\n# Rules\n\n```sh\nmake check\n```\n</document>\nHope that helps.")
	if err != nil || doc != "# Rules\n\n```sh\nmake check\n```\n" {
		t.Errorf("doc %q, %v", doc, err)
	}
	for _, bad := range []string{"no tags at all", "<document>a</document> <document>b</document>", "</document>backwards<document>", "<document>  </document>"} {
		if _, err := ExtractDocument(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestAgentsWithTheCopyableBlocksFeatureAreToldItsRuleUpFront(t *testing.T) {
	kit := "## " + CopyableBlocksHeading + "\n\nPut it in one block.\n"
	got := WithCopyableBlocksRule("Universal instructions\n---\n\nBe kind.\n", kit)
	for _, want := range []string{"Be kind.", CopyableBlocksHeading, "one fenced code block", "`markdown`", "four backticks"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	// The user's own instructions are last, so that where they differ from vibe's, theirs are the later word.
	if rule, mine := strings.Index(got, "four backticks"), strings.Index(got, "Be kind."); rule < 0 || mine < rule {
		t.Errorf("the rule isn't ahead of the user's instructions:\n%s", got)
	}
	if only := WithCopyableBlocksRule("", kit); !strings.Contains(only, "four backticks") {
		t.Errorf("with nothing of the user's, the rule is still wanted: %q", only)
	}
	for what, kit := range map[string]string{"no kit text": "", "kit text without it": "## Reviewing\n\nUse vibe-review.\n"} {
		if got := WithCopyableBlocksRule("Be kind.", kit); got != "Be kind." {
			t.Errorf("%s: the text changed to %q", what, got)
		}
	}
}

func TestAgentsWithTheBackgroundWorkFeatureAreToldItsRuleUpFront(t *testing.T) {
	kit := "## " + BackgroundWorkHeading + "\n\nFinish it in the turn.\n"
	got := WithBackgroundWorkRule("Universal instructions\n---\n\nBe kind.\n", kit)
	for _, want := range []string{"Be kind.", BackgroundWorkHeading, "keeps running when they send the next one", "called back", "setsid", "did not finish"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if rule, mine := strings.Index(got, "setsid"), strings.Index(got, "Be kind."); rule < 0 || mine < rule {
		t.Errorf("the rule isn't ahead of the user's instructions:\n%s", got)
	}
	if only := WithBackgroundWorkRule("", kit); !strings.Contains(only, "setsid") {
		t.Errorf("with nothing of the user's, the rule is still wanted: %q", only)
	}
	for what, kit := range map[string]string{"no kit text": "", "kit text without it": "## Reviewing\n\nUse vibe-review.\n"} {
		if got := WithBackgroundWorkRule("Be kind.", kit); got != "Be kind." {
			t.Errorf("%s: the text changed to %q", what, got)
		}
	}
}

func TestAgentsWithTheAptToolsFeatureAreToldItsRuleUpFront(t *testing.T) {
	kit := "## " + AptToolsHeading + "\n\nInstall from apt.\n"
	const mine = "~/.vibe/profiles/web/agent-instructions.md"
	got := WithAptToolsRule("Universal instructions\n---\n\nBe kind.\n", kit, mine)
	for _, want := range []string{"Be kind.", AptToolsHeading, "without stopping to ask", "apt-get install", "configured", "rebuilt", "(" + mine + ")"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if rule, mine := strings.Index(got, "apt-get install"), strings.Index(got, "Be kind."); rule < 0 || mine < rule {
		t.Errorf("the rule isn't ahead of the user's instructions:\n%s", got)
	}
	if only := WithAptToolsRule("", kit, mine); !strings.Contains(only, "apt-get install") {
		t.Errorf("with nothing of the user's, the rule is still wanted: %q", only)
	}
	for what, kit := range map[string]string{"no kit text": "", "kit text without it": "## Reviewing\n\nUse vibe-review.\n"} {
		if got := WithAptToolsRule("Be kind.", kit, mine); got != "Be kind." {
			t.Errorf("%s: the text changed to %q", what, got)
		}
	}
}

func TestAgentsWithReviewsAreToldToWritePullRequestsAsPRN(t *testing.T) {
	kit := "## Text for the user to copy\n\nOne block.\n\n" + ReviewsHeading + "\n\nUse vibe-review.\n"
	got := WithPullRequestRule("Universal instructions\n---\n\nBe kind.\n", kit)
	for _, want := range []string{"Be kind.", `"PR #`, "Review comment", `"issue #`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if rule, mine := strings.Index(got, `"PR #`), strings.Index(got, "Be kind."); rule < 0 || mine < rule {
		t.Errorf("the rule isn't ahead of the user's instructions:\n%s", got)
	}
	for what, kit := range map[string]string{"no kit text": "", "kit text without reviews": "## Reviewing things\n\nLook.\n", "a later heading": "## Reviews of films\n"} {
		if got := WithPullRequestRule("Be kind.", kit); got != "Be kind." {
			t.Errorf("%s: the text changed to %q", what, got)
		}
	}
}

// The page makes a path from the workspace's top (the folder the agent works in) a button that shows the file: an agent with
// reviews (a page) is told to name files so, in full each time, even the second of two in one folder (agents wrote "a/b.ts and
// c.ts"). Not from the repository's top: in a workspace below it, such a path is no button (review #195).
func TestAgentsWithReviewsAreToldToNameFilesByTheirWholePath(t *testing.T) {
	kit := "## Other\n\nThings.\n\n" + ReviewsHeading + "\n\nUse vibe-review.\n"
	got := WithFilePathRule("Be kind.", kit)
	for _, want := range []string{"Be kind.", "path from the top of the folder you work in", "in full", "same folder"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "repository's top") {
		t.Errorf("says the repository's top, which the page doesn't resolve paths from:\n%s", got)
	}
	if rule, mine := strings.Index(got, "in full"), strings.Index(got, "Be kind."); rule < 0 || mine < rule {
		t.Errorf("the rule isn't ahead of the user's instructions:\n%s", got)
	}
	if got := WithFilePathRule("Be kind.", "## Other\n\nThings.\n"); got != "Be kind." {
		t.Errorf("without reviews: %q", got)
	}
}
