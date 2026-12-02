package main

import "strings"

// runningWork is what agreeToChange and clearToChange need of the sandboxes and vibes running,
// and of the user: apart, so that tests can stand in for them.
type runningWork struct {
	// find is what runs now (see findRunning); stop stops it (see stopRunning).
	find func() (stopAllPlan, error)
	stop func(stopAllPlan) error
	// ask asks a yes/no question, no being the answer to just pressing enter.
	ask func(question string) bool
}

func realRunningWork(vibeHome string) runningWork {
	return runningWork{
		find: func() (stopAllPlan, error) { return findRunning(vibeHome) },
		stop: func(p stopAllPlan) error { return stopRunning(vibeHome, p) },
		ask:  func(question string) bool { return confirmDefault(false, false, question) },
	}
}

// Changing sbx restarts its daemon, which pulls every running sandbox from under it, and a restart with sandboxes running has
// been seen to hang; going back on vibe changes the files running vibes use. So whatever --stop-all would stop is stopped first,
// as it would be (vibes ending, their agents' memories saved): with -f (force) unasked, else once the user says so (canAsk:
// there is a terminal to ask on). The user is asked twice: before anything is downloaded (agreeToChange), so that nothing is
// downloaded for a change they won't have, and again just before the change (clearToChange), as time has passed and something
// may have started meanwhile; what runs is only stopped then, so it isn't down for the download too.

// agreeToChange is the first look, before anything is downloaded: what runs now, and whether the user agrees to stop it for
// what is named (Docker SBX, or vibe) to be changed. agreed is what they agreed to stop; ok says whether the change may go
// ahead. Nothing is stopped yet.
func agreeToChange(w runningWork, what string, force, canAsk bool) (agreed map[string]bool, ok bool, err error) {
	plan, err := w.find()
	if err != nil {
		return nil, false, err
	}
	if len(plan.names) == 0 {
		return nil, true, nil
	}
	note("%s can't be changed while sandboxes run, and these are running: %s", what, plan.describe())
	switch {
	case force:
		note("they are stopped (-f) once the download is done, just before %s is installed, as 'vibe --stop-all' does", what)
	case !canAsk:
		note("there is no terminal to ask on whether to stop them, so they are left running and nothing is downloaded; -f stops them first")
		return nil, false, nil
	case !w.ask("Download " + what + ", and stop them all just before it's installed, as 'vibe --stop-all' does (their vibes end, saving their agents' memories)? You'll be asked again then"):
		note("left running, and nothing downloaded for it: stop them ('vibe --stop-all') and run this again to change %s", what)
		return nil, false, nil
	}
	agreed = map[string]bool{}
	for _, name := range plan.names {
		agreed[name] = true
	}
	return agreed, true, nil
}

// clearToChange is the second look, once what is named is downloaded and just before it is changed: what runs now is said
// (what started since the first look, agreed, pointed out), and asked about again, as the user may want to finish something
// first: stopped once they say so (with -f, unasked); said no to, nothing is stopped and what is named is left as it is.
func clearToChange(w runningWork, what string, agreed map[string]bool, force, canAsk bool) (bool, error) {
	plan, err := w.find()
	if err != nil {
		return false, err
	}
	if len(plan.names) == 0 {
		return true, nil
	}
	var since []string
	for _, name := range plan.names {
		if !agreed[name] {
			since = append(since, name)
		}
	}
	said := plan.describe()
	if len(since) > 0 && len(agreed) > 0 {
		said += " (started since you were asked: " + strings.Join(since, ", ") + ")"
	}
	note("%s is downloaded, and these are running: %s", what, said)
	switch {
	case force:
		note("stopping them first (-f), as 'vibe --stop-all' does")
	case !canAsk:
		note("there is no terminal to ask on whether to stop them, so %s is left as it is; -f stops them first", what)
		return false, nil
	case !w.ask("Stop them now and install " + what + ", as 'vibe --stop-all' does (their vibes end, saving their agents' memories)?"):
		note("left running, and %s left as it is: stop them ('vibe --stop-all') and run this again", what)
		return false, nil
	}
	if err := w.stop(plan); err != nil {
		return false, err
	}
	return true, nil
}
