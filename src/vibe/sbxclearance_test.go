package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// fakeRunning stands in for the sandboxes and vibes running, and the user
// asked whether to stop them.
type fakeRunning struct {
	plan    stopAllPlan
	listErr error
	stopErr error
	answer  bool
	asked   []string
	stopped []string
}

func (f *fakeRunning) work() runningWork {
	return runningWork{
		find: func() (stopAllPlan, error) { return f.plan, f.listErr },
		stop: func(p stopAllPlan) error {
			f.stopped = append(f.stopped, p.names...)
			return f.stopErr
		},
		ask: func(question string) bool {
			f.asked = append(f.asked, question)
			return f.answer
		},
	}
}

func runningPlan(names ...string) stopAllPlan {
	return stopAllPlan{names: names, sleeping: map[string]bool{}}
}

func TestWithNothingRunningNothingIsAskedOrStopped(t *testing.T) {
	f := &fakeRunning{}
	agreed, ok, err := agreeToChange(f.work(), "Docker SBX", false, true)
	if !ok || err != nil || len(f.asked) != 0 {
		t.Fatalf("agreeToChange = %v, %v; asked %q; want clear, nothing asked", ok, err, f.asked)
	}
	if ok, err := clearToChange(f.work(), "Docker SBX", agreed, false, true); !ok || err != nil || len(f.stopped) != 0 {
		t.Errorf("clearToChange = %v, %v; stopped %q; want clear, nothing stopped", ok, err, f.stopped)
	}
}

// The user is asked before anything is downloaded, and again just before the change (time has passed): what runs is only
// stopped then.
func TestWhatRunsIsAskedAboutFirstAndStoppedOnlyBeforeTheChange(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a", "b"), answer: true}
	var agreed map[string]bool
	var ok bool
	var err error
	said := stderrOf(t, func() { agreed, ok, err = agreeToChange(f.work(), "Docker SBX", false, true) })
	if !ok || err != nil || len(f.asked) != 1 || len(f.stopped) != 0 {
		t.Fatalf("agreeToChange = %v, %v; asked %q, stopped %q; want asked once, nothing stopped yet", ok, err, f.asked, f.stopped)
	}
	if !strings.Contains(said, "a, b") {
		t.Errorf("said %q; want it to name what runs", said)
	}
	if ok, err := clearToChange(f.work(), "Docker SBX", agreed, false, true); !ok || err != nil || len(f.asked) != 2 || !reflect.DeepEqual(f.stopped, []string{"a", "b"}) {
		t.Errorf("clearToChange = %v, %v; asked %q, stopped %q; want asked again, then a and b stopped", ok, err, f.asked, f.stopped)
	}
}

func TestNothingIsStoppedWhenTheUserSaysNo(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a"), answer: false}
	var ok bool
	var err error
	said := stderrOf(t, func() { _, ok, err = agreeToChange(f.work(), "Docker SBX", false, true) })
	if ok || err != nil || len(f.stopped) != 0 {
		t.Errorf("agreeToChange = %v, %v, stopped %q; want not clear, nothing stopped", ok, err, f.stopped)
	}
	if !strings.Contains(said, "vibe --stop-all") || !strings.Contains(said, "nothing downloaded") {
		t.Errorf("said %q; want it to say nothing is downloaded, and how to stop them and go on", said)
	}
}

// Asked again before the change, the user is told what started during the download; said no to, nothing is stopped.
func TestWhatStartedDuringTheDownloadIsAskedAbout(t *testing.T) {
	for _, answer := range []bool{true, false} {
		f := &fakeRunning{plan: runningPlan("a"), answer: true}
		agreed, _, _ := agreeToChange(f.work(), "Docker SBX", false, true)
		f.plan, f.answer, f.asked = runningPlan("a", "c"), answer, nil
		var ok bool
		said := stderrOf(t, func() { ok, _ = clearToChange(f.work(), "Docker SBX", agreed, false, true) })
		if len(f.asked) != 1 || !strings.Contains(said, "started since you were asked: c") {
			t.Errorf("answer %v: asked %q, said %q; want asked again, c pointed out as new", answer, f.asked, said)
		}
		switch {
		case answer && (!ok || !reflect.DeepEqual(f.stopped, []string{"a", "c"})):
			t.Errorf("said yes: clear %v, stopped %q; want a and c stopped", ok, f.stopped)
		case !answer && (ok || len(f.stopped) != 0):
			t.Errorf("said no: clear %v, stopped %q; want nothing stopped, not clear", ok, f.stopped)
		}
	}
}

// -f stops them unasked, once downloaded.
func TestForceStopsUnasked(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a")}
	agreed, ok, err := agreeToChange(f.work(), "Docker SBX", true, false)
	if !ok || err != nil || len(f.asked) != 0 || len(f.stopped) != 0 {
		t.Fatalf("agreeToChange -f = %v, %v; asked %q, stopped %q", ok, err, f.asked, f.stopped)
	}
	f.plan = runningPlan("a", "b")
	if ok, err := clearToChange(f.work(), "Docker SBX", agreed, true, false); !ok || err != nil || len(f.asked) != 0 || !reflect.DeepEqual(f.stopped, []string{"a", "b"}) {
		t.Errorf("clearToChange -f = %v, %v; asked %q, stopped %q; want a and b stopped unasked", ok, err, f.asked, f.stopped)
	}
}

// With no terminal to ask on, and no -f, nobody's sandboxes are stopped, and nothing is downloaded for it.
func TestWithNoTerminalNothingIsStopped(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a"), answer: true}
	var ok bool
	var err error
	said := stderrOf(t, func() { _, ok, err = agreeToChange(f.work(), "Docker SBX", false, false) })
	if ok || err != nil || len(f.asked) != 0 || len(f.stopped) != 0 {
		t.Errorf("agreeToChange with no terminal = %v, %v; asked %q, stopped %q; want not clear, nothing asked or stopped", ok, err, f.asked, f.stopped)
	}
	if !strings.Contains(said, "-f") {
		t.Errorf("said %q; want it to say -f would stop them", said)
	}
}

func TestClearToChangeSaysWhenStoppingFails(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a"), answer: true, stopErr: errors.New("could not stop: a")}
	ok, err := clearToChange(f.work(), "Docker SBX", map[string]bool{"a": true}, false, true)
	if ok || err == nil || !strings.Contains(err.Error(), "could not stop: a") {
		t.Errorf("clearToChange = %v, %v; want not clear, and why", ok, err)
	}
}

func TestAgreeToChangeSaysWhenSbxCantBeAsked(t *testing.T) {
	f := &fakeRunning{listErr: errors.New("sbx ls broke")}
	_, ok, err := agreeToChange(f.work(), "Docker SBX", true, true)
	if ok || err == nil || !strings.Contains(err.Error(), "sbx ls broke") || len(f.stopped) != 0 {
		t.Errorf("agreeToChange = %v, %v, stopped %q; want not clear, and why", ok, err, f.stopped)
	}
}

// Said no to the second time, nothing is stopped and sbx is left as it is, though the user agreed the first time.
func TestTheSecondAskCanSayNo(t *testing.T) {
	f := &fakeRunning{plan: runningPlan("a"), answer: true}
	agreed, _, _ := agreeToChange(f.work(), "Docker SBX", false, true)
	f.answer = false
	if ok, err := clearToChange(f.work(), "Docker SBX", agreed, false, true); ok || err != nil || len(f.stopped) != 0 || len(f.asked) != 2 {
		t.Errorf("clearToChange = %v, %v; asked %q, stopped %q; want asked again, nothing stopped, not clear", ok, err, f.asked, f.stopped)
	}
}
