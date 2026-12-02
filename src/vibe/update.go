package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"vibe/internal/cliargs"
	"vibe/internal/gittoken"
	"vibe/internal/kitspec"
	"vibe/internal/layout"
	"vibe/internal/pathresolve"
	"vibe/internal/profilegen"
	"vibe/internal/prompt"
	"vibe/internal/running"
	"vibe/internal/sbxrun"
	"vibe/internal/settings"
	"vibe/internal/signin"
	"vibe/internal/state"
)

// fingerprintVersion begins every fingerprint: one made before the host's
// folders were counted has none, and one made before sbx was handed version 3
// kits (fingerprintVersion "2:") says so, so vibe can say why that sandbox is
// out of date.
const fingerprintVersion = "3:"

// marshalKit makes the kit sbx is handed. A variable so tests can change what
// the conversion makes without changing the document.
var marshalKit = kitspec.MarshalV3

// kitFingerprint fingerprints what the sandbox inst records is built from:
// the kit sbx is handed (as sbx gets it: the version 3 kit, so a change in
// how a document becomes one shows), the agent, the environment, the published ports,
// and the host's folders it's given (sandboxFolders). A sandbox whose
// recorded fingerprint differs from this is out of date. The Claude theme
// is left out: it's a choice rather than a feature, and sandboxes sharing a
// profile can differ in it.
func kitFingerprint(lay layout.Layout, inst state.Instance) (string, error) {
	agent, doc, merged, err := kitAsBuilt(lay, inst)
	if err != nil {
		return "", err
	}
	return fingerprintOf(lay, inst, agent, doc, merged)
}

// kitAsBuilt is the kit and settings inst's sandbox would be built from now, and its agent, as they're fingerprinted.
func kitAsBuilt(lay layout.Layout, inst state.Instance) (string, kitspec.Doc, settings.Settings, error) {
	agent := inst.Agent
	if agent == "" {
		var err error
		if agent, err = defaultAgentFor(lay, inst.Profile); err != nil {
			return "", nil, settings.Settings{}, err
		}
	}
	doc, merged, err := loadKit(lay, inst.Profile)
	if err != nil {
		return "", nil, settings.Settings{}, err
	}
	return agent, asFingerprinted(doc, agent), merged, nil
}

// asFingerprinted is doc, a kit as read from its profile, as it's fingerprinted: as sbx is handed it for agent, but for the
// Claude theme (one chosen isn't a change to the sandbox).
func asFingerprinted(doc kitspec.Doc, agent string) kitspec.Doc {
	if agent != "claude" {
		kitspec.DropClaudeFiles(doc)
	}
	kitspec.AppendAgentInstructions(doc, gittoken.KitInstructions)
	return doc
}

// fingerprintOf is the fingerprint of a sandbox for inst built from doc and merged, with agent.
func fingerprintOf(lay layout.Layout, inst state.Instance, agent string, doc kitspec.Doc, merged settings.Settings) (string, error) {
	spec, err := marshalKit(doc, agent)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "agent=%s\x00", agent)
	keys := make([]string, 0, len(merged.Env))
	for k := range merged.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "env %s=%s\x00", k, merged.Env[k])
	}
	for _, p := range merged.Publish {
		fmt.Fprintf(h, "publish %s %v %s\x00", p.Name, p.Ports, p.UrlEnv)
	}
	for _, f := range sandboxFolders(lay.Home, inst.Name, inst.Target, merged, agent, inst.MemoryStore) {
		fmt.Fprintf(h, "folder %s %v\x00", f.mount(), f.env)
	}
	h.Write(spec)
	return fingerprintVersion + hex.EncodeToString(h.Sum(nil)), nil
}

// profileState is how a profile stands against the library, or what
// bringing it up to date came to.
type profileState int

const (
	profileCurrent         profileState = iota // it's up to date
	profileOutOfDate                           // it isn't, and re-composing it loses nothing of anyone's
	profileUpdated                             // it was re-composed
	profileNotComposed                         // it isn't one vibe composes, so there's nothing to update
	profileEdited                              // it was changed by hand since it was composed: re-composing it is the user's call
	profileMissingFeatures                     // it records features the library no longer has: the user must say what to do
)

// needsYou is a profile that's out of date in a way only the user can
// settle.
func (o profileOutcome) needsYou() bool {
	return o.state == profileEdited || o.state == profileMissingFeatures
}

// profileOutcome is how a profile stands, or what updating it came to, and
// why.
type profileOutcome struct {
	state profileState
	why   string
}

// assessProfile says how profile stands against the library, changing
// nothing, and, for a guided one, the features it records.
func assessProfile(lay layout.Layout, profile string) (profileOutcome, []string, error) {
	dir := lay.HomePath("profiles", profile)
	if info, err := os.Stat(dir); dir == "" || err != nil || !info.IsDir() {
		return profileOutcome{profileNotComposed, "it is vibe's own, not one in " + pathresolve.Tilde(lay.HomePath("profiles"))}, nil, nil
	}
	if !profilegen.IsGuided(dir) {
		return profileOutcome{profileNotComposed, "it wasn't composed from the library"}, nil, nil
	}
	features, _ := profilegen.WithoutBase(profilegen.ComposedFrom(dir), lay.BaseFeatures())
	if _, missing := splitMissingFeatures(features, lay.Features()); len(missing) > 0 {
		return profileOutcome{profileMissingFeatures, fmt.Sprintf(
			"it has features the library no longer has (%s): 'vibe -C' asks what to do", strings.Join(missing, ", "))}, features, nil
	}
	fresh, err := profilegen.Check(lay, dir, profile, features)
	if err != nil {
		return profileOutcome{}, features, err
	}
	switch fresh {
	case profilegen.UpToDate:
		return profileOutcome{state: profileCurrent}, features, nil
	case profilegen.Edited:
		return profileOutcome{profileEdited,
			"it was changed by hand since it was composed: 'vibe -C' re-composes it, replacing those changes (backed up first)"}, features, nil
	}
	return profileOutcome{state: profileOutOfDate}, features, nil
}

// updateProfile re-composes profile when the library has moved on since it
// was composed, and nobody has edited it since: backed up first, under
// backupName (a sandbox it's for), as 'vibe -C' does. A profile it can't
// re-compose without losing something is left for the user, saying why.
func updateProfile(lay layout.Layout, profile, backupName string) (profileOutcome, error) {
	// What re-composing does first, so the profile is assessed as it will be.
	if dir := lay.HomePath("profiles", profile); dir != "" && fileExists(dir) {
		if err := prepareInstructions(lay, profile); err != nil {
			return profileOutcome{}, err
		}
		if profilegen.IsGuided(dir) {
			settleFeatures(lay, profile)
		}
	}
	outcome, features, err := assessProfile(lay, profile)
	if err != nil || (outcome.state != profileCurrent && outcome.state != profileOutOfDate) {
		return outcome, err
	}
	dir := lay.HomePath("profiles", profile)
	if outcome.state == profileCurrent {
		// One from before hashes were recorded, which turned out to be up
		// to date, is adopted as it is.
		if profilegen.RecordedHash(dir) == "" {
			if err := profilegen.RecordHash(dir); err != nil {
				return profileOutcome{}, err
			}
		}
		return outcome, nil
	}
	note("profile '%s' is out of date: re-composing it from %s", profile, describeFeatures(features))
	if err := replaceProfile(lay, profile, backupName, features); err != nil {
		return profileOutcome{}, err
	}
	return profileOutcome{state: profileUpdated}, nil
}

// sandboxOutOfDate says why the sandbox inst records is out of date, or ""
// when it isn't, on one line.
func sandboxOutOfDate(lay layout.Layout, inst state.Instance) (string, error) {
	why, changes, err := outOfDateChanges(lay, inst)
	if err != nil || changes.none() {
		return why, err
	}
	return why + ": " + changes.inline(), nil
}

// outOfDateChanges says why the sandbox inst records is out of date ("" when it isn't) and, when its record has the parts it
// was built from, what changed in them, for the terminal to list.
func outOfDateChanges(lay layout.Layout, inst state.Instance) (string, kitChanges, error) {
	now, err := kitFingerprint(lay, inst)
	if err != nil {
		return "", kitChanges{}, err
	}
	switch {
	case inst.KitHash == now:
		return "", kitChanges{}, nil
	case inst.KitHash == "":
		return "it was built before vibe kept track of what it was built from", kitChanges{}, nil
	case strings.HasPrefix(inst.KitHash, "2:"):
		return "it was built before vibe wrote the version 3 kits that sbx's agents now need", kitChanges{}, nil
	case !strings.HasPrefix(inst.KitHash, fingerprintVersion):
		return "it was built before vibe kept track of the host's folders it gives a sandbox", kitChanges{}, nil
	case len(inst.KitParts) == 0:
		return "what it's built from has changed (it was built by an older vibe, which didn't record its parts, so what changed can't be named)", kitChanges{}, nil
	default:
		parts, err := kitParts(lay, inst)
		if err != nil {
			return "", kitChanges{}, err
		}
		return "what it's built from has changed", changesBetween(inst.KitParts, parts), nil
	}
}

// noteWhatChanged says lead + why, and, under it, what changed (see kitChanges.listed), coloured on a terminal.
func noteWhatChanged(lead, why string, changes kitChanges) {
	if changes.none() {
		note("%s%s", lead, why)
		return
	}
	note("%s%s:", lead, why)
	plain := changes.listed(func(_, s string) string { return s })
	shown := changes.listed(paint)
	for i := range plain {
		noteAs("  "+plain[i], "  "+shown[i])
	}
}

// rebuildCountdown is how many seconds a session start gives the user to
// skip rebuilding an out-of-date sandbox, or to quit.
const rebuildCountdown = 5

// confirmRebuild counts down to rebuilding a sandbox on the terminal; with
// none, it's rebuilt at once. A variable so tests can stand in for the user.
var confirmRebuild = func() prompt.CountdownAnswer {
	tty, closeFn, ok := ttyRW()
	if !ok {
		return prompt.CountdownGo
	}
	defer closeFn()
	answer, _ := prompt.Countdown(tty, func(left int) string {
		return fmt.Sprintf("rebuilding it in %ds — Enter to go now, s to skip this time, Ctrl-C to quit", left)
	}, rebuildCountdown)
	return answer
}

// rebuild rebuilds the sandbox name for target from its profile, without
// asking anything: what bringing it up to date means. A variable for tests.
var rebuild = func(ctx context.Context, lay layout.Layout, name, target string) error {
	return rebuildSandbox(ctx, lay, cliargs.Args{Force: true}, name, target, true, false)
}

// autoUpdate brings the profile and sandbox a session is about to start
// up to date, unless --no-auto-update or 'autoUpdate: false' says not to.
// What it can't update is warned about and the session goes on; it fails
// only when the user quits, or a rebuild it started fails.
func autoUpdate(lay layout.Layout, args cliargs.Args, name, target string) error {
	inst, found, err := state.Load(lay.Home, name)
	if args.NoAutoUpdate {
		// The way out of updating must not depend on the sandbox's record being
		// readable: the profile's README is looked to if it can be, and that is all.
		if err == nil && found && lay.ProfileExists(inst.Profile) {
			ensureReadme(lay, inst.Profile)
		}
		return nil
	}
	if err != nil || !found || !lay.ProfileExists(inst.Profile) {
		return err
	}
	ensureReadme(lay, inst.Profile)
	merged, err := loadSettings(lay, inst.Profile)
	if err != nil {
		return err
	}
	if merged.AutoUpdate != nil && !*merged.AutoUpdate {
		return nil
	}
	outcome, err := updateProfile(lay, inst.Profile, name)
	if err != nil {
		note("WARNING: couldn't bring profile '%s' up to date, so sandbox '%s' is left as it is: %s", inst.Profile, name, err)
		return nil
	}
	if outcome.needsYou() {
		note("WARNING: profile '%s' wasn't brought up to date: %s", inst.Profile, outcome.why)
	}
	why, changes, err := outOfDateChanges(lay, inst)
	if err != nil {
		note("WARNING: couldn't tell whether sandbox '%s' is up to date, so it's left as it is: %s", name, err)
		return nil
	}
	if why == "" {
		recordPartsOfCurrent(lay, inst)
		return nil
	}
	noteWhatChanged(fmt.Sprintf("sandbox '%s' is out of date: ", name), why, changes)
	if headlessHere != nil {
		note("  it isn't rebuilt while the headless vibe (%s) is using it — 'vibe --restart' here ends that vibe and brings the sandbox up to date", pidList(headlessHere))
		return nil
	}
	switch confirmRebuild() {
	case prompt.CountdownQuit:
		return fmt.Errorf("quit — sandbox '%s' left as it is ('vibe --no-auto-update' starts it without updating it)", name)
	case prompt.CountdownSkip:
		note("starting sandbox '%s' as it is — 'vibe -r' rebuilds it", name)
		return nil
	}
	note("rebuilding sandbox '%s' to bring it up to date", name)
	return rebuild(context.Background(), lay, name, target)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// updateTally counts what --update-sandboxes did.
type updateTally struct {
	updated, current, skipped int
	failed                    []string
}

// confirmUpdate asks once whether to go ahead with what --update-sandboxes
// listed: rebuilding is destructive, so only -f goes ahead unasked (and with
// no terminal, it's refused, saying to add -f). Yes is the default, as
// --update-sandboxes asked for this. A variable so tests can stand in for
// the user.
var confirmUpdate = func(force bool) bool {
	return confirmDefault(force, true, "Re-compose and rebuild these? A rebuilt sandbox keeps its agent's memories, but not what was installed in it by hand.")
}

// pendingUpdates lists, for the user to confirm, what bringing inv up to
// date looks like it will do: the profiles to re-compose, and the sandboxes
// to rebuild, being out of date or built from one of those profiles.
func pendingUpdates(inv inventory) []string {
	var lines []string
	stale := map[string]bool{}
	for _, p := range inv.profiles {
		if p.exists && !p.bundled && p.standing.state == profileOutOfDate {
			stale[p.name] = true
			lines = append(lines, fmt.Sprintf("profile '%s': re-composed from %s (backed up first)", p.name, describeFeatures(p.features)))
		}
	}
	for _, p := range inv.profiles {
		for _, s := range p.sandboxes {
			if !s.inSbx || s.folderGone || s.attached {
				continue
			}
			switch {
			case s.outOfDate != "":
				lines = append(lines, fmt.Sprintf("sandbox '%s': rebuilt (%s)", s.inst.Name, s.outOfDate))
			case stale[p.name]:
				lines = append(lines, fmt.Sprintf("sandbox '%s': rebuilt if its profile's re-composing changes it", s.inst.Name))
			}
		}
	}
	return lines
}

// reportOutOfDate says, after an install (an upgrade's included), which
// profiles and sandboxes the vibe just installed takes as out of date, and
// what to do about them, so none is left on what it was built with
// unnoticed. With no sandboxes yet (a first install) it says nothing; when
// sbx can't say what it has, it says it couldn't check.
func reportOutOfDate(lay layout.Layout) {
	instances, err := state.List(lay.Home)
	if err != nil || len(instances) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	inv, err := gatherInventory(ctx, lay)
	if err != nil {
		note("%s", outOfDateUnchecked(err))
		return
	}
	pending := pendingUpdates(inv)
	if len(pending) == 0 {
		note("your sandboxes are up to date")
		return
	}
	note("out of date with this vibe:")
	for _, line := range pending {
		note("  %s", line)
	}
	note("'vibe --update-sandboxes' brings them up to date now (it lists them and asks first); " +
		"otherwise each is brought up to date when its next session starts, unless autoUpdate is off")
}

// outOfDateUnchecked says that which sandboxes are out of date couldn't be checked (err), and what to do: when sbx isn't signed
// in to Docker (its sign-in expired, which sbx blames on the network), signing it in, not sbx's own words.
func outOfDateUnchecked(err error) string {
	if signin.Docker(err.Error(), err, false).State == signin.SignedOut {
		return "couldn't check which sandboxes are out of date: sbx isn't signed in to Docker (or its sign-in has expired) — run 'sbx login', then 'vibe --update-sandboxes' checks, and asks before changing anything"
	}
	return fmt.Sprintf("couldn't check which sandboxes are out of date (%s) — 'vibe --update-sandboxes' checks, and asks before changing anything", err)
}

// doUpdateSandboxes is --update-sandboxes: every profile in ~/.vibe, then
// every sandbox vibe has a record of, brought up to date. A sandbox with a
// vibe attached is left for its next session start, and each rebuilt one is
// left running or stopped as it was. No session is started. What it will do
// is listed and asked about first, unless force (-f).
func doUpdateSandboxes(lay layout.Layout, force bool) error {
	inv, err := gatherInventory(context.Background(), lay)
	if err != nil {
		return fmt.Errorf("can't tell which sandboxes sbx has, so nothing was updated: %w", err)
	}
	if pending := pendingUpdates(inv); len(pending) > 0 {
		note("this updates:")
		for _, line := range pending {
			note("  %s", line)
		}
		if !confirmUpdate(force) {
			return fmt.Errorf("aborted — nothing changed")
		}
	}

	var tally updateTally
	for _, p := range inv.profiles {
		if !p.exists || p.bundled {
			continue
		}
		backupName := p.name
		if len(p.sandboxes) > 0 {
			backupName = p.sandboxes[0].inst.Name
		}
		outcome, err := updateProfile(lay, p.name, backupName)
		switch {
		case err != nil:
			note("FAILED: profile '%s': %s", p.name, err)
			tally.failed = append(tally.failed, "profile '"+p.name+"'")
		case outcome.state == profileCurrent:
			note("profile '%s' is up to date", p.name)
			tally.current++
		case outcome.state == profileUpdated:
			tally.updated++
		case outcome.needsYou():
			note("WARNING: profile '%s' skipped: %s", p.name, outcome.why)
			tally.skipped++
		default:
			note("profile '%s' skipped: %s", p.name, outcome.why)
			tally.skipped++
		}
	}

	for _, p := range inv.profiles {
		for _, s := range p.sandboxes {
			name := s.inst.Name
			switch {
			case !s.inSbx:
				note("sandbox '%s' skipped: sbx has no sandbox by that name any more", name)
				tally.skipped++
				continue
			case s.folderGone:
				note("sandbox '%s' skipped: %s", name, folderGone(s.inst.Target))
				tally.skipped++
				continue
			case s.attached:
				note("sandbox '%s' skipped: a vibe is attached to it, so it's brought up to date when its next session starts", name)
				tally.skipped++
				continue
			}
			// Asked afresh by updateSandbox: its profile may have just been
			// re-composed.
			switch updated, err := updateSandbox(context.Background(), lay, s.inst, s.running); {
			case err != nil:
				note("FAILED: sandbox '%s': %s", name, err)
				tally.failed = append(tally.failed, "sandbox '"+name+"'")
			case updated:
				tally.updated++
			default:
				tally.current++
			}
		}
	}
	return tally.report()
}

// report says what was done, failing when anything failed.
func (t updateTally) report() error {
	note("")
	note("updated %d, already up to date %d, skipped %d, failed %d", t.updated, t.current, t.skipped, len(t.failed))
	if len(t.failed) > 0 {
		return fmt.Errorf("couldn't bring %s up to date — see above", strings.Join(t.failed, ", "))
	}
	return nil
}

// updateSandbox rebuilds the sandbox inst records if it's out of date,
// saying whether it was, and leaves it running or stopped as it was.
func updateSandbox(ctx context.Context, lay layout.Layout, inst state.Instance, wasRunning bool) (updated bool, err error) {
	why, err := sandboxOutOfDate(lay, inst)
	if err != nil {
		return false, err
	}
	if why == "" {
		note("sandbox '%s' is up to date", inst.Name)
		return false, nil
	}
	note("sandbox '%s' is out of date (%s): rebuilding it", inst.Name, why)
	return true, rebuildAsItWas(ctx, lay, inst, wasRunning)
}

// rebuildAsItWas rebuilds the sandbox inst records and leaves it running or
// stopped as it was. Its folder is held meanwhile, so that a vibe started
// there knows.
func rebuildAsItWas(ctx context.Context, lay layout.Layout, inst state.Instance, wasRunning bool) error {
	session, err := running.Hold(lay.Home, inst.Target, fmt.Sprintf("rebuilding sandbox '%s'", inst.Name))
	if err != nil {
		return err
	}
	defer session.Release()
	if err := rebuild(ctx, lay, inst.Name, inst.Target); err != nil {
		return err
	}
	if wasRunning {
		if !startRebuilt(context.Background(), inst.Name) {
			return fmt.Errorf("rebuilt, but couldn't start it again, as it was running before — 'sbx ls' shows its state")
		}
	} else if err := stopRebuilt(context.Background(), inst.Name); err != nil {
		return fmt.Errorf("rebuilt, but couldn't stop it again, as it was stopped before: %w", err)
	}
	return nil
}

// startRebuilt and stopRebuilt put a rebuilt sandbox back as it was;
// variables for tests.
var (
	startRebuilt = sbxrun.Start
	stopRebuilt  = sbxrun.StopQuiet
)
