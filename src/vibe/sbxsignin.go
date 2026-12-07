package main

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	if errors.Is(err, sbxrun.ErrStaleSignIn) {
		// A clock that is off makes every token look expired on arrival, in the same words: signing out wouldn't mend it,
		// and would stop the sandboxes.
		if off := s.clock(); off != "" {
			s.explain("  " + off)
			return false
		}
		// sbx can't sign in over an expired sign-in it still holds, and says nothing of the way out (docker/sbx-releases
		// issue #958): signing out first clears it.
		s.explain("  sbx still holds an expired sign-in, which it can't sign in over (docker/sbx-releases issue #958): signing out first, which stops any sandboxes running, then signing in again")
		if err = s.logout(); err == nil {
			err = s.login()
		}
	}
	if err != nil {
		s.say(fmt.Sprintf("  WARNING: sbx login failed (%s). Run it again by hand: sbx login", err))
		return false
	}
	// Whether it took is asked of sbx, not taken from its having exited.
	out, err := s.recheck(ctx)
	if signin.Docker(out, err, ctx.Err() != nil).State == signin.SignedIn {
		s.say("  signed in to Docker")
		return true
	}
	s.say("  WARNING: sbx login finished, but sbx still isn't signed in. Run it again by hand: sbx login")
	return false
}
