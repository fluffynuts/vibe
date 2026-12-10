package companion

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"vibe/internal/review"
)

// workspaceWith is a workspace folder holding files (name -> text), and a
// folder outside it with a secret.
func workspaceWith(t *testing.T, files map[string]string) (workspace, outside string) {
	t.Helper()
	base := t.TempDir()
	workspace, outside = filepath.Join(base, "work"), filepath.Join(base, "elsewhere")
	for _, dir := range []string{workspace, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		path := filepath.Join(workspace, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return workspace, outside
}

func refusedAs(t *testing.T, err error, kind string) {
	t.Helper()
	var refused fileRefused
	if !errors.As(err, &refused) || refused.Kind != kind {
		t.Errorf("err = %v, want a refusal of kind %q", err, kind)
	}
}

func TestAFileInTheWorkspaceIsRead(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"doc/plans/a.md": "# Plan\n"})
	got, err := readWorkspaceFile(ws, "doc/plans/a.md")
	if err != nil || got.Text != "# Plan\n" || got.Path != "doc/plans/a.md" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestAnAbsolutePathInTheWorkspaceIsTakenAsRelativeToIt(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	got, err := readWorkspaceFile(ws, filepath.Join(ws, "a.md"))
	if err != nil || got.Path != "a.md" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestADotSlashPathIsTheSameFile(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	if got, err := readWorkspaceFile(ws, "./sub/../a.md"); err != nil || got.Path != "a.md" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestPathsOutsideTheWorkspaceAreRefusedAsOutside(t *testing.T) {
	ws, outside := workspaceWith(t, nil)
	for _, asked := range []string{
		filepath.Join(outside, "secret.md"),
		"../elsewhere/secret.md",
		"doc/../../elsewhere/secret.md",
		"~/secret.md",
		"/etc/passwd",
	} {
		_, err := readWorkspaceFile(ws, asked)
		if asked == "/etc/passwd" && runtime.GOOS == "windows" {
			continue
		}
		refusedAs(t, err, "outside")
		if err != nil && strings.Contains(err.Error(), "secret") && !strings.Contains(err.Error(), asked) {
			t.Errorf("%s: the message says something other than the path asked for: %v", asked, err)
		}
	}
}

func TestASymlinkOutOfTheWorkspaceIsRefusedAsOutsideButOneWithinIsFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	ws, outside := workspaceWith(t, map[string]string{"real.md": "inside"})
	os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(ws, "leak.md"))
	os.Symlink(filepath.Join(outside), filepath.Join(ws, "leakdir"))
	os.Symlink("real.md", filepath.Join(ws, "alias.md"))
	_, err := readWorkspaceFile(ws, "leak.md")
	refusedAs(t, err, "outside")
	_, err = readWorkspaceFile(ws, "leakdir/secret.md")
	refusedAs(t, err, "outside")
	if got, err := readWorkspaceFile(ws, "alias.md"); err != nil || got.Text != "inside" {
		t.Errorf("a link within the workspace: %+v, %v", got, err)
	}
}

func TestAWorkspaceThatIsItselfALinkIsStillTheWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(ws, link)
	// Its real path: the folder a temp dir is in may itself be a link (macOS's /var).
	real, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := readWorkspaceFile(link, filepath.Join(real, "a.md")); err != nil || got.Path != "a.md" {
		t.Errorf("by its real path: %+v, %v", got, err)
	}
	if got, err := readWorkspaceFile(link, filepath.Join(link, "a.md")); err != nil || got.Path != "a.md" {
		t.Errorf("by the link: %+v, %v", got, err)
	}
}

func TestWhatIsNotThereOrNotAFileIsSaidSo(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"dir/a.md": "x"})
	_, err := readWorkspaceFile(ws, "nope.md")
	refusedAs(t, err, "missing")
	_, err = readWorkspaceFile(ws, "dir")
	refusedAs(t, err, "notFile")
	_, err = readWorkspaceFile(ws, "")
	refusedAs(t, err, "bad")
	_, err = readWorkspaceFile(ws, "a\x00b")
	refusedAs(t, err, "bad")
	_, err = readWorkspaceFile(ws, strings.Repeat("a/", 600))
	refusedAs(t, err, "bad")
}

func TestAFileTooBigOrNotTextIsRefused(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{
		"big.md":    strings.Repeat("a", maxViewedFile+1),
		"exact.md":  strings.Repeat("a", maxViewedFile),
		"bin.dat":   "a\x00b",
		"latin1.md": "caf\xe9",
	})
	_, err := readWorkspaceFile(ws, "big.md")
	refusedAs(t, err, "tooBig")
	if got, err := readWorkspaceFile(ws, "exact.md"); err != nil || len(got.Text) != maxViewedFile {
		t.Errorf("a file of exactly the most: %v", err)
	}
	_, err = readWorkspaceFile(ws, "bin.dat")
	refusedAs(t, err, "notText")
	_, err = readWorkspaceFile(ws, "latin1.md")
	refusedAs(t, err, "notText")
}

func viewServer(t *testing.T, ws string) *Server {
	s := newServer(&fakeSbx{})
	s.cfg.Workspace = ws
	return s
}

func TestTheFileCallNeedsTheTokenAndAWorkspace(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	if rec := do(t, viewServer(t, ws), req{path: "/api/workspace-file?path=a.md"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, newServer(&fakeSbx{}), req{path: "/api/workspace-file?path=a.md", headers: authed(nil)}); rec.Code != http.StatusNotFound {
		t.Errorf("no workspace: %d %s", rec.Code, rec.Body)
	}
}

func TestTheFileCallGivesTheTextAndSaysWhyNotOtherwise(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "hello"})
	s := viewServer(t, ws)
	rec := do(t, s, req{path: "/api/workspace-file?path=a.md", headers: authed(nil)})
	var ok struct{ Path, Text string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ok) != nil || ok.Text != "hello" || ok.Path != "a.md" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	for path, want := range map[string]struct {
		status int
		code   string
	}{"../x": {http.StatusForbidden, "outside"}, "nope": {http.StatusNotFound, "missing"}, "": {http.StatusBadRequest, "bad"}} {
		rec := do(t, s, req{path: "/api/workspace-file?path=" + path, headers: authed(nil)})
		var bad struct{ Error, Code string }
		json.Unmarshal(rec.Body.Bytes(), &bad)
		if rec.Code != want.status || bad.Code != want.code || bad.Error == "" {
			t.Errorf("%q: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestTheStateSaysWhetherFilesCanBeViewed(t *testing.T) {
	ws, _ := workspaceWith(t, nil)
	for _, c := range []struct {
		s    *Server
		want bool
	}{{viewServer(t, ws), true}, {newServer(&fakeSbx{}), false}} {
		rec := do(t, c.s, req{path: "/api/state", headers: authed(nil)})
		var st map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &st)
		if st["viewFiles"] != c.want {
			t.Errorf("viewFiles = %v, want %v", st["viewFiles"], c.want)
		}
	}
}

func TestWhichOfTheAskedPathsAreFilesToShowIsSaidWithoutTheirText(t *testing.T) {
	ws, outside := workspaceWith(t, map[string]string{"doc/a.md": "x", "bin.dat": "a\x00b", "dir/inner.md": "y"})
	got := viewableFiles(ws, []string{
		"doc/a.md", "./doc/a.md", "dir", "nope.md", "bin.dat", "safe.directory",
		filepath.Join(ws, "dir", "inner.md"), filepath.Join(outside, "secret.md"), "../elsewhere/secret.md", "~/x.md", "",
	})
	want := []string{"doc/a.md", "./doc/a.md", filepath.Join(ws, "dir", "inner.md")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAskingAboutManyPathsIsBounded(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	asked := make([]string, maxCheckedPaths+10)
	for i := range asked {
		asked[i] = "a.md"
	}
	if got := viewableFiles(ws, asked); len(got) != maxCheckedPaths {
		t.Errorf("%d answered, want only the first %d", len(got), maxCheckedPaths)
	}
}

func TestTheCheckCallNeedsTheTokenAndAWorkspaceAndAnswersForTheAskedPaths(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.md": "x"})
	if rec := do(t, viewServer(t, ws), req{path: "/api/workspace-files?path=a.md"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", rec.Code)
	}
	if rec := do(t, newServer(&fakeSbx{}), req{path: "/api/workspace-files?path=a.md", headers: authed(nil)}); rec.Code != http.StatusNotFound {
		t.Errorf("no workspace: %d", rec.Code)
	}
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-files?path=a.md&path=b.md&path=..%2Fx", headers: authed(nil)})
	var got struct{ Files []string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || strings.Join(got.Files, "|") != "a.md" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// colouring is a file's coloured lines, as the file call gives them.
type colouring struct {
	Language string
	Lines    [][]struct{ C, T string }
	Skipped  string
}

// colourOf is what the file call gives for path of the workspace: its coloured
// runs, if any.
func colourOf(t *testing.T, files map[string]string, path string) *colouring {
	t.Helper()
	ws, _ := workspaceWith(t, files)
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-file?path=" + path, headers: authed(nil)})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got struct {
		Text   string
		Colour *colouring `json:"colour"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got.Colour
}

func TestACodeFileIsGivenWithItsLinesColouredByItsLanguage(t *testing.T) {
	got := colourOf(t, map[string]string{"src/x.go": "package main\n\nfunc f() int {\n\treturn 1 // one\n}\n"}, "src/x.go")
	if got == nil || got.Language != "Go" || len(got.Lines) != 5 {
		t.Fatalf("got %+v", got)
	}
	first := got.Lines[0]
	if len(first) == 0 || first[0].T != "package" || !strings.HasPrefix(first[0].C, "k") {
		t.Errorf("the first line's first run: %+v", first)
	}
	var comment bool
	for _, run := range got.Lines[3] {
		comment = comment || (strings.HasPrefix(run.C, "c") && strings.Contains(run.T, "one"))
	}
	if !comment {
		t.Errorf("the comment isn't one: %+v", got.Lines[3])
	}
}

func TestColoursSpellTheLinesTheViewerShowsWhateverTheLineEndings(t *testing.T) {
	// The page shows text with CRLF as LF, and checks each line against its colours.
	got := colourOf(t, map[string]string{"x.go": "package main\r\n\r\nfunc f() {}\r\n"}, "x.go")
	if got == nil {
		t.Fatal("no colours")
	}
	want := []string{"package main", "", "func f() {}"}
	if len(got.Lines) != len(want) {
		t.Fatalf("%d lines: %+v", len(got.Lines), got.Lines)
	}
	for i, runs := range got.Lines {
		var line string
		for _, r := range runs {
			line += r.T
		}
		if line != want[i] {
			t.Errorf("line %d is %q, want %q", i, line, want[i])
		}
	}
}

func TestMarkdownAndPlainTextAreGivenWithNoColours(t *testing.T) {
	for _, name := range []string{"a.md", "b.markdown", "notes.txt", "LICENSE"} {
		if got := colourOf(t, map[string]string{name: "# Plan\n\nSome words, nothing more.\n"}, name); got != nil {
			t.Errorf("%s was coloured: %+v", name, got)
		}
	}
}

func TestACodeFileTooLongToColourSaysWhy(t *testing.T) {
	got := colourOf(t, map[string]string{"big.go": strings.Repeat("var x = 1\n", 10001)}, "big.go")
	if got == nil || len(got.Lines) != 0 || !strings.Contains(got.Skipped, "too long") {
		t.Errorf("got %+v", got)
	}
}

// A file named without its folder (an agent's "update-info.ts", beside "local-tasks/update-version.ts") is found in the
// workspace, when one file of its name is there alone, and said with its path, for the page to show it by; one of two, or one
// in an ignored folder, isn't guessed at. Names are asked on their own (see below).
func TestABareFileNameIsFoundWhenOnlyOneFileHasIt(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{
		".gitignore":                   "node_modules/\n",
		"local-tasks/update-info.ts":   "x",
		"src/app.ts":                   "a",
		"lib/app.ts":                   "b",
		"node_modules/m/only-there.ts": "ignored",
		"top.md":                       "at the top",
	})
	gitIn(t, ws, "init", "-q", "-b", "main")
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-files/named?name=update-info.ts&name=app.ts&name=only-there.ts&name=nowhere.ts", headers: authed(nil)})
	var got struct{ Found map[string]string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if want := map[string]string{"update-info.ts": "local-tasks/update-info.ts"}; !reflect.DeepEqual(got.Found, want) {
		t.Errorf("found %q, want %q", got.Found, want)
	}
}

// standInForFilesNamed counts the walks for names, answering each as answer says.
func standInForFilesNamed(t *testing.T, answer func(names []string) (map[string][]string, error)) *int {
	t.Helper()
	walks := new(int)
	was := filesNamedIn
	t.Cleanup(func() { filesNamedIn = was })
	filesNamedIn = func(_ context.Context, _ string, names []string) (map[string][]string, error) {
		*walks++
		return answer(names)
	}
	return walks
}

// Which paths are files is answered at once, never held up by a walk of the repository for names (review #183: a slow walk
// held every path's button past the page's wait).
func TestTheFilesAskedForAreAnsweredWithoutLookingForNames(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"top.md": "x"})
	walks := standInForFilesNamed(t, func([]string) (map[string][]string, error) { return nil, nil })
	rec := do(t, viewServer(t, ws), req{path: "/api/workspace-files?path=top.md&path=update-info.ts", headers: authed(nil)})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"top.md"`) || *walks != 0 {
		t.Fatalf("%d %s, %d walks", rec.Code, rec.Body, *walks)
	}
}

// A name's files are kept a little while: a page naming the same files again, message after message, doesn't walk the
// repository each time; after a while it is looked for again, for files made since.
func TestNamesAreKeptAWhileAfterTheyAreLookedFor(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"local-tasks/update-info.ts": "x"})
	walks := standInForFilesNamed(t, func(names []string) (map[string][]string, error) {
		return map[string][]string{"update-info.ts": {"local-tasks/update-info.ts"}}, nil
	})
	s := viewServer(t, ws)
	now := time.Now()
	s.clock = func() time.Time { return now }
	ask := func() string {
		return do(t, s, req{path: "/api/workspace-files/named?name=update-info.ts", headers: authed(nil)}).Body.String()
	}
	if got := ask(); !strings.Contains(got, "local-tasks/update-info.ts") {
		t.Fatalf("got %s", got)
	}
	ask()
	if *walks != 1 {
		t.Errorf("%d walks for one name asked twice at once", *walks)
	}
	now = now.Add(namesKeptFor + time.Second)
	ask()
	if *walks != 2 {
		t.Errorf("%d walks: a name kept past its while isn't looked for again", *walks)
	}
}

// A walk that fails is said in vibe's log: buttons that don't appear say nothing on the page.
func TestALookForNamesThatFailsIsLogged(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"top.md": "x"})
	standInForFilesNamed(t, func([]string) (map[string][]string, error) { return nil, errors.New("the helper died") })
	s := viewServer(t, ws)
	var logged []string
	s.cfg.Log = func(line string) { logged = append(logged, line) }
	do(t, s, req{path: "/api/workspace-files/named?name=update-info.ts", headers: authed(nil)})
	if !strings.Contains(strings.Join(logged, "\n"), "the helper died") {
		t.Errorf("logged %q", logged)
	}
}

// A workspace in no repository is answered "no file" for a while, with no helper started and nothing logged each time; once it
// becomes one (git init) and the while is past, its files are found (review #194).
func TestAWorkspaceInNoRepositoryIsKeptSoAWhileAndFoundOnceItIsOne(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"local-tasks/update-info.ts": "x"})
	repo := false
	walks := standInForFilesNamed(t, func(names []string) (map[string][]string, error) {
		if !repo {
			return nil, review.ErrNotRepository
		}
		return map[string][]string{"update-info.ts": {"local-tasks/update-info.ts"}}, nil
	})
	s := viewServer(t, ws)
	var logged []string
	s.cfg.Log = func(line string) { logged = append(logged, line) }
	now := time.Now()
	s.clock = func() time.Time { return now }
	ask := func(name string) string {
		return do(t, s, req{path: "/api/workspace-files/named?name=" + name, headers: authed(nil)}).Body.String()
	}
	ask("update-info.ts")
	ask("other.ts")
	if *walks != 1 || len(logged) != 0 {
		t.Errorf("%d walks, logged %q: want one walk for the workspace, nothing logged", *walks, logged)
	}
	repo = true
	now = now.Add(namesKeptFor + time.Second)
	if got := ask("update-info.ts"); !strings.Contains(got, "local-tasks/update-info.ts") {
		t.Errorf("after git init: %s", got)
	}
}

// A page that went away mid-look (its request cancelled) isn't a failure to log.
func TestALookForNamesEndedByThePageIsNotLogged(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"top.md": "x"})
	standInForFilesNamed(t, func([]string) (map[string][]string, error) {
		return nil, fmt.Errorf("reading the repository took too long, and was stopped: %w", context.Canceled)
	})
	s := viewServer(t, ws)
	var logged []string
	s.cfg.Log = func(line string) { logged = append(logged, line) }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.foundByName(ctx, []string{"update-info.ts"})
	if len(logged) != 0 {
		t.Errorf("logged %q", logged)
	}
}

// What names were found to be is dropped once past its while, so the server doesn't keep every name ever asked.
func TestNamesPastTheirWhileAreDropped(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"top.md": "x"})
	standInForFilesNamed(t, func(names []string) (map[string][]string, error) { return map[string][]string{}, nil })
	s := viewServer(t, ws)
	now := time.Now()
	s.clock = func() time.Time { return now }
	s.foundByName(context.Background(), []string{"a.ts"})
	now = now.Add(namesKeptFor + time.Second)
	s.foundByName(context.Background(), []string{"b.ts"})
	s.namesSeen.mu.Lock()
	defer s.namesSeen.mu.Unlock()
	if _, kept := s.namesSeen.at["a.ts"]; kept {
		t.Error("a name past its while is still kept")
	}
}

// Enough of each kind of image for its type to be told from its bytes, with the NULs an image has.
var imageBytes = map[string]string{
	"a.png":  "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
	"b.jpg":  "\xff\xd8\xff\xe0\x00\x10JFIF\x00",
	"c.jpeg": "\xff\xd8\xff\xe0\x00\x10JFIF\x00",
	"d.gif":  "GIF89a\x01\x00\x01\x00\x00",
	"e.webp": "RIFF\x1a\x00\x00\x00WEBPVP8 \x00",
}

var imageTypesOf = map[string]string{"a.png": "image/png", "b.jpg": "image/jpeg", "c.jpeg": "image/jpeg", "d.gif": "image/gif", "e.webp": "image/webp"}

func TestAnImageIsGivenAsItsBytesOfTheTypeItsNameSays(t *testing.T) {
	ws, _ := workspaceWith(t, imageBytes)
	for name, bytes := range imageBytes {
		got, err := readWorkspaceFile(ws, "./"+name)
		want := "data:" + imageTypesOf[name] + ";base64," + base64.StdEncoding.EncodeToString([]byte(bytes))
		if err != nil || got.Image != want || got.Text != "" || got.Path != name {
			t.Errorf("%s: got %+v, %v; want image %q", name, got, err, want)
		}
	}
}

// A file named as an image is shown as the image only when it is one; otherwise it is any other file: text is shown as text
// (the conversation names it, and the user can't tell it isn't an image), anything else is refused as not text.
func TestAFileWithAnImagesNameThatIsNotThatImageIsShownAsTextOrRefused(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{
		"text.png":     "just words",
		"gif.png":      imageBytes["d.gif"],
		"big.png":      imageBytes["a.png"] + strings.Repeat("\x00", maxViewedImage),
		"big-text.png": strings.Repeat("a", maxViewedFile+1),
		"picture.svg":  "<svg xmlns='http://www.w3.org/2000/svg'/>",
	})
	if got, err := readWorkspaceFile(ws, "text.png"); err != nil || got.Image != "" || got.Text != "just words" {
		t.Errorf("text.png: got %+v, %v; want its text", got, err)
	}
	_, err := readWorkspaceFile(ws, "gif.png")
	refusedAs(t, err, "notText")
	_, err = readWorkspaceFile(ws, "big.png")
	refusedAs(t, err, "tooBig")
	// Text keeps the text's limit, whatever it is named.
	_, err = readWorkspaceFile(ws, "big-text.png")
	refusedAs(t, err, "tooBig")
	// An SVG is text: the page draws it from that.
	if got, err := readWorkspaceFile(ws, "picture.svg"); err != nil || got.Image != "" || !strings.HasPrefix(got.Text, "<svg") {
		t.Errorf("svg: got %+v, %v", got, err)
	}
}

func TestImagesAndTextWithAnImagesNameAreFilesToShowButNotOtherFilesWithNULs(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{
		"a.png": imageBytes["a.png"], "fake.png": "a\x00b", "gif.png": imageBytes["d.gif"], "words.png": "words",
		"big.png": imageBytes["a.png"] + strings.Repeat("\x00", maxViewedImage), "large.png": imageBytes["a.png"] + strings.Repeat("\x00", maxViewedFile),
		"big-text.png": strings.Repeat("a", maxViewedFile+1),
	})
	got := viewableFiles(ws, []string{"a.png", "fake.png", "gif.png", "words.png", "big.png", "large.png", "big-text.png"})
	if want := []string{"a.png", "words.png", "large.png"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTheFileCallGivesAnImageAsAnImageAndTextWithAnImagesNameAsText(t *testing.T) {
	ws, _ := workspaceWith(t, map[string]string{"a.png": imageBytes["a.png"], "text.png": "words"})
	s := viewServer(t, ws)
	rec := do(t, s, req{path: "/api/workspace-file?path=a.png", headers: authed(nil)})
	var ok struct{ Path, Text, Image string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ok) != nil || !strings.HasPrefix(ok.Image, "data:image/png;base64,") || ok.Path != "a.png" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	rec = do(t, s, req{path: "/api/workspace-file?path=text.png", headers: authed(nil)})
	var text struct{ Path, Text, Image string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &text) != nil || text.Text != "words" || text.Image != "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// A picture is easily over the 1 MB text is held to (a screenshot of a large screen): pictures have their own, larger limit.
func TestAnImageOverTheTextLimitIsShownUpToItsOwn(t *testing.T) {
	large := imageBytes["a.png"] + strings.Repeat("\x00", maxViewedFile)
	ws, _ := workspaceWith(t, map[string]string{"large.png": large, "huge.png": imageBytes["a.png"] + strings.Repeat("\x00", maxViewedImage)})
	got, err := readWorkspaceFile(ws, "large.png")
	if err != nil || got.Image != "data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte(large)) {
		t.Errorf("large.png: %v", err)
	}
	_, err = readWorkspaceFile(ws, "huge.png")
	var refused fileRefused
	if !errors.As(err, &refused) || refused.Kind != "tooBig" || !strings.Contains(refused.Message, "10 MB") {
		t.Errorf("huge.png: %v, want it too big, saying the picture limit", err)
	}
}
