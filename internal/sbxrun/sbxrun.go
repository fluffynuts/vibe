// Package sbxrun wraps the external `sbx` (Docker Sandboxes) CLI.
package sbxrun

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"

	"vibe/internal/proc"
	"vibe/internal/sbxfind"
)

// Available reports whether there's an sbx to run: on PATH, or where it's
// installed. It's looked for, not run: every vibe asks first thing, and one
// that's there but broken says why itself at the first command.
func Available() bool {
	return sbxfind.Available()
}

// Agents lists the agents sbx can run, read from the "Available agents:"
// line of sbx run --help.
func Agents() ([]string, error) {
	out, err := command("run", "--help").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("sbx run --help: %w", err)
	}
	agents := ParseAgents(string(out))
	if len(agents) == 0 {
		return nil, fmt.Errorf("sbx run --help lists no agents")
	}
	return agents, nil
}

// ParseAgents reads the agents from sbx run --help's output, whose line
// "Available agents: claude, codex, ..." lists them.
func ParseAgents(help string) []string {
	for _, line := range strings.Split(help, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Available agents:")
		if !ok {
			continue
		}
		var agents []string
		for _, a := range strings.Split(rest, ",") {
			if a = strings.TrimSpace(a); a != "" {
				agents = append(agents, a)
			}
		}
		return agents
	}
	return nil
}

// captureOutContext runs sbx with args and returns what it printed, stdout
// and stderr together, killing sbx if ctx is cancelled.
func captureOutContext(ctx context.Context, args ...string) (string, error) {
	var said string
	err := againAfterSignIn(ctx, func(ctx context.Context) (string, error) {
		var err error
		said, err = captureOnce(ctx, args...)
		return said, err
	})
	return said, err
}

// captureOnce is captureOutContext without the sign-in offered: sbx run once.
func captureOnce(ctx context.Context, args ...string) (string, error) {
	cmd := cancellable(ctx, args...)
	var out capped
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := out.run(cmd)
	return out.String(), err
}

// captureSplitContext is captureOutContext, keeping what sbx prints on
// stderr apart from stdout, for output that's read as data.
func captureSplitContext(ctx context.Context, args ...string) (stdout, stderr string, err error) {
	err = againAfterSignIn(ctx, func(ctx context.Context) (string, error) {
		var err error
		stdout, stderr, err = split(cancellable(ctx, args...))
		return stderr, err
	})
	return stdout, stderr, err
}

// split runs cmd, giving what it printed on stdout and on stderr apart.
func split(cmd *exec.Cmd) (stdout, stderr string, err error) {
	var out, errOut capped
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = out.run(cmd, &errOut)
	return out.String(), errOut.String(), err
}

// maxCaptured is the most vibe keeps of what an sbx command prints: what's
// read from a sandbox is the agent's to make, and could be made endless.
var maxCaptured = 256 << 20

// capped is what a command printed, up to maxCaptured: past it, the write
// fails, which ends the command's output. The buffer isn't embedded: its
// ReadFrom would let io.Copy go round Write, and the limit.
type capped struct {
	buf  bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxCaptured {
		c.over = true
		return 0, errTooMuch
	}
	return c.buf.Write(p)
}

func (c *capped) String() string { return c.buf.String() }

var errTooMuch = errors.New("more than vibe takes in")

// run runs cmd, whose output goes to c (and to others): an error when any
// of them was given more than maxCaptured.
func (c *capped) run(cmd *exec.Cmd, others ...*capped) error {
	err := cmd.Run()
	for _, b := range append(others, c) {
		if b.over {
			return fmt.Errorf("sbx printed %w (%d MB)", errTooMuch, maxCaptured>>20)
		}
	}
	return err
}

// saying is err with what the command said on stderr, when it said
// anything: put plainly first when it is sbx held up by its sign-in refresh.
func saying(err error, stderr string) error {
	if msg := strings.TrimSpace(stderr); err != nil && msg != "" {
		return fmt.Errorf("%s%w: %s", heldUp(msg), err, msg)
	}
	return err
}

// heldUpText is what sbx says when another sbx process holds the lock on refreshing its Docker Hub sign-in for too long.
const heldUpText = "refresh lock held by another process"

// heldUp is, for what sbx said, the plain words for sbx held up by its sign-in refresh, to go before them: why it may be
// (vibe can't tell which), and what to do, which is the user's. "" for anything else.
func heldUp(said string) string {
	if !strings.Contains(strings.ToLower(said), heldUpText) {
		return ""
	}
	return "sbx is held up refreshing its Docker sign-in: another sbx process has it locked, maybe on a request stalled on the " +
		"network, or waiting on the system keyring (gnome-keyring-daemon on Linux). Wait a moment and try again; if it lasts, " +
		"check your network, and unlock or restart your keyring. sbx said: "
}

// runInherit runs sbx with stdio connected to the current process, returning
// the exit code (0 on success).
func runInherit(args ...string) (int, error) {
	return runInheritUntil(nil, args...)
}

// runInheritUntil is runInherit, ending sbx early if stop is closed. A
// SIGTERM sent to vibe is passed on to sbx rather than killing vibe
// outright. Either way vibe gets to finish up (saving the agent's memories,
// say) once sbx has gone.
func runInheritUntil(stop <-chan struct{}, args ...string) (int, error) {
	var code int
	err := againAfterSignIn(context.Background(), func(context.Context) (string, error) {
		var seen tail
		var err error
		code, err = runInheritOnce(stop, &seen, args...)
		if err == nil && code != 0 {
			err = failedCode(code)
		}
		return seen.String(), err
	})
	// A non-zero exit is said by the code alone, however wrapped (as a second failure after a sign-in is).
	var ended failedCode
	if errors.As(err, &ended) {
		err = nil
	}
	return code, err
}

// runInheritOnce is runInheritUntil, once, keeping the end of what sbx printed on stderr in seen.
func runInheritOnce(stop <-chan struct{}, seen *tail, args ...string) (int, error) {
	cmd := command(args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = terminalStderr(seen)
	var tty *term.State
	if stop != nil {
		tty, _ = term.GetState(int(os.Stdin.Fd()))
	}
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	stopped := false
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	exited, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case sig := <-sigs:
				cmd.Process.Signal(sig)
			case <-stop:
				stopped = true
				terminate(cmd.Process)
				stop = nil
			case <-exited:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(exited)
	<-done
	signal.Stop(sigs)
	if stopped {
		resetTerminal(tty)
	}
	if err == nil {
		return 0, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), nil
	}
	return -1, err
}

// terminalModeResets turns off what a full-screen terminal program such as
// the agent may have turned on, and would have turned off again itself had
// it been allowed to finish: mouse tracking in all its encodings, focus
// reporting, bracketed paste, extended keyboard reporting (the kitty
// protocol, xterm's modifyOtherKeys, Windows Terminal's win32-input-mode),
// a hidden cursor and any colour left set. Left on, the shell the user goes
// back to gets every mouse movement and window switch typed into it.
//
// The alternate screen is left alone: leaving it when it isn't in use also
// restores a cursor position that was never saved, which on some terminals
// is the top left of the screen.
const terminalModeResets = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1005l\x1b[?1006l\x1b[?1015l" +
	"\x1b[?1004l\x1b[?2004l\x1b[<u\x1b[>4m\x1b[?9001l\x1b[?25h\x1b[0m"

// resetTerminal tidies up after an sbx session vibe ended itself. Killed
// (on Windows) or cut short, neither sbx nor the agent inside it gets to put
// the terminal back as it found it, so vibe does: the input mode it had
// before sbx started (tty, when known), and terminalModeResets.
func resetTerminal(tty *term.State) {
	if tty != nil {
		term.Restore(int(os.Stdin.Fd()), tty)
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		os.Stdout.WriteString(terminalModeResets + "\r\n")
	}
}

// Exists reports whether a sandbox with the given name exists, or why sbx
// couldn't say: a "no" sbx never gave would lead vibe to create a sandbox
// that's already there.
func Exists(name string) (bool, error) {
	statuses, err := List(context.Background())
	if err != nil {
		return false, err
	}
	for _, s := range statuses {
		if s.Name == name {
			return true, nil
		}
	}
	return false, nil
}

// Reachable reports whether the sandbox will currently accept an exec.
// It gives up if ctx is cancelled.
func Reachable(ctx context.Context, name string) bool {
	err := wake(ctx, name)
	noteFailedWake(name, err)
	return err == nil
}

// probeTimeout is the backstop on one reachability probe: many times what
// even booting a stopped sandbox takes. The sandbox can make the probe
// never answer (the agent can replace /bin/true), and every caller,
// WaitReachable's count of probes too, would wait on it for good.
var probeTimeout = 2 * time.Minute

// Running says whether sandbox name is running, as `sbx ls` lists it:
// unlike Reachable, which runs something in it, asking doesn't start a
// sandbox sbx has stopped. ok is false when sbx couldn't say.
func Running(ctx context.Context, name string) (running, ok bool) {
	statuses, err := List(ctx)
	if err != nil {
		return false, false
	}
	for _, s := range statuses {
		if s.Name == name {
			return s.Running, true
		}
	}
	return false, true
}

// Status is one row of `sbx ls`.
type Status struct {
	Name    string
	Running bool
	// State is what sbx says of it, lowercased: "running", "stopped", or
	// whatever else sbx reports; "" when sbx's output didn't say.
	State string
	// Workspaces are the host folders it has mounted, as sbx lists them: a path may end in :ro, for a read-only mount.
	Workspaces []string
}

// List returns every sandbox sbx knows about and whether it is running.
// It gives up (and ends sbx) when ctx ends. It reads
// `sbx ls --json`, sbx's output for scripts, rather than its table, which
// is laid out for people and may change.
func List(ctx context.Context) ([]Status, error) {
	stdout, stderr, err := captureSplitContext(ctx, "ls", "--json")
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("sbx ls didn't answer: %w", ctx.Err())
		}
		said := strings.TrimSpace(stderr)
		if strings.Contains(said, "--json") {
			return nil, fmt.Errorf("sbx ls --json: %s\nthis sbx is too old for vibe — upgrade it with 'vibe --install-sbx'", said)
		}
		if said != "" {
			return nil, fmt.Errorf("sbx ls --json: %w", saying(err, said))
		}
		return nil, fmt.Errorf("sbx ls --json: %w", err)
	}
	return parseList(stdout)
}

// parseList reads `sbx ls --json`: an array with an object per sandbox.
// Nothing at all is taken as no sandboxes, as is null.
func parseList(out string) ([]Status, error) {
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	var sandboxes []struct {
		Name       string   `json:"name"`
		Status     string   `json:"status"`
		Workspaces []string `json:"workspaces"`
	}
	if err := json.Unmarshal([]byte(out), &sandboxes); err != nil {
		return nil, fmt.Errorf("couldn't read what sbx ls --json printed (%v) — vibe may need updating for this sbx:\n%s", err, out)
	}
	statuses := make([]Status, 0, len(sandboxes))
	for _, sb := range sandboxes {
		state := strings.ToLower(sb.Status)
		statuses = append(statuses, Status{Name: sb.Name, Running: state == "running", State: state, Workspaces: sb.Workspaces})
	}
	return statuses, nil
}

// CreateOpts configures a new sandbox.
type CreateOpts struct {
	Name   string
	KitDir string
	Memory string
	// CPUs is how many CPUs the sandbox gets; 0 leaves it to sbx, which
	// gives it all of the host's.
	CPUs    int
	Publish []string // "hostPort:containerPort" entries
	Env     []string // "KEY=VALUE" entries
	Agent   string
	Target  string
	Mounts  []string
	// NoInput gives sbx nothing to read, for when nobody is there to answer
	// a question it asks: the create fails with sbx's question as the
	// reason, rather than waiting on the terminal.
	NoInput bool
	// Output is where what sbx prints goes, as plain lines, rather than the
	// terminal (nil): a companion page's log, when the terminal is a
	// session's agent's screen.
	Output io.Writer
	// StillWorking, when not nil, is called every stillWorkingEvery while sbx works, with how long it has: with its
	// progress off, a long create prints nothing, and whoever is reading its log should not wonder if it hangs.
	StillWorking func(elapsed time.Duration)
}

// stillWorkingEvery is how often CreateOpts.StillWorking is called, a variable so a test needn't wait.
var stillWorkingEvery = 15 * time.Second

// Create provisions a new sandbox (does not start it), ending sbx when ctx
// ends.
func Create(ctx context.Context, opts CreateOpts) error {
	args := []string{"create", "--name", opts.Name, "--kit", opts.KitDir}
	if opts.Memory != "" {
		args = append(args, "--memory", opts.Memory)
	}
	if opts.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(opts.CPUs))
	}
	for _, p := range opts.Publish {
		args = append(args, "--publish", p)
	}
	for _, e := range opts.Env {
		args = append(args, "-e", e)
	}
	if opts.Output != nil {
		// Progress drawn in place is for a terminal; a log gets lines.
		args = append(args, "--no-progress")
	}
	args = append(args, opts.Agent, opts.Target)
	args = append(args, opts.Mounts...)

	if opts.StillWorking != nil {
		started := time.Now()
		done := make(chan struct{})
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			ticker := time.NewTicker(stillWorkingEvery)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					opts.StillWorking(time.Since(started))
				}
			}
		}()
		// Not returned from until the ticker is stopped: nothing is said after the create ends.
		defer func() { close(done); <-stopped }()
	}
	return againAfterSignIn(ctx, func(ctx context.Context) (string, error) {
		cmd := cancellable(ctx, args...)
		if !opts.NoInput {
			cmd.Stdin = os.Stdin
		}
		var seen tail
		if opts.Output == nil {
			// On the terminal sbx draws its build's progress, which a pipe would change: its words go there unread, so a
			// signed-out sbx isn't caught here. The start looks at sbx just before creating instead (vibe's readyToCreate).
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		} else {
			outputSeen(cmd, opts.Output, &seen)
		}
		err := cmd.Run()
		return seen.String(), err
	})
}

// outputSeen sends what cmd prints to out, or to the terminal when out is nil, keeping the end of what sbx says in seen: stderr's, on the terminal, and all of it in out,
// which keeps stdout and stderr one stream, in the order sbx wrote them.
func outputSeen(cmd *exec.Cmd, out io.Writer, seen *tail) {
	if out == nil {
		cmd.Stdout, cmd.Stderr = os.Stdout, terminalStderr(seen)
		return
	}
	both := watching(out, seen)
	cmd.Stdout, cmd.Stderr = both, both
}

// cancellable is sbx with args, ended when ctx ends. It is also kept apart
// from the terminal's Ctrl-C: the caller has taken on deciding when it ends,
// and a Ctrl-C would otherwise reach sbx before the caller could ask what
// was meant. A ctx that never ends gives a plain command.
func cancellable(ctx context.Context, args ...string) *exec.Cmd {
	cmd := commandContext(ctx, args...)
	if ctx.Done() != nil {
		ignoreTerminalInterrupt(cmd)
		cmd.WaitDelay = time.Second
	}
	return cmd
}

// Run boots (or attaches to) a sandbox, blocking until the session ends —
// or until stop is closed, which ends it — and returns its exit code.
func Run(name string, stop <-chan struct{}) (int, error) {
	return runInheritUntil(stop, "run", "--name", name)
}

// Stop stops a running sandbox.
func Stop(name string) (int, error) {
	return runInherit("stop", name)
}

// StopQuiet stops a running sandbox without touching the terminal, so several
// can be stopped at once. A failure carries sbx's output.
// sbx is ended when ctx ends.
func StopQuiet(ctx context.Context, name string) error {
	out, err := captureOutContext(ctx, "stop", name)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if msg := strings.TrimSpace(out); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return nil
}

// Ssh connects an ssh session to the sandbox's host alias.
func Ssh(host string) (int, error) {
	cmd := proc.Command("ssh", host)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), nil
	}
	return -1, err
}

// SshConfigured reports whether ssh has a usable ProxyCommand for host,
// mirroring vibe.sh's ssh_host_configured (via `ssh -G`).
func SshConfigured(host string) bool {
	cmd := proc.Command("ssh", "-G", host)
	out, err := cmd.Output()
	if err != nil {
		// ssh -G unavailable: let ssh speak for itself, as vibe.sh does.
		return true
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		if strings.EqualFold(fields[0], "proxycommand") && !strings.EqualFold(fields[1], "none") {
			return true
		}
	}
	return false
}

// WaitReachable polls until the sandbox will accept an exec, or within has passed (see waitUntilReachable). sbx create
// provisions but does not start; sbx run boots it. It gives up early when ctx ends. How long is worth waiting is the caller's to
// say, as the wait is for something it has already committed to: a memory restore, the start nudge, Start each give their own.
func WaitReachable(ctx context.Context, name string, within time.Duration) bool {
	failed := failedWakes{name: name}
	defer failed.finish()
	return waitUntilReachable(ctx, name, within, &failed) == nil
}

// waitUntilReachable is the one wait for a sandbox to take an exec: it asks once a second until it does, or until within has
// passed since it began (a try is begun until then, and not after, so the first is always made), noting what each failed try
// said in failed. It stops at once when ctx ends, or when sbx is signed out, which asking again won't change. It returns nil,
// or what the last try said. The limit is the clock's and not a number of tries: a try can take a long time of its own.
func waitUntilReachable(ctx context.Context, name string, within time.Duration, failed *failedWakes) error {
	began := time.Now()
	for {
		err := wake(ctx, name)
		if err == nil {
			return nil
		}
		failed.saw(err)
		if isNotSignedIn(err) || ctx.Err() != nil || time.Since(began) >= within {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

// Start boots a stopped sandbox without attaching a session to it, and
// reports whether it ended up reachable. It is what lets vibe ask a stopped
// sandbox a question — for its agent memories, say — before destroying it.
//
// `sbx run` is no use here: it boots the sandbox and hands the terminal to
// the agent, blocking until that session ends. An sbx without a `start`
// command leaves Start returning false rather than pretending, so callers
// can say what they could not do instead of assuming an answer.
// sbx (and the wait) is ended when ctx ends.
func Start(ctx context.Context, name string) bool {
	return StartChecked(ctx, name) == nil
}

// StartExplained is Start, saying why when the sandbox didn't start: what sbx said of the start, which is the only
// place the reason is, or that it took the start and the sandbox never answered.
func StartExplained(ctx context.Context, name string) (started bool, why string) {
	if err := StartChecked(ctx, name); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// StartChecked is Start, returning why the sandbox didn't start: a *NotSignedInError when sbx is signed out of Docker
// (which it says by starting its sign-in flow, in place of starting the sandbox), or what sbx said otherwise.
func StartChecked(ctx context.Context, name string) error {
	err := startOnce(ctx, name)
	var signedOut *NotSignedInError
	if err == nil || errors.As(err, &signedOut) || ctx.Err() != nil {
		return err
	}
	// Nothing said why in words vibe knows (sbx may have changed them): as a last resort, sbx login is asked.
	return explainWithSignIn(ctx, err)
}

func startOnce(ctx context.Context, name string) error {
	failed := failedWakes{name: name}
	defer failed.finish()
	err := wake(ctx, name)
	if err == nil {
		return nil
	}
	failed.saw(err)
	if isNotSignedIn(err) {
		return err
	}
	said, startErr := captureOutContext(ctx, "start", name)
	if startErr != nil {
		if ctx.Err() == nil && Reachable(ctx, name) {
			return nil
		}
		// Both are what sbx said: the exec's is the sandbox's own trouble, and an sbx without a start command says that.
		if said = strings.TrimSpace(printable(said)); said != "" {
			return fmt.Errorf("%s%v (and sbx start said: %s)", heldUp(said), err, shortened(said, maxShown))
		}
		return err
	}
	began := time.Now()
	if err = waitUntilReachable(ctx, name, startTimeout, &failed); err == nil {
		return nil
	}
	if isNotSignedIn(err) {
		return err
	}
	return fmt.Errorf("sbx started it, but it didn't accept a command in %d seconds: %w", int(time.Since(began).Round(time.Second)/time.Second), err)
}

// startTimeout is how long Start waits for a booting sandbox to accept an
// exec — generous, since it is only ever reached when the user has already
// committed to the operation the start is for.
var startTimeout = 60 * time.Second

// Remove deletes a sandbox, ending sbx when ctx ends. force maps to
// `sbx rm -f`. What sbx prints goes to out, or the terminal when out is nil
// (see CreateOpts.Output).
func Remove(ctx context.Context, name string, force bool, out io.Writer) error {
	args := []string{"rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, name)
	return againAfterSignIn(ctx, func(ctx context.Context) (string, error) {
		cmd := cancellable(ctx, args...)
		var seen tail
		outputSeen(cmd, out, &seen)
		err := cmd.Run()
		return seen.String(), err
	})
}

// ExecCapture runs a command inside the sandbox and returns combined output.
// The exec is ended if ctx is cancelled.
func ExecCapture(ctx context.Context, name string, args ...string) (string, error) {
	full := append([]string{"exec", name, "--"}, args...)
	return captureOutContext(ctx, full...)
}

// ExecStdout runs a command inside the sandbox and returns what it wrote to
// stdout alone, for when that output is file content: anything sbx says on
// stderr stays out of it (and is in the error, if the command fails).
func ExecStdout(ctx context.Context, name string, args ...string) (string, error) {
	stdout, stderr, err := captureSplitContext(ctx, append([]string{"exec", name, "--"}, args...)...)
	return stdout, saying(err, stderr)
}

// ExecInputStdout runs a command inside the sandbox with input on its
// stdin, returning its stdout alone; ctx ending kills it.
func ExecInputStdout(ctx context.Context, name, input string, args ...string) (string, error) {
	var stdout, stderr string
	err := againAfterSignIn(ctx, func(ctx context.Context) (string, error) {
		cmd := cancellable(ctx, append([]string{"exec", "-i", name, "--"}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		var err error
		stdout, stderr, err = split(cmd)
		return stderr, err
	})
	return stdout, saying(err, stderr)
}

// ExecSilent runs a command inside the sandbox, discarding output, and
// reports only success/failure.
// The exec is ended if ctx is cancelled.
func ExecSilent(ctx context.Context, name string, args ...string) bool {
	_, err := ExecCapture(ctx, name, args...)
	return err == nil
}

// ExecInput runs a command inside the sandbox with input on its stdin, so
// content gets there with no shell in the sandbox to put it there.
func ExecInput(name, input string, args ...string) error {
	full := append([]string{"exec", "-i", name, "--"}, args...)
	cmd := command(full...)
	cmd.Stdin = strings.NewReader(input)
	var out capped
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := out.run(cmd); err != nil {
		return saying(err, out.String())
	}
	return nil
}

// maxStreamLine is the longest line ExecStream passes on; what is past it is
// dropped, since a caller wanting one that long wants it whole.
const maxStreamLine = 1 << 20

// ExecStream runs a command inside the sandbox with input on its stdin,
// calling onLine with each line it prints as it prints it, and ends the
// exec if ctx is cancelled. delivered (which may be nil) is called once the
// command has taken all of input. A failure carries what the command said on
// its stderr.
func ExecStream(ctx context.Context, name, input string, delivered func(), onLine func(line []byte), args ...string) error {
	full := append([]string{"exec", "-i", name, "--"}, args...)
	cmd := commandContext(ctx, full...)
	return stream(cmd, input, delivered, onLine)
}

// signalAtEOF calls done when the reader it wraps has been read to its end.
type signalAtEOF struct {
	io.Reader
	done func()
}

func (r signalAtEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF && r.done != nil {
		r.done()
	}
	return n, err
}

func stream(cmd *exec.Cmd, input string, delivered func(), onLine func(line []byte)) error {
	// A cmd with a context is one whose end the caller decides, and so is
	// kept apart from the terminal's Ctrl-C.
	if cmd.Cancel != nil {
		ignoreTerminalInterrupt(cmd)
		cmd.WaitDelay = time.Second
	}
	cmd.Stdin = strings.NewReader(input)
	if delivered != nil {
		var once sync.Once
		cmd.Stdin = signalAtEOF{strings.NewReader(input), func() { once.Do(delivered) }}
	}
	var errs tail
	cmd.Stderr = &errs
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	streamLines(out, onLine)
	return waited(cmd, &errs)
}

// streamLines hands over what r says a line at a time, until it ends; what is
// past maxStreamLine on one line is dropped.
func streamLines(r io.Reader, onLine func(line []byte)) {
	br := bufio.NewReaderSize(r, 64*1024)
	var line []byte
	for {
		chunk, prefix, err := br.ReadLine()
		if err != nil {
			return
		}
		if len(line)+len(chunk) <= maxStreamLine {
			line = append(line, chunk...)
		}
		if prefix {
			continue
		}
		onLine(line)
		line = line[:0]
	}
}

// waited waits for cmd, and says what it said on stderr when it failed.
func waited(cmd *exec.Cmd, errs *tail) error {
	if err := cmd.Wait(); err != nil {
		return saying(err, errs.String())
	}
	return nil
}

// Session is a command running in the sandbox with its stdin kept open: lines
// are written to it whenever there is something to say, and what it prints is
// handed over a line at a time, until it ends. It ends by itself, when its
// input is closed and it has finished, or when its context is cancelled.
type Session struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	mu   sync.Mutex
	done chan struct{}
	err  error
}

// ExecSession starts args in sandbox name as a Session, calling onLine with
// each line it prints (from a goroutine of its own, in order).
func ExecSession(ctx context.Context, name string, onLine func(line []byte), args ...string) (*Session, error) {
	full := append([]string{"exec", "-i", name, "--"}, args...)
	return startSession(commandContext(ctx, full...), onLine)
}

func startSession(cmd *exec.Cmd, onLine func(line []byte)) (*Session, error) {
	if cmd.Cancel != nil {
		ignoreTerminalInterrupt(cmd)
		cmd.WaitDelay = time.Second
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	var errs tail
	cmd.Stderr = &errs
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{cmd: cmd, in: in, done: make(chan struct{})}
	go func() {
		streamLines(out, onLine)
		s.err = waited(cmd, &errs)
		close(s.done)
	}()
	return s, nil
}

// WriteLine writes line, and a newline, to the command's input.
func (s *Session) WriteLine(line []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.in.Write(append(append([]byte(nil), line...), '\n'))
	return err
}

// CloseInput closes the command's input: one that reads it to its end then
// finishes in its own time.
func (s *Session) CloseInput() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.in.Close()
}

// Done is closed once the command has ended and all it printed is handed over.
func (s *Session) Done() <-chan struct{} { return s.done }

// Err is how the command ended, once Done is closed: nil when it succeeded.
func (s *Session) Err() error {
	<-s.done
	return s.err
}

// tail keeps the last few kilobytes written to it. It may be written to from two goroutines at once (a command's stdout and
// stderr both copied to it).
type tail struct {
	mu  sync.Mutex
	buf []byte
}

const tailSize = 4096

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - tailSize; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// SetGitHubSecret gives the sandbox token as its own GitHub secret, which
// sbx's proxy adds to the sandbox's requests to GitHub — the token itself
// never enters the sandbox. It goes in on stdin, never on the command line,
// where anyone on the machine could read it. Any secret the sandbox already
// had is replaced.
func SetGitHubSecret(name, token string) error {
	// sbx only overwrites without asking when the token is given with -t,
	// so the old one goes first; there being none to remove is fine.
	RemoveGitHubSecret(name)
	cmd := command("secret", "set", "github", "--sandbox", name)
	cmd.Stdin = strings.NewReader(token)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sbx secret set github --sandbox %s: %w", name, saying(err, string(out)))
	}
	return nil
}

// RemoveGitHubSecret takes the sandbox's own GitHub secret away. It leaves
// a global one alone.
func RemoveGitHubSecret(name string) error {
	if out, err := command("secret", "rm", "github", "--sandbox", name, "-f").CombinedOutput(); err != nil {
		return fmt.Errorf("sbx secret rm github --sandbox %s: %w", name, saying(err, string(out)))
	}
	return nil
}

// Probe runs sbx with args and returns what it printed, stdout and stderr together, for reading one answer from it. It
// is given no input, so a question sbx asks fails rather than waits; it is ended when ctx ends. It offers no sign-in: its
// callers read sbx's sign-in from its answer, and see to it themselves, and their short waits are for sbx, not a browser.
func Probe(ctx context.Context, args ...string) (string, error) {
	return captureOnce(ctx, args...)
}

// Login runs `sbx login` on the user's terminal, which shows an address and a code and waits until they have been used in a
// browser. An error says it didn't end well.
//
// What it prints is shown as it comes, and kept: a sign-in that fails over an expired one sbx still holds is ErrStaleSignIn.
func Login() error {
	var said tail
	cmd := command("login")
	cmd.Stdin = os.Stdin
	cmd.Stdout = io.MultiWriter(os.Stdout, &said)
	cmd.Stderr = io.MultiWriter(os.Stderr, &said)
	// sbx login can start sbx's daemon, which keeps the output it was given: a second after sbx ends, its pipes are closed.
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && staleSignIn(said.String()):
		return fmt.Errorf("sbx login ended with exit code %d: %w", exit.ExitCode(), ErrStaleSignIn)
	case errors.As(err, &exit):
		return fmt.Errorf("sbx login ended with exit code %d", exit.ExitCode())
	}
	return err
}

// ErrStaleSignIn is a sign-in that failed over an expired one sbx still holds: sbx can't sign in over it ("completing login:
// token has invalid claims: token is expired"), and only signing out first clears it (docker/sbx-releases issue #958).
var ErrStaleSignIn = errors.New("sbx still holds an expired sign-in, which it can't sign in over")

func staleSignIn(said string) bool {
	lower := strings.ToLower(said)
	return strings.Contains(lower, "completing login") && strings.Contains(lower, "token is expired")
}

// Logout signs sbx out of Docker without asking (sbx logout --yes), which stops the sandboxes running here, and its daemon:
// what clears an expired sign-in sbx can't sign in over (see ErrStaleSignIn).
func Logout() error {
	cmd := command("logout", "--yes")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sbx logout: %w", err)
	}
	return nil
}

// SetUpSsh runs 'sbx setup ssh', on the terminal: it makes ssh know a sandbox as <name>.sbx, which sbx says is safe to run again.
func SetUpSsh() error {
	cmd := command("setup", "ssh")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sbx setup ssh: %w", err)
	}
	return nil
}

// SetAnthropicKey stores an Anthropic API key in sbx's secret store, for every sandbox: sbx's proxy adds it to the agent's
// requests to Anthropic, and the key itself never enters a sandbox. It goes in on stdin, never on the command line, where
// anyone on the machine could read it. sbx only overwrites a secret without asking when it is given with -t, so what was
// held (an API key, or a subscription sign-in) goes first; there being none to remove is fine. What sbx says of a refusal
// is in the error, with the key taken out of it, should sbx have echoed it.
func SetAnthropicKey(ctx context.Context, key string) error {
	cancellable(ctx, "secret", "rm", "anthropic", "-f").Run()
	cmd := cancellable(ctx, "secret", "set", "anthropic")
	cmd.Stdin = strings.NewReader(key)
	var out capped
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := out.run(cmd); err != nil {
		said := strings.TrimSpace(strings.ReplaceAll(out.String(), key, "…"))
		return fmt.Errorf("sbx secret set anthropic: %w", saying(err, said))
	}
	return nil
}

// WorkingDir is the folder sbx is run from: the user's home (else the temporary folder), never wherever vibe was run. The
// first sbx command starts its daemon, which keeps the folder it was started in: on Windows, that kept a folder a release
// was unpacked into, where 'vibe --install' was run, from being deleted. Every path vibe gives sbx is whole, so nothing
// depends on it.
func WorkingDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return os.TempDir()
}

// command is sbx with args, run from WorkingDir.
func command(args ...string) *exec.Cmd {
	cmd := proc.Command(sbxfind.Path(), args...)
	cmd.Dir = WorkingDir()
	return cmd
}

// commandContext is command, ended when ctx ends.
func commandContext(ctx context.Context, args ...string) *exec.Cmd {
	cmd := proc.CommandContext(ctx, sbxfind.Path(), args...)
	cmd.Dir = WorkingDir()
	return cmd
}
