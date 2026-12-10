package companion

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"vibe/internal/review"
)

// maxViewedFile is the most of a file the page is given to show.
const maxViewedFile = 1 << 20

// maxViewedImage is the most of an image the page is given: a picture is easily past what text is held to (a screenshot
// of a large screen is several MB), and is sent as base64, a third larger again.
const maxViewedImage = 10 << 20

// maxEverShown is the most of a file the page is ever given, even when the user asks for all of it: past it, one click
// could freeze the browser's tab. A variable for tests.
var maxEverShown int64 = 100 << 20

// maxAskedPath is the longest path taken: a real one is far shorter.
const maxAskedPath = 500

// fileRefused is why a file can't be shown, in the user's terms. Kind is for
// the page to tell the cases apart: bad, outside, missing, notFile, tooBig
// (shown in part, or whole on asking), pastCeiling (not even then), notText.
// Size and Image say what a file too big is, for the page to offer what it
// can: PastCeiling, that a text file too big is shown only in part. HostPath
// is where a file of the workspace is on the user's machine, for them to open
// it some other way.
type fileRefused struct {
	Kind        string
	Message     string
	Size        int64
	Image       bool
	PastCeiling bool
	HostPath    string
}

func (f fileRefused) Error() string { return f.Message }

var refusalStatus = map[string]int{
	"bad": http.StatusBadRequest, "outside": http.StatusForbidden, "missing": http.StatusNotFound,
	"notFile": http.StatusUnprocessableEntity, "tooBig": http.StatusRequestEntityTooLarge, "notText": http.StatusUnsupportedMediaType,
	"pastCeiling": http.StatusRequestEntityTooLarge,
}

// sizeText is a size in bytes as a person reads it, as the page writes it (sizeText in app.js): 90 bytes, 312.4 KB, 4.2 MB.
func sizeText(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// outsideWhy is why a path outside the workspace isn't shown, whether or not anything is there: vibe never looks.
const outsideWhy = "outside the folder this sandbox works in: vibe never shows files from elsewhere, as the agent chooses these paths"

// imageTypes are the images the page shows, by their names' ends. An SVG isn't one: it is text, which the page draws.
var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

// imageType is the type of image path's name says it is, if it names one.
func imageType(path string) (string, bool) {
	t, ok := imageTypes[strings.ToLower(filepath.Ext(path))]
	return t, ok
}

// isImage is whether data starts as an image of type does: the page is given an image only as what it is, and a file
// named as one that isn't is any other file (text named .png is shown as the text it is).
func isImage(data []byte, typ string) bool {
	return http.DetectContentType(data) == typ
}

// workspaceFile is a file of the workspace, as the page is given it.
type workspaceFile struct {
	// Path is where it is, from the workspace, with forward slashes.
	Path string `json:"path"`
	Text string `json:"text"`
	// Image is an image's bytes, as a data: URL of its type (the page's policy lets it show images from no other place),
	// in place of Text.
	Image string `json:"image,omitempty"`
	// Part is which part of a file too big to show whole this is ("head", "tail"), or "all" when it was asked for whole;
	// Size is then the whole file's.
	Part string `json:"part,omitempty"`
	Size int64  `json:"size,omitempty"`
	// PastCeiling is that a part's file is past maxEverShown, so can't be asked for whole.
	PastCeiling bool `json:"pastCeiling,omitempty"`
	// FirstLine is which line of the file a part starts at, for its lines to be numbered as the file's are: 0 for the last
	// part of a file past maxEverShown, as counting the lines before it would be reading all of it.
	FirstLine int `json:"firstLine,omitempty"`
	// Colour is the text of a code file as coloured runs, a line at a time, as
	// the Review tab has them, or why it isn't (too long); nil for Markdown,
	// which the page draws as Markdown, and for text whose language isn't
	// known.
	Colour *review.Highlighted `json:"colour,omitempty"`
}

// coloured is file with its text coloured as its language says, where it
// has one. The page shows text with CRLF line ends as LF and checks each of
// its lines against the colours of it, so what is coloured is that text.
func coloured(file workspaceFile) workspaceFile {
	if ext := strings.ToLower(filepath.Ext(file.Path)); ext == ".md" || ext == ".markdown" {
		return file
	}
	if got := review.Highlight(file.Path, strings.ReplaceAll(file.Text, "\r\n", "\n")); len(got.Lines) > 0 || got.Skipped != "" {
		file.Colour = &got
	}
	return file
}

// openWorkspaceFile opens asked, a path as the agent wrote it (from the
// workspace, or whole), if it is a plain file in the workspace: the agent
// chooses the path, so nothing outside the workspace is opened, whether it's
// named by .. or by a link the agent made, and nothing but a plain file. A
// folder's own real path counts as it, as the agent may name that.
func openWorkspaceFile(workspace, asked string) (*os.File, string, error) {
	if asked == "" || len(asked) > maxAskedPath || strings.ContainsRune(asked, 0) {
		return nil, "", fileRefused{Kind: "bad", Message: "that isn't a path to a file"}
	}
	outside := fileRefused{Kind: "outside", Message: fmt.Sprintf("%s is outside the folder this sandbox works in, so vibe won't show it", asked)}
	if strings.HasPrefix(asked, "~") {
		return nil, "", outside
	}
	rel, ok := fromWorkspace(workspace, filepath.FromSlash(asked))
	if !ok {
		return nil, "", outside
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, "", fmt.Errorf("opening the workspace: %w", err)
	}
	defer root.Close()
	// Not blocking: a pipe a sandbox made would otherwise hold the open.
	flags := os.O_RDONLY
	if runtime.GOOS != "windows" {
		flags |= syscall.O_NONBLOCK
	}
	f, err := root.OpenFile(rel, flags, 0)
	switch {
	case err == nil:
	case os.IsNotExist(err):
		return nil, "", fileRefused{Kind: "missing", Message: fmt.Sprintf("there is no file %s in the workspace", asked)}
	case strings.Contains(err.Error(), "escapes from parent"):
		return nil, "", outside
	default:
		return nil, "", fileRefused{Kind: "notFile", Message: fmt.Sprintf("%s can't be opened: %v", asked, errors.Unwrap(err))}
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, "", fileRefused{Kind: "notFile", Message: fmt.Sprintf("%s isn't a file", asked)}
	}
	return f, rel, nil
}

// readWorkspaceFile reads asked if it is an image its name says it is, or a
// text file, in the workspace (see openWorkspaceFile), if it isn't too big to
// show whole.
func readWorkspaceFile(workspace, asked string) (workspaceFile, error) {
	return readWorkspacePart(workspace, asked, "")
}

// readWorkspacePart is readWorkspaceFile, or, for a file too big to show
// whole, the part asked for: "head" or "tail", its first or last
// maxViewedFile of text, cut at a line (or a character, for a line longer
// than that); "all", the whole file, up to maxEverShown.
func readWorkspacePart(workspace, asked, part string) (workspaceFile, error) {
	if part != "" && part != "head" && part != "tail" && part != "all" {
		return workspaceFile{}, fileRefused{Kind: "bad", Message: "a part is head, tail or all"}
	}
	f, rel, err := openWorkspaceFile(workspace, asked)
	if err != nil {
		return workspaceFile{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return workspaceFile{}, fmt.Errorf("reading %s: %w", asked, err)
	}
	size := info.Size()
	head := make([]byte, sniffed)
	n, _ := io.ReadFull(f, head)
	typ, named := imageType(rel)
	image := named && isImage(head[:n], typ)
	hostPath := filepath.Join(workspace, rel)
	tooBig := func(most int64, what string) error {
		if size > maxEverShown {
			if image {
				return fileRefused{Kind: "pastCeiling", Size: size, Image: true, HostPath: hostPath,
					Message: fmt.Sprintf("%s is %s, more than the %d MB vibe ever shows: open it in your own viewer", asked, sizeText(size), maxEverShown>>20)}
			}
			return fileRefused{Kind: "tooBig", Size: size, PastCeiling: true, HostPath: hostPath,
				Message: fmt.Sprintf("%s is %s, more than the %d MB vibe ever shows: only its first or last %d MB", asked, sizeText(size), maxEverShown>>20, maxViewedFile>>20)}
		}
		return fileRefused{Kind: "tooBig", Size: size, Image: image, HostPath: hostPath,
			Message: fmt.Sprintf("%s is %s, more than the %d MB of %s vibe shows at first", asked, sizeText(size), most>>20, what)}
	}
	if image && (part == "head" || part == "tail") {
		return workspaceFile{}, fileRefused{Kind: "bad", Message: "a picture is shown whole"}
	}
	var data []byte
	firstLine := 1
	switch {
	case part == "all":
		if size > maxEverShown {
			return workspaceFile{}, fileRefused{Kind: "pastCeiling", Size: size, Image: image, HostPath: hostPath,
				Message: fmt.Sprintf("%s is %s, more than the %d MB vibe ever shows: open it in your own editor", asked, sizeText(size), maxEverShown>>20)}
		}
		data, err = readSpan(f, 0, maxEverShown+1)
		if err == nil && int64(len(data)) > maxEverShown {
			return workspaceFile{}, fileRefused{Kind: "pastCeiling", Size: int64(len(data)), Image: image, HostPath: hostPath,
				Message: fmt.Sprintf("%s grew past the %d MB vibe ever shows: open it in your own editor", asked, maxEverShown>>20)}
		}
	case part == "head":
		data, err = readSpan(f, 0, maxViewedFile)
		if err == nil && size > int64(len(data)) {
			data = cutEnd(data)
		}
	case part == "tail":
		from := max(size-maxViewedFile, 0)
		data, err = readSpan(f, from, maxViewedFile)
		if err == nil && from > 0 {
			read := len(data)
			data = cutStart(data)
			firstLine = 0
			if size <= maxEverShown {
				var before int
				before, err = linesBefore(f, from+int64(read-len(data)))
				firstLine = before + 1
			}
		}
	case image:
		if size > maxViewedImage {
			return workspaceFile{}, tooBig(maxViewedImage, "a picture")
		}
		data, err = readSpan(f, 0, maxViewedImage+1)
		if err == nil && len(data) > maxViewedImage {
			return workspaceFile{}, tooBig(maxViewedImage, "a picture")
		}
	default:
		if size > maxViewedFile && strings.ContainsRune(string(head[:n]), 0) {
			break
		}
		if size > maxViewedFile {
			return workspaceFile{}, tooBig(maxViewedFile, "text")
		}
		data, err = readSpan(f, 0, maxViewedFile+1)
		if err == nil && len(data) > maxViewedFile {
			size = int64(len(data))
			return workspaceFile{}, tooBig(maxViewedFile, "text")
		}
	}
	if err != nil {
		return workspaceFile{}, fmt.Errorf("reading %s: %w", asked, err)
	}
	got := workspaceFile{Path: filepath.ToSlash(rel), Part: part}
	if part != "" {
		got.Size = size
		got.PastCeiling = size > maxEverShown
		if part != "all" {
			got.FirstLine = firstLine
		}
	}
	if image {
		got.Image = "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data)
		return got, nil
	}
	if data == nil || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return workspaceFile{}, fileRefused{Kind: "notText", Size: size, HostPath: hostPath, Message: fmt.Sprintf("%s doesn't look like a text file", asked)}
	}
	got.Text = string(data)
	return got, nil
}

// readSpan is up to most bytes of f from offset from.
func readSpan(f *os.File, from, most int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(io.NewSectionReader(f, from, most), most))
	if data == nil {
		data = []byte{}
	}
	return data, err
}

// linesBefore is how many lines of f end before offset end.
func linesBefore(f *os.File, end int64) (int, error) {
	count := 0
	buf := make([]byte, 256<<10)
	r := io.NewSectionReader(f, 0, end)
	for {
		n, err := r.Read(buf)
		count += bytes.Count(buf[:n], []byte{'\n'})
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

// cutEnd is the start of a file cut off by the end of data at its last line end, or, with none, its last whole character.
func cutEnd(data []byte) []byte {
	if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
		return data[:i+1]
	}
	for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
		if utf8.RuneStart(data[i]) {
			if utf8.FullRune(data[i:]) {
				return data
			}
			return data[:i]
		}
	}
	return data
}

// cutStart is the end of a file cut off by the start of data after its first line end, or, with none, at its first whole
// character.
func cutStart(data []byte) []byte {
	if i := bytes.IndexByte(data, '\n'); i >= 0 && i < len(data)-1 {
		return data[i+1:]
	}
	i := 0
	for i < len(data) && i < utf8.UTFMax && !utf8.RuneStart(data[i]) {
		i++
	}
	return data[i:]
}

// maxCheckedPaths is the most paths looked at in one ask.
const maxCheckedPaths = 50

// sniffed is how much of a file is looked at to tell whether it is text.
const sniffed = 8 << 10

// notShown is why a file the page asked about isn't shown whole, for it to say so on the path's button: tooBig (shown in
// part, or whole on asking: not past the ceiling), pastCeiling (a picture past it), notText, outside.
type notShown struct {
	Kind        string `json:"kind"`
	Message     string `json:"message"`
	Size        int64  `json:"size,omitempty"`
	Image       bool   `json:"image,omitempty"`
	PastCeiling bool   `json:"pastCeiling,omitempty"`
}

// lookAtFiles says which of asked (the first maxCheckedPaths) are files the
// page can show, and why of those it won't show whole: so every file there is
// a button that says what it is, and not every bit of code that reads like a
// path is one (a path with nothing behind it is neither). Only the start of
// each is looked at, so this is cheap: a file that turns out not to be text
// when read whole is still refused then. An image is one whose start is the
// image its name says. A path outside the workspace is said to be, never
// looked at.
func lookAtFiles(workspace string, asked []string) (files []string, why map[string]notShown) {
	if len(asked) > maxCheckedPaths {
		asked = asked[:maxCheckedPaths]
	}
	files, why = []string{}, map[string]notShown{}
	for _, path := range asked {
		f, rel, err := openWorkspaceFile(workspace, path)
		var refused fileRefused
		if errors.As(err, &refused) && refused.Kind == "outside" {
			why[path] = notShown{Kind: "outside", Message: outsideWhy}
			continue
		}
		if err != nil {
			continue
		}
		head := make([]byte, sniffed)
		n, _ := io.ReadFull(f, head)
		info, statErr := f.Stat()
		f.Close()
		if statErr != nil {
			continue
		}
		size := info.Size()
		typ, named := imageType(rel)
		image := named && isImage(head[:n], typ)
		switch {
		case image && size > maxEverShown:
			why[path] = notShown{Kind: "pastCeiling", Size: size, Image: true,
				Message: fmt.Sprintf("a picture of %s, more than the %d MB vibe ever shows", sizeText(size), maxEverShown>>20)}
		case image && size > maxViewedImage:
			why[path] = notShown{Kind: "tooBig", Size: size, Image: true,
				Message: fmt.Sprintf("a picture of %s, more than the %d MB vibe shows at first", sizeText(size), maxViewedImage>>20)}
		case image:
			files = append(files, path)
		case strings.ContainsRune(string(head[:n]), 0):
			why[path] = notShown{Kind: "notText", Size: size, Message: fmt.Sprintf("not text, nor a picture vibe shows (%s)", sizeText(size))}
		case size > maxEverShown:
			why[path] = notShown{Kind: "tooBig", Size: size, PastCeiling: true,
				Message: fmt.Sprintf("%s, more than the %d MB vibe ever shows: only its first or last %d MB", sizeText(size), maxEverShown>>20, maxViewedFile>>20)}
		case size > maxViewedFile:
			why[path] = notShown{Kind: "tooBig", Size: size,
				Message: fmt.Sprintf("%s, more than the %d MB of text vibe shows at first", sizeText(size), maxViewedFile>>20)}
		default:
			files = append(files, path)
		}
	}
	return files, why
}

// viewableFiles are those of asked that are files the page can show whole (see lookAtFiles).
func viewableFiles(workspace string, asked []string) []string {
	files, _ := lookAtFiles(workspace, asked)
	return files
}

// fromWorkspace is path from the workspace, if that is where it is: it is
// either already from there, or whole and under the workspace (by the name
// it has or its real one).
func fromWorkspace(workspace, path string) (string, bool) {
	if filepath.IsAbs(path) {
		roots := []string{workspace}
		if real, err := filepath.EvalSymlinks(workspace); err == nil {
			roots = append(roots, real)
		}
		for _, root := range roots {
			if rel, err := filepath.Rel(root, path); err == nil && stays(rel) {
				return rel, true
			}
		}
		return "", false
	}
	rel := filepath.Clean(path)
	return rel, stays(rel)
}

func stays(rel string) bool {
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

var fileFeature = feature{func(s *Server) bool { return s.cfg.Workspace != "" },
	"this sandbox has no folder to show files from", 1 << 10}

// workspaceFileHandler gives the text of a file of the workspace the page
// asks for, or says why it can't.
func (s *Server) workspaceFileHandler(w http.ResponseWriter, r *http.Request) {
	file, err := readWorkspacePart(s.cfg.Workspace, r.URL.Query().Get("path"), r.URL.Query().Get("part"))
	var refused fileRefused
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, coloured(file))
	case errors.As(err, &refused):
		body := map[string]interface{}{"error": refused.Message, "code": refused.Kind}
		if refused.Size > 0 {
			body["size"] = refused.Size
		}
		if refused.Image {
			body["image"] = true
		}
		if refused.PastCeiling {
			body["pastCeiling"] = true
		}
		if refused.HostPath != "" {
			body["hostPath"] = refused.HostPath
		}
		writeJSON(w, refusalStatus[refused.Kind], body)
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// workspaceFilesHandler says which of the paths asked for (path=, repeated)
// are files of the workspace the page can show, and why of those it won't
// show whole (see lookAtFiles).
func (s *Server) workspaceFilesHandler(w http.ResponseWriter, r *http.Request) {
	files, why := lookAtFiles(s.cfg.Workspace, r.URL.Query()["path"])
	writeJSON(w, http.StatusOK, map[string]interface{}{"files": files, "why": why})
}

// workspaceNamedHandler says (found) where each file named without its folder (name=, repeated) is, when the workspace has one
// file of that name. It is asked apart from which paths are files, as it walks the workspace.
func (s *Server) workspaceNamedHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"found": s.foundByName(r.Context(), r.URL.Query()["name"])})
}

// filesNamedIn is review.FilesNamed: a variable for tests.
var filesNamedIn = review.FilesNamed

// namesKeptFor is how long the files a name was found to have are kept: a page names the same files message after message,
// and each look is a walk of the workspace, while a file made since is found once it has passed.
const namesKeptFor = 10 * time.Second

// namesSeen is what names were found to be, and when; and when the workspace was last found to be in no repository.
type namesSeen struct {
	mu           sync.Mutex
	paths        map[string][]string
	at           map[string]time.Time
	notRepoSince time.Time
}

// foundByName is, for each name in asked with no folder that isn't a file at the workspace's top, the one file of that name
// the workspace has, which the page can show: an agent names the second of two files in one folder by its name alone
// ("update-info.ts", beside "local-tasks/update-version.ts"). A name two files have isn't guessed at, nor is one in what git
// ignores. What a name was found to be is kept for namesKeptFor, and so is a workspace being in no repository (which finds
// none, quietly, until it is in one: a git init is seen once the while is past). A look that fails is said in the log, unless
// it was the page going away.
func (s *Server) foundByName(ctx context.Context, asked []string) map[string]string {
	if len(asked) > maxCheckedPaths {
		asked = asked[:maxCheckedPaths]
	}
	workspace := s.cfg.Workspace
	there := map[string]bool{}
	for _, p := range viewableFiles(workspace, asked) {
		there[p] = true
	}
	var names []string
	for _, p := range asked {
		if !there[p] && p != "" && !strings.ContainsAny(p, `/\`) && p != "." && p != ".." {
			names = append(names, p)
		}
	}
	seen := &s.namesSeen
	seen.mu.Lock()
	if seen.paths == nil {
		seen.paths, seen.at = map[string][]string{}, map[string]time.Time{}
	}
	now := s.clock()
	notRepo := !seen.notRepoSince.IsZero() && now.Sub(seen.notRepoSince) <= namesKeptFor
	var missing []string
	for _, n := range names {
		if at, ok := seen.at[n]; !notRepo && (!ok || now.Sub(at) > namesKeptFor) {
			missing = append(missing, n)
		}
	}
	seen.mu.Unlock()
	if len(missing) > 0 {
		paths, err := filesNamedIn(ctx, workspace, missing)
		seen.mu.Lock()
		switch {
		case errors.Is(err, review.ErrNotRepository):
			seen.notRepoSince = now
		case err != nil:
			if s.cfg.Log != nil && ctx.Err() == nil && !errors.Is(err, context.Canceled) {
				s.cfg.Log("looking for files by name in " + workspace + " failed: " + err.Error())
			}
		default:
			seen.notRepoSince = time.Time{}
			for n, at := range seen.at {
				if now.Sub(at) > namesKeptFor {
					delete(seen.at, n)
					delete(seen.paths, n)
				}
			}
			for _, n := range missing {
				seen.paths[n], seen.at[n] = paths[n], now
			}
		}
		seen.mu.Unlock()
	}
	// Each name's one file, if it has one, is looked at once the lock is let go: that opens files.
	one := map[string]string{}
	seen.mu.Lock()
	if seen.notRepoSince.IsZero() {
		for _, n := range names {
			if ps := seen.paths[n]; len(ps) == 1 {
				one[n] = ps[0]
			}
		}
	}
	seen.mu.Unlock()
	found := map[string]string{}
	for n, p := range one {
		if len(viewableFiles(workspace, []string{p})) == 1 {
			found[n] = p
		}
	}
	return found
}
