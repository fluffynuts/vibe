package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"vibe/internal/pathresolve"
	"vibe/internal/running"
	"vibe/internal/sbxrun"
	"vibe/internal/signin"
)

// sbxSignInSteps are what the sign-in step does to the machine, apart so that tests can answer for it.
type sbxSignInSteps struct {
	choose func(question string, labels []string, def int) (int, bool)
	// login runs sbx login on the terminal, until the user has confirmed the code in their browser.
	login func() error
	// logout signs sbx out without asking, which clears an expired sign-in it can't sign in over.
	logout func() error
	// recheck is what `sbx ls` printed afterwards, and its error.
	recheck func(ctx context.Context) (string, error)
	say     func(line string)
	// explain says a line that must stand out from sbx's own output around it: what vibe is doing for the user, and why.
	explain func(line string)
	// clock says what is wrong with this machine's clock, or "" when it is right or can't be checked.
	clock func() string
	// running names the vibe sessions on this machine, which signing sbx out (stopping every sandbox) would end.
	running func() []string
}

// realSbxSignInSteps are the terminal's, and sbx's, answers to the sign-in offer.
func realSbxSignInSteps() sbxSignInSteps {
	return sbxSignInSteps{
		choose:  chooseFrom,
		login:   sbxrun.Login,
		logout:  sbxrun.Logout,
		recheck: func(ctx context.Context) (string, error) { return probeWithin(ctx, "ls") },
		say:     func(line string) { note("%s", line) },
		explain: func(line string) { noteAs(line, paint(colorQuestion, line)) },
		clock:   clockWarning,
		running: func() []string { return vibeSessions(running.Anywhere(vibeHomeDir())) },
	}
}

// signInOnTheTerminal is the sign-in offered (sbxrun.SetSignIn) for a command run on a terminal: the sign-in offered, with as long as a browser sign-in
// takes.
func signInOnTheTerminal() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return offerSbxSignIn(ctx, realSbxSignInSteps())
}

// offerSbxSignIn offers to sign sbx in to Docker, which it isn't, with the terminal as sbx's own command has it: an
// address, a code, and a wait. It says whether sbx is signed in after.
func offerSbxSignIn(ctx context.Context, s sbxSignInSteps) bool {
	byHand := "  not signed in to Docker: sbx can't be used until you are. Run: sbx login"
	labels := []string{
		"yes: sign in now (it shows an address and a code to confirm in your browser)",
		"not now: I'll run sbx login myself",
	}
	idx, ok := s.choose("sbx isn't signed in to Docker, which it needs for everything. Sign in now?", labels, 0)
	if !ok || idx != 0 {
		s.say(byHand)
		return false
	}
	err := s.login()
	signedOutFirst := false
	if errors.Is(err, sbxrun.ErrStaleSignIn) {
		// A clock that is off makes every token look expired on arrival, in the same words: signing out wouldn't mend it,
		// and would stop the sandboxes.
		if off := s.clock(); off != "" {
			s.explain("  " + off)
			return false
		}
		// sbx can't sign in over an expired sign-in it still holds, and says nothing of the way out (docker/sbx-releases
		// issue #958): signing out first clears it.
		var yes bool
		if yes, err = s.signOutThenIn("  sbx still holds an expired sign-in, which it can't sign in over (docker/sbx-releases issue #958): signing out first clears it, though that stops every running sandbox"); !yes {
			return false
		}
		signedOutFirst = true
	}
	if err != nil {
		s.say(fmt.Sprintf("  WARNING: sbx login failed (%s). Run it again by hand: sbx login", err))
		return false
	}
	if s.signedIn(ctx) {
		return true
	}
	// sbx can say it signed in and still not be (sbx v0.55 on Windows: "could not refresh sandbox policies in the running
	// daemon", then sbx ls "not signed in to Docker"): signing in again did nothing, signing out first mended it.
	if !signedOutFirst {
		yes := false
		if yes, err = s.signOutThenIn("  sbx says it signed in, but it still isn't signed in: signing out first, then in again, clears that, though it stops every running sandbox"); !yes {
			return false
		}
		if err != nil {
			s.say(fmt.Sprintf("  WARNING: sbx login failed (%s). Run it again by hand: sbx login", err))
			return false
		}
		if s.signedIn(ctx) {
			return true
		}
	}
	s.say("  WARNING: sbx login finished, but sbx still isn't signed in. Run it again by hand: sbx logout (it stops your sandboxes), then sbx login")
	return false
}

// signedIn asks sbx whether it is signed in now, rather than taking it from a sign-in having exited, and says so when it is.
func (s sbxSignInSteps) signedIn(ctx context.Context) bool {
	out, err := s.recheck(ctx)
	if signin.Docker(out, err, ctx.Err() != nil).State == signin.SignedIn {
		s.say("  signed in to Docker")
		return true
	}
	return false
}

// signOutThenIn says why (so as to stand out), then asks whether to sign sbx out and in again, which stops every running
// sandbox: its own question, naming the vibe sessions it would end, its default no when there are any. Told yes, it signs out
// and in, giving the sign-in's error; told no, it says how to do it later, and yes is false.
func (s sbxSignInSteps) signOutThenIn(why string) (yes bool, err error) {
	s.explain(why)
	sessions := s.running()
	question := "Sign sbx out, which stops every running sandbox, then sign in again?"
	def := 0
	if len(sessions) > 0 {
		question = "Sign sbx out, which stops every running sandbox and ends " + strings.Join(sessions, ", ") + ", then sign in again?"
		def = 1
	}
	idx, ok := s.choose(question, []string{
		"yes: sign out, then in again",
		"no: leave it as it is for now",
	}, def)
	if !ok || idx != 0 {
		s.say("  left as it is: when it suits you, run 'sbx logout' (it stops your sandboxes), then 'sbx login'")
		return false, nil
	}
	if err = s.logout(); err == nil {
		err = s.login()
	}
	return true, err
}

// vibeSessions names the vibe sessions among claims (not a hold for a piece of work), by folder and PID, for a question about
// stopping every sandbox.
func vibeSessions(claims []running.FolderClaim) []string {
	var named []string
	for _, c := range claims {
		if c.Work != "" {
			continue
		}
		how := ""
		if c.Headless {
			how = ", headless"
		}
		named = append(named, fmt.Sprintf("vibe in %s%s (PID %d)", pathresolve.Tilde(c.Folder), how, c.PID))
	}
	return named
}
