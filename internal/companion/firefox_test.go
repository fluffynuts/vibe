package companion

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"vibe/internal/policy"
	"vibe/internal/review"
)

// TestThePageInFirefox runs uitest/firefox.test.js: the page in a real
// Firefox, for what jsdom can't show, served for a repository where a.txt's
// lines 20-22 are changed, and main.go's line 4. It needs Playwright's Firefox (make test-deps: npm ci, then npx
// playwright install firefox, in uitest): without it, it fails, saying so: skipping would pass it unseen.
// needFirefox fails, saying how to get it, when the browser tests can't run, and gives node's path.
func needFirefox(t *testing.T) string {
	t.Helper()
	need := func(why string) {
		t.Helper()
		t.Fatal(why + ": " + getTestDeps)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(nodeMissing("the real-Firefox"))
	}
	if _, err := exec.LookPath("git"); err != nil {
		need("git isn't installed")
	}
	if stale := staleDeps("uitest"); len(stale) > 0 {
		t.Fatal("the real-Firefox tests need the pinned dependencies, and these are not: " + strings.Join(stale, "; ") + ": " + getTestDeps)
	}
	check := exec.Command(node, "-e", `
let playwright
try { playwright = require('playwright') } catch (e) { console.error(e.message); process.exit(2) }
process.exit(require('fs').existsSync(playwright.firefox.executablePath()) ? 0 : 1)`)
	check.Dir = "uitest"
	out, err := check.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		need("Playwright's Firefox isn't installed")
	} else if err != nil {
		need("Playwright can't be loaded (it needs " + nodeRangeIn("uitest") + ", and npm ci in internal/companion/uitest): " + strings.TrimSpace(string(out)) + " " + err.Error())
	}
	return node
}

func TestThePageInFirefox(t *testing.T) {
	node := needFirefox(t)
	dir := t.TempDir()
	var lines []string
	for i := 1; i <= 60; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	write := func() { os.WriteFile(filepath.Join(dir, "a.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644) }
	write()
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc f() int {\n\treturn 1\n}\n"), 0o644)
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "start")
	for i := 19; i <= 21; i++ {
		lines[i] += " changed"
	}
	write()
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc f() int {\n\treturn 2\n}\n"), 0o644)
	store := review.NewStore(t.TempDir())
	if _, err := store.Do(review.Request{Op: "start"}, review.User); err != nil {
		t.Fatal(err)
	}

	url := servePage(t, dir, store)
	// A second page, on a port of its own, as another sandbox's is: the browser shares a host's cookies between its ports, and
	// only one tab of a page is let to stay open, so the theme chosen on one page reaching the other is told with two.
	otherURL := servePage(t, dir, store)

	cmd := exec.Command(node, "--test", "firefox.test.js")
	cmd.Dir = "uitest"
	cmd.Env = append(os.Environ(), "VIBE_PAGE_URL="+url, "VIBE_PAGE_URL_OTHER="+otherURL)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --test uitest/firefox.test.js failed: %v\n%s", err, out)
	}
}

// servePage serves the page for the repository in dir, whose review is kept in store, and gives its address.
func servePage(t *testing.T, dir string, store *review.Store) string {
	t.Helper()
	// A token shaped as vibe makes them: the page takes nothing else from
	// its address.
	pageToken := strings.Repeat("0123456789abcdef", 4)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: New(Config{Sandbox: "box", Token: pageToken, Port: port,
		Policy:     &policy.Client{Sandbox: "box", Run: (&fakeSbx{}).run},
		ReviewTab:  &ReviewTab{Workspace: dir, Store: store},
		StartAgent: (&fakeAgent{}).start,
		Choice:     (&choosing{model: "opus", options: claudeOptions}).config()}).Handler()}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	return fmt.Sprintf("http://localhost:%d/#%s", port, pageToken)
}

// TestTheCommentsPaneInFirefox runs uitest/commentspane.firefox.test.js: the comments pane's cards in a real Firefox,
// for their layout (a card's state is on a line of its own above a long path, and not squeezed beside it), and the bar's
// long note (cut on one line, not widening the tab), which jsdom can't show. The repository has a file with a long path, with a comment from the agent on it, so that its
// thread waits on the user's answer.
func TestTheCommentsPaneInFirefox(t *testing.T) {
	node := needFirefox(t)
	url := commentsPaneFixture(t)

	cmd := exec.Command(node, "--test", "commentspane.firefox.test.js")
	cmd.Dir = "uitest"
	cmd.Env = append(os.Environ(), "VIBE_PAGE_URL="+url)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --test uitest/commentspane.firefox.test.js failed: %v\n%s", err, out)
	}
}

// commentsPaneFixture serves the page for a repository with a long-pathed file the agent has commented on, and a short
// one the user has, and gives its address.
func commentsPaneFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	long := "Yumbi.Web/ApplicationCode/Helpers/Controls/HtmlHelperFormExtensions.cs"
	var lines []string
	for i := 1; i <= 2100; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(long)), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func() {
		os.WriteFile(filepath.Join(dir, long), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "short.txt"), []byte("a\nb\nc\nd\n"), 0o644)
	}
	write()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "start")
	for i := 2029; i <= 2031; i++ {
		lines[i] += " changed"
	}
	write()
	os.WriteFile(filepath.Join(dir, "short.txt"), []byte("a\nB\nc\nd\n"), 0o644)

	store := review.NewStore(t.TempDir())
	do := func(req review.Request, who string) {
		t.Helper()
		if _, err := store.Do(req, who); err != nil {
			t.Fatal(err)
		}
	}
	// A note far longer than the bar is wide: it is cut, not let widen the page (seen 2026-11-23).
	do(review.Request{Op: "start", Note: strings.Repeat("a note longer than any bar is wide, about what this review is of; ", 8)}, review.User)
	do(review.Request{Op: "comment", File: long, Line: 2030, EndLine: 2032, Body: "P2: Image form controls now resize through a blocking HTTP POST while the view renders, followed by EnsureSuccessStatusCode(). If the service is slow the whole page waits."}, review.Agent)
	do(review.Request{Op: "comment", File: "short.txt", Line: 2, Body: "a short one, nothing waiting on you"}, review.User)
	return servePage(t, dir, store)
}

// TestABigReviewInFirefox runs uitest/bigreview.firefox.test.js: a review of 200 changed files, which draws only the
// lines of the files near the screen (and of those with comments), in a real Firefox, where scrolling and layout are
// real. Three of the files have a comment from the agent.
func TestABigReviewInFirefox(t *testing.T) {
	node := needFirefox(t)
	url := bigReviewFixture(t)

	cmd := exec.Command(node, "--test", "bigreview.firefox.test.js")
	cmd.Dir = "uitest"
	cmd.Env = append(os.Environ(), "VIBE_PAGE_URL="+url)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --test uitest/bigreview.firefox.test.js failed: %v\n%s", err, out)
	}
}

// bigReviewFixture serves the page for a repository of 200 files of 40 lines, every tenth line of each changed, and the
// agent's comments on files 0, 100 and 109, and gives its address. 109 is in dir09, the last folder, about ten files from
// the end: the page can't scroll the last file's comment up to the bar, so it's no test of landing on one.
func bigReviewFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	const files = 200
	path := func(i int) string { return fmt.Sprintf("src/dir%02d/file%04d.go", i%10, i) }
	content := func(i int, changed bool) string {
		var lines []string
		for n := 1; n <= 40; n++ {
			l := fmt.Sprintf("line %d of file %d", n, i)
			if changed && n%10 == 0 {
				l += " changed"
			}
			lines = append(lines, l)
		}
		return strings.Join(lines, "\n") + "\n"
	}
	write := func(changed bool) {
		for i := 0; i < files; i++ {
			p := filepath.Join(dir, path(i))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content(i, changed)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(false)
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "start")
	write(true)
	store := review.NewStore(t.TempDir())
	if _, err := store.Do(review.Request{Op: "start"}, review.User); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 100, 109} {
		if _, err := store.Do(review.Request{Op: "comment", File: path(i), Line: 20, Body: fmt.Sprintf("P2: on file %d", i)}, review.Agent); err != nil {
			t.Fatal(err)
		}
	}
	return servePage(t, dir, store)
}

// TestANearCommentInFirefox runs uitest/nearcomment.firefox.test.js: going to a comment a little way down, past a file not
// drawn yet whose long lines wrap, which is drawn taller than its place was reckoned on the way. The repository has a.go
// (120 changed lines), long.txt (8 lines of 2,000 characters each), target.go, with the agent's comment on its first line, and
// z.go after it, so the page can scroll target.go up to the bar.
func TestANearCommentInFirefox(t *testing.T) {
	node := needFirefox(t)
	dir := t.TempDir()
	numbered := func(prefix string, n, width int) string {
		var lines []string
		for i := 1; i <= n; i++ {
			l := fmt.Sprintf("%s line %d ", prefix, i)
			lines = append(lines, l+strings.Repeat("wrap me ", max(0, width-len(l))/8))
		}
		return strings.Join(lines, "\n") + "\n"
	}
	write := func(prefix string) {
		for name, content := range map[string]string{
			"a.go":      numbered(prefix+" a", 120, 0),
			"long.txt":  numbered(prefix+" long", 8, 2000),
			"target.go": numbered(prefix+" target", 40, 0),
			"z.go":      numbered(prefix+" z", 200, 0),
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("old")
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "start")
	write("new")
	store := review.NewStore(t.TempDir())
	for _, req := range []review.Request{{Op: "start"}, {Op: "comment", File: "target.go", Line: 1, Body: "P2: near, past a file that wraps"}} {
		who := review.User
		if req.Op == "comment" {
			who = review.Agent
		}
		if _, err := store.Do(req, who); err != nil {
			t.Fatal(err)
		}
	}
	url := servePage(t, dir, store)

	cmd := exec.Command(node, "--test", "nearcomment.firefox.test.js")
	cmd.Dir = "uitest"
	cmd.Env = append(os.Environ(), "VIBE_PAGE_URL="+url)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --test uitest/nearcomment.firefox.test.js failed: %v\n%s", err, out)
	}
}
