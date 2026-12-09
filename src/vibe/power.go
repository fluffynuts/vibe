package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"vibe/internal/companion"
	"vibe/internal/filelock"
	"vibe/internal/fscopy"
	"vibe/internal/layout"
	"vibe/internal/pathresolve"
	"vibe/internal/proc"
	"vibe/internal/running"
	"vibe/internal/state"
)

// powerExe is the vibe the desk runs: this one. A variable for tests.
var powerExe = os.Executable

// powerDesk is what the page's power menu and Profiles tab stop, restart and
// start vibes with. Each action is the CLI's own command (vibe --stop,
// --restart, --headless), run apart from this vibe, which it may be ending:
// there is one way to do each, and the page only saves going to a terminal.
type powerDesk struct {
	lay layout.Layout
	// claims are the vibes holding a folder: running.AllClaims when nil, which
	// includes this one, as it may be the one for the page's own sandbox.
	claims func(vibeHome, target string) []running.Claim
	// outOfDate says why a sandbox is out of date, "" when it isn't:
	// sandboxOutOfDate when nil.
	outOfDate func(inst state.Instance) string
	// now is the clock: time.Now when nil.
	now func() time.Time
	// own is the sandbox the page asking is for, "" for a page for none.
	own string
	// waiting counts the actions whose end is still to be noted, for a test to wait on before its folders go.
	waiting sync.WaitGroup
}

func (d *powerDesk) clock() time.Time {
	if d.now != nil {
		return d.now()
	}
	return time.Now()
}

// powerActionStartsWithin is how long an action asked for counts as running before its vibe has taken its lock (see
// actionRunning): a vibe starts in a second or two, so one that hasn't taken it by then never will.
const powerActionStartsWithin = 30 * time.Second

// powerLockEnv names, for the vibe running a power action, the lock it holds while it runs (see holdPowerAction).
const powerLockEnv = "VIBE_POWER_ACTION_LOCK"

func (d *powerDesk) outOfDateWhy(inst state.Instance) string {
	if d.outOfDate != nil {
		return d.outOfDate(inst)
	}
	why, err := sandboxOutOfDate(d.lay, inst)
	if err != nil {
		note("couldn't tell whether sandbox '%s' is out of date: %v", inst.Name, err)
		return ""
	}
	return why
}

// notUpdated is what starting a vibe from the page leaves as it was: it has
// no terminal to count down on, so it is started without updating (a
// rebuild nobody saw coming, with no way to skip it, is worse than an old
// sandbox), and says so first.
func notUpdated(why, folder string) string {
	return "the sandbox is out of date (" + why + "), and this doesn't update it: run 'vibe " + folder + "' in a terminal to bring it up to date"
}

func (d *powerDesk) claimsOf(target string) []running.Claim {
	if d.claims != nil {
		return d.claims(d.lay.Home, target)
	}
	return running.AllClaims(d.lay.Home, target)
}

// powerLogPath is where the last action on sandbox name wrote what it said:
// the vibe that comes after a restart serves it too, from its first moment.
func powerLogPath(vibeHome, name string) string {
	return filepath.Join(vibeHome, "logs", name+".power.log")
}

// powerLockPath is the lock the vibe running the last action on sandbox name holds while it runs; it says, besides, whether
// the action was asked for ("pending <unix time>"), taken ("running <pid>", for a person reading it), or is over ("ended").
func powerLockPath(vibeHome, name string) string {
	return filepath.Join(vibeHome, "logs", name+".power.lock")
}

func (d *powerDesk) Check(name string) companion.PowerCheck {
	check := companion.PowerCheck{Sandbox: name}
	if !companion.ValidSandboxName(name) {
		check.Error = fmt.Sprintf("'%s' is not the name of a sandbox", name)
		return check
	}
	inst, found, err := state.Load(d.lay.Home, name)
	switch {
	case err != nil:
		check.Error = fmt.Sprintf("vibe's record of sandbox '%s' can't be read: %v", name, err)
		return check
	case !found:
		check.Error = fmt.Sprintf("vibe has no record of a sandbox named '%s'", name)
		return check
	}
	target := inst.Target
	check.Folder = pathresolve.Tilde(target)
	claims := d.claimsOf(target)
	interrupts, busy := interruptionsOf(d.lay.Home, name, target, claims)
	check.Actions = map[string]companion.PowerAction{}
	if d.actionRunning(name) {
		for _, a := range []string{companion.PowerStop, companion.PowerRestart, companion.PowerStart} {
			check.Actions[a] = companion.PowerAction{Why: "something is already being done to this sandbox: wait for it to finish"}
		}
		return check
	}
	if busy != nil {
		for _, a := range []string{companion.PowerStop, companion.PowerRestart, companion.PowerStart} {
			check.Actions[a] = companion.PowerAction{Why: busy.Error()}
		}
		return check
	}
	attached, terminal := false, false
	for _, c := range sessions(claims) {
		attached = true
		terminal = terminal || !c.Headless
	}
	check.Actions[companion.PowerStop] = companion.PowerAction{OK: true, Warns: interrupts}
	var stale []string
	if why := d.outOfDateWhy(inst); why != "" {
		stale = []string{notUpdated(why, check.Folder)}
	}
	switch {
	case !attached:
		check.Actions[companion.PowerRestart] = companion.PowerAction{Why: "no vibe is running for " + check.Folder + ": Start one"}
	case terminal:
		check.Actions[companion.PowerRestart] = companion.PowerAction{Why: "a vibe here has a terminal session, which a restart from the page can't give back: run 'vibe --restart " + check.Folder + "' in a terminal"}
	default:
		check.Actions[companion.PowerRestart] = companion.PowerAction{OK: true, Warns: append(slices.Clone(interrupts), stale...)}
	}
	switch {
	case attached:
		check.Actions[companion.PowerStart] = companion.PowerAction{Why: "a vibe is already running for " + check.Folder}
	case !fileExists(target):
		check.Actions[companion.PowerStart] = companion.PowerAction{Why: folderGone(target)}
	default:
		check.Actions[companion.PowerStart] = companion.PowerAction{OK: true, Warns: stale}
	}
	return check
}

// powerCommand is the arguments of the vibe command action stands for, on
// sandbox name in target. Stop and restart are forced because the page has
// asked about what they interrupt: there is nobody at a terminal to ask.
func powerCommand(action, name, target string) ([]string, error) {
	var args []string
	switch action {
	case companion.PowerStop:
		args = []string{"--stop", "--force"}
	case companion.PowerRestart:
		args = []string{"--restart", "--force", "--no-auto-update"}
	case companion.PowerStart:
		args = []string{"--headless", "--no-auto-update"}
	default:
		return nil, fmt.Errorf("there is no %q to do to a sandbox from here", action)
	}
	return append(args, "--name", name, "--", target), nil
}

func (d *powerDesk) Do(name, action string) error {
	check := d.Check(name)
	if check.Error != "" {
		return errors.New(check.Error)
	}
	if a, known := check.Actions[action]; !known || !a.OK {
		return fmt.Errorf("can't %s sandbox '%s': %s", action, name, a.Why)
	}
	inst, _, err := state.Load(d.lay.Home, name)
	if err != nil {
		return err
	}
	args, err := powerCommand(action, name, inst.Target)
	if err != nil {
		return err
	}
	exe, err := powerExe()
	if err != nil {
		return err
	}
	logPath := powerLogPath(d.lay.Home, name)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	logFile, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("couldn't start a log for the action: %w", err)
	}
	defer logFile.Close()
	fmt.Fprintf(logFile, "=== vibe %s, started %s ===\n", strings.Join(args, " "), time.Now().Format("2006-01-02 15:04:05"))
	cmd := proc.Command(exe, args...)
	// A headless vibe is the background copy of one (see detachedChild), which skips what --restart and
	// --headless do: the action is the command as a terminal would run it. And a vibe that was itself started
	// without opening a page has that in its environment for good: it isn't for the page this one starts.
	cmd.Env = environWithout(os.Environ(), headlessChildEnv, companionNoOpenEnv)
	if action == companion.PowerRestart && name == d.own {
		// The page that asked is open already: the new vibe doesn't open another tab for it.
		cmd.Env = append(cmd.Env, companionNoOpenEnv+"=1")
	}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	// The vibe running the action holds its lock while it runs (holdPowerAction); until it has, the action is pending.
	lock := powerLockPath(d.lay.Home, name)
	if err := fscopy.WriteWhole(lock, []byte(fmt.Sprintf("pending %d\n", d.clock().Unix()))); err != nil {
		return fmt.Errorf("couldn't note the action, so the page couldn't tell when it ends: %w", err)
	}
	cmd.Env = append(cmd.Env, powerLockEnv+"="+lock)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		fscopy.WriteWhole(lock, []byte("ended\n"))
		return fmt.Errorf("couldn't run vibe %s: %w", args[0], err)
	}
	// It carries on without this vibe, which it may be ending. Waited for here while this vibe lives, so it isn't left a
	// zombie, and so its end is noted at once even if it never took its lock (one stood in for in a test, say).
	d.waiting.Add(1)
	go func() {
		defer d.waiting.Done()
		cmd.Wait()
		fscopy.WriteWhole(lock, []byte("ended\n"))
	}()
	return nil
}

func (d *powerDesk) Log(name string, from int64) (string, int64, bool) {
	if !companion.ValidSandboxName(name) {
		return "", 0, false
	}
	file, err := os.Open(powerLogPath(d.lay.Home, name))
	if err != nil {
		return "", 0, false
	}
	defer file.Close()
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return "", 0, false
	}
	// A shorter log is a new action's: from the start.
	if from < 0 || from > size {
		from = 0
	}
	buf := make([]byte, size-from)
	if _, err := file.ReadAt(buf, from); err != nil && err != io.EOF {
		return "", from, false
	}
	return string(buf), size, d.actionRunning(name)
}

// actionRunning says the last action on sandbox name is still going: its vibe holds the action's lock, or it was asked for
// moments ago and its vibe hasn't taken the lock yet. Never by a process number: Windows hands an ended action's number to
// another process within minutes (sbx's docker-docklet, once), which a number can't tell from the action.
func (d *powerDesk) actionRunning(name string) bool {
	f, err := os.Open(powerLockPath(d.lay.Home, name))
	if err != nil {
		return false
	}
	defer f.Close()
	if filelock.TryLock(f) != nil {
		return true
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	var asked int64
	if n, _ := fmt.Sscanf(string(data), "pending %d", &asked); n != 1 {
		return false
	}
	return d.clock().Sub(time.Unix(asked, 0)) < powerActionStartsWithin
}

// powerActionLock is the lock this vibe holds while it runs a power action for the page (see holdPowerAction); nil for any other.
var powerActionLock *os.File

// holdPowerAction takes, for a vibe the page started to run a power action, the action's lock, held until this process ends
// (the system lets it go then): the page tells the action is running by it. The path is taken out of the environment, so
// what this vibe starts (the background vibe of a start) doesn't take it for its own.
func holdPowerAction() {
	path := os.Getenv(powerLockEnv)
	if path == "" {
		return
	}
	os.Unsetenv(powerLockEnv)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		note("couldn't take the page's action lock, so it can't tell when this ends: %v", err)
		return
	}
	// The page looks by taking the lock itself for a moment: tried again for a few seconds, until it lets go.
	for tries := 0; tries < 100; tries++ {
		if filelock.TryLock(f) == nil {
			f.Truncate(0)
			f.WriteAt([]byte(fmt.Sprintf("running %d\n", os.Getpid())), 0)
			powerActionLock = f
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.Close()
	note("couldn't take the page's action lock in 5 seconds, so it can't tell when this ends")
}

// environWithout is env without the variables names.
func environWithout(env []string, names ...string) []string {
	var kept []string
next:
	for _, kv := range env {
		for _, name := range names {
			if strings.HasPrefix(kv, name+"=") {
				continue next
			}
		}
		kept = append(kept, kv)
	}
	return kept
}
