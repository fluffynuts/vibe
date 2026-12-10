package companion

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// The page draws every file that is there as a button, and says why of the ones vibe won't show whole: so asking about paths
// says, for each that isn't shown, what it is and why.
func TestPathsNotShownWholeSayWhy(t *testing.T) {
	ws, outside := workspaceWith(t, map[string]string{
		"a.md":       "x",
		"big.log":    strings.Repeat("line\n", maxViewedFile/5+1),
		"huge.png":   imageBytes["a.png"] + strings.Repeat("\x00", maxViewedImage),
		"app.zip":    "PK\x03\x04\x00\x00",
		"latin1.txt": "caf\xe9",
	})
	files, why := lookAtFiles(ws, []string{"a.md", "big.log", "huge.png", "app.zip", "nope.md", "../elsewhere/secret.md",
		filepath.Join(outside, "secret.md"), "~/.gitconfig", "latin1.txt"})
	if want := []string{"a.md", "latin1.txt"}; !reflect.DeepEqual(files, want) {
		t.Errorf("files %q, want %q", files, want)
	}
	for path, want := range map[string]notShown{
		"big.log":                           {Kind: "tooBig", Size: int64(len(strings.Repeat("line\n", maxViewedFile/5+1)))},
		"huge.png":                          {Kind: "tooBig", Size: int64(len(imageBytes["a.png"]) + maxViewedImage), Image: true},
		"app.zip":                           {Kind: "notText", Size: 6},
		"../elsewhere/secret.md":            {Kind: "outside"},
		filepath.Join(outside, "secret.md"): {Kind: "outside"},
		"~/.gitconfig":                      {Kind: "outside"},
	} {
		got, ok := why[path]
		if !ok || got.Kind != want.Kind || got.Size != want.Size || got.Image != want.Image || got.Message == "" {
			t.Errorf("%s: %+v, want %+v with a message", path, got, want)
		}
	}
	if _, said := why["nope.md"]; said {
		t.Error("a path with no file behind it is said: most such aren't paths at all")
	}
	if len(why) != 6 {
		t.Errorf("why %v", why)
	}
}

// Whether a file outside the workspace is there is itself a look outside: a path that leaves it is outside, there or not.
func TestAPathOutsideIsSaidToBeWithoutLookingWhetherItIsThere(t *testing.T) {
	ws, _ := workspaceWith(t, nil)
	_, why := lookAtFiles(ws, []string{"../not-there.md", "/no/such/file.md"})
	for _, p := range []string{"../not-there.md", "/no/such/file.md"} {
		if why[p].Kind != "outside" || strings.Contains(why[p].Message, "no such") {
			t.Errorf("%s: %+v", p, why[p])
		}
	}
}

func TestALinkOutOfTheWorkspaceIsSaidToBeOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need privileges on Windows")
	}
	ws, outside := workspaceWith(t, nil)
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(ws, "link.md")); err != nil {
		t.Fatal(err)
	}
	_, why := lookAtFiles(ws, []string{"link.md"})
	if why["link.md"].Kind != "outside" {
		t.Errorf("%+v", why["link.md"])
	}
}

func TestTheCheckCallSaysWhyOfThoseNotShownWhole(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x", "app.zip": "PK\x03\x04\x00"})
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-files?path=a.md&path=app.zip&path=..%2Fx.md", headers: authed(nil)})
	var got struct {
		Files []string
		Why   map[string]struct {
			Kind, Message string
			Size          int64
		}
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || strings.Join(got.Files, "|") != "a.md" ||
		got.Why["app.zip"].Kind != "notText" || got.Why["../x.md"].Kind != "outside" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// A text file too big to show whole can be shown in part: its first or last 1 MB, cut at a line, so no line is shown half.
func TestATextFileTooBigIsShownInPartCutAtLines(t *testing.T) {
	// 13-byte lines that don't divide 1 MB, so a part's edge falls inside a line.
	line := "0123456789ab\n"
	text := strings.Repeat(line, maxViewedFile/len(line)*3)
	ws, _ := workspaceWith(t, map[string]string{"big.log": "first\n" + text + "last\n"})
	head, err := readWorkspacePart(ws, "big.log", "head")
	if err != nil || !strings.HasPrefix(head.Text, "first\n") || !strings.HasSuffix(head.Text, "\n") || len(head.Text) > maxViewedFile ||
		len(head.Text) < maxViewedFile-len(line) || head.Part != "head" || head.Size != int64(len(text)+len("first\nlast\n")) {
		t.Errorf("head: %d bytes, part %q, size %d, %v", len(head.Text), head.Part, head.Size, err)
	}
	tail, err := readWorkspacePart(ws, "big.log", "tail")
	if err != nil || !strings.HasSuffix(tail.Text, "last\n") || !strings.HasPrefix(tail.Text, line) || len(tail.Text) > maxViewedFile ||
		tail.Part != "tail" {
		t.Errorf("tail: %d bytes starting %q, part %q, %v", len(tail.Text), tail.Text[:20], tail.Part, err)
	}
	all, err := readWorkspacePart(ws, "big.log", "all")
	if err != nil || all.Text != "first\n"+text+"last\n" || all.Part != "all" {
		t.Errorf("all: %d bytes, %v", len(all.Text), err)
	}
}

// A file with no line ends in its part (one long line) is cut at a character, never inside one.
func TestAPartWithNoLineEndIsCutAtACharacter(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"one.txt": strings.Repeat("é", maxViewedFile)})
	for _, part := range []string{"head", "tail"} {
		got, err := readWorkspacePart(ws, "one.txt", part)
		if err != nil || len(got.Text) > maxViewedFile || len(got.Text) < maxViewedFile-2 || strings.Trim(got.Text, "é") != "" {
			t.Errorf("%s: %d bytes, %v", part, len(got.Text), err)
		}
	}
}

// Shown whole on asking, but never past the ceiling: one click mustn't freeze the browser's tab.
func TestAllOfAFileIsShownUpToTheCeiling(t *testing.T) {
	old := maxEverShown
	maxEverShown = 3 << 20
	t.Cleanup(func() { maxEverShown = old })
	ws, _ := workspaceWith(t, map[string]string{
		"two.log":  strings.Repeat("a\n", 1<<20),
		"four.log": strings.Repeat("a\n", 2<<20),
		"big.png":  imageBytes["a.png"] + strings.Repeat("\x00", 2<<20),
		"huge.png": imageBytes["a.png"] + strings.Repeat("\x00", 4<<20),
	})
	if got, err := readWorkspacePart(ws, "two.log", "all"); err != nil || len(got.Text) != 2<<20 {
		t.Errorf("two.log: %v", err)
	}
	if got, err := readWorkspacePart(ws, "big.png", "all"); err != nil || got.Image == "" {
		t.Errorf("big.png: %v", err)
	}
	for _, p := range []string{"four.log", "huge.png"} {
		_, err := readWorkspacePart(ws, p, "all")
		var refused fileRefused
		if !errors.As(err, &refused) || refused.Kind != "pastCeiling" || !strings.Contains(refused.Message, "3 MB") {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestAPartOfANonTextFileIsStillRefused(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"app.zip": "PK\x03\x04" + strings.Repeat("\x00", maxViewedFile)})
	for _, part := range []string{"head", "tail", "all"} {
		_, err := readWorkspacePart(ws, "app.zip", part)
		refusedAs(t, err, "notText")
	}
}

func TestTheFileCallTakesAPartAndSaysTheSizeOfWhatIsTooBig(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"big.log": strings.Repeat("line\n", maxViewedFile/5+1)})
	s := viewServer(t, ws)
	rec := do(t, s, req{path: "/api/workspace-file?path=big.log", headers: authed(nil)})
	var bad struct {
		Code  string
		Size  int64
		Image bool
	}
	if json.Unmarshal(rec.Body.Bytes(), &bad); rec.Code != http.StatusRequestEntityTooLarge || bad.Code != "tooBig" || bad.Size != int64(5*(maxViewedFile/5+1)) || bad.Image {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	rec = do(t, s, req{path: "/api/workspace-file?path=big.log&part=tail", headers: authed(nil)})
	var tail struct {
		Text, Part string
		Size       int64
	}
	if json.Unmarshal(rec.Body.Bytes(), &tail); rec.Code != http.StatusOK || tail.Part != "tail" || !strings.HasSuffix(tail.Text, "line\n") {
		t.Errorf("%d %.200s", rec.Code, rec.Body)
	}
	if rec := do(t, s, req{path: "/api/workspace-file?path=big.log&part=middle", headers: authed(nil)}); rec.Code != http.StatusBadRequest {
		t.Errorf("a part that isn't one: %d", rec.Code)
	}
}

// A text file past the ceiling can't be shown whole even on asking, so it says so, from the first: its parts are all it offers.
func TestATextFilePastTheCeilingSaysItIsShownOnlyInPart(t *testing.T) {
	old := maxEverShown
	maxEverShown = 3 << 20
	t.Cleanup(func() { maxEverShown = old })
	ws, _ := workspaceWith(t, map[string]string{
		"two.log":  strings.Repeat("a\n", 1<<20),
		"four.log": strings.Repeat("a\n", 2<<20),
		"huge.png": imageBytes["a.png"] + strings.Repeat("\x00", maxViewedImage),
	})
	_, why := lookAtFiles(ws, []string{"two.log", "four.log", "huge.png"})
	if why["two.log"].PastCeiling || !strings.Contains(why["two.log"].Message, "1 MB") {
		t.Errorf("two.log: %+v", why["two.log"])
	}
	if got := why["four.log"]; got.Kind != "tooBig" || !got.PastCeiling || !strings.Contains(got.Message, "3 MB") {
		t.Errorf("four.log: %+v", got)
	}
	if got := why["huge.png"]; got.Kind != "pastCeiling" || !strings.Contains(got.Message, "3 MB") {
		t.Errorf("huge.png: %+v", got)
	}
	_, err := readWorkspacePart(ws, "four.log", "")
	var refused fileRefused
	if !errors.As(err, &refused) || refused.Kind != "tooBig" || !refused.PastCeiling || !strings.Contains(refused.Message, "3 MB") {
		t.Errorf("four.log: %v", err)
	}
	if got, err := readWorkspacePart(ws, "four.log", "head"); err != nil || !got.PastCeiling {
		t.Errorf("four.log's head: past the ceiling %v, %v", got.PastCeiling, err)
	}
	if got, err := readWorkspacePart(ws, "two.log", "head"); err != nil || got.PastCeiling {
		t.Errorf("two.log's head: past the ceiling %v, %v", got.PastCeiling, err)
	}
	_, err = readWorkspacePart(ws, "huge.png", "")
	if !errors.As(err, &refused) || refused.Kind != "pastCeiling" {
		t.Errorf("huge.png: %v", err)
	}
}

// A file vibe won't show is for the user to open some other way, on their machine: its path there, not the sandbox's.
func TestAFileNotShownSaysWhereItIsOnTheHost(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{
		"logs/big.log": strings.Repeat("line\n", maxViewedFile/5+1),
		"app.zip":      "PK\x03\x04\x00\x00",
	})
	for asked, want := range map[string]string{"logs/big.log": filepath.Join(ws, "logs", "big.log"), "app.zip": filepath.Join(ws, "app.zip")} {
		_, err := readWorkspacePart(ws, asked, "")
		var refused fileRefused
		if !errors.As(err, &refused) || refused.HostPath != want {
			t.Errorf("%s: %+v, want the path %s", asked, refused, want)
		}
	}
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-file?path=logs%2Fbig.log", headers: authed(nil)})
	var bad struct{ HostPath string }
	if json.Unmarshal(rec.Body.Bytes(), &bad); bad.HostPath != filepath.Join(ws, "logs", "big.log") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// The last 1 MB is numbered as the file's lines are, so a line's number is its number in the file: the lines before it are
// counted, up to the ceiling. Past it, counting them is reading the whole file, so its lines aren't numbered (FirstLine 0).
func TestTheLastPartSaysWhichLineOfTheFileItStartsAt(t *testing.T) {
	old := maxEverShown
	maxEverShown = 3 << 20
	t.Cleanup(func() { maxEverShown = old })
	line := "0123456789ab\n"
	lines := 2 * maxViewedFile / len(line)
	ws, _ := workspaceWith(t, map[string]string{
		"two.log":  strings.Repeat(line, lines),
		"four.log": strings.Repeat(line, 2*(3<<20)/len(line)),
		"one.txt":  strings.Repeat("é", maxViewedFile),
	})
	tail, err := readWorkspacePart(ws, "two.log", "tail")
	if want := lines - strings.Count(tail.Text, "\n") + 1; err != nil || tail.FirstLine != want {
		t.Errorf("two.log: first line %d, want %d (%v)", tail.FirstLine, want, err)
	}
	if head, err := readWorkspacePart(ws, "two.log", "head"); err != nil || head.FirstLine != 1 {
		t.Errorf("two.log's head: first line %d (%v)", head.FirstLine, err)
	}
	if tail, err := readWorkspacePart(ws, "four.log", "tail"); err != nil || tail.FirstLine != 0 {
		t.Errorf("four.log, past the ceiling: first line %d, want none (%v)", tail.FirstLine, err)
	}
	if tail, err := readWorkspacePart(ws, "one.txt", "tail"); err != nil || tail.FirstLine != 1 {
		t.Errorf("one.txt, one long line cut: first line %d, want 1 (%v)", tail.FirstLine, err)
	}
}
