package sbxrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// signIn, when set (SetSignIn), has the user sign sbx in to Docker, on the terminal, and says whether it was done. vibe sets it
// for a command run on a terminal (and not with -f), and clears it before the page or a terminal session share the process:
// nobody is to be asked over either. Set from one goroutine and read from others, so it is held atomically.
var signIn atomic.Pointer[func() bool]

// SetSignIn sets (nil: clears) how a sign-in is offered.
func SetSignIn(offer func() bool) {
	if offer == nil {
		signIn.Store(nil)
		return
	}
	signIn.Store(&offer)
}

// CanOfferSignIn says whether a sign-in can be offered now.
func CanOfferSignIn() bool { return signIn.Load() != nil }

// signInOffer is this process's one offer of the sign-in: the first command to need it asks, and others needing it meanwhile
// (run side by side) wait for its answer and share it. Once it has been answered it isn't offered again: a command asking after
// is given that answer (each command runs again only once), so nobody is asked round and round.
var signInOffer struct {
	mu       sync.Mutex
	asking   chan struct{} // closed once answered; nil until asked
	answered bool
	ok       bool
}

// OfferSignIn offers the sign-in, the first time it is needed in this process, and says whether sbx was signed in; a command
// needing it while it is asked waits for, and shares, the answer; one after that is given the answer, without being asked.
func OfferSignIn() bool {
	offer := signIn.Load()
	if offer == nil {
		return false
	}
	signInOffer.mu.Lock()
	switch {
	case signInOffer.answered:
		// Not asked again; but a command that found sbx signed out beside the one that asked, and asks only now, is given the
		// answer: a sign-in made is one it can run again after.
		defer signInOffer.mu.Unlock()
		return signInOffer.ok
	case signInOffer.asking != nil:
		asking := signInOffer.asking
		signInOffer.mu.Unlock()
		<-asking
		signInOffer.mu.Lock()
		defer signInOffer.mu.Unlock()
		return signInOffer.ok
	}
	asking := make(chan struct{})
	signInOffer.asking = asking
	signInOffer.mu.Unlock()
	ok := (*offer)()
	signInOffer.mu.Lock()
	signInOffer.ok, signInOffer.answered = ok, true
	signInOffer.mu.Unlock()
	close(asking)
	return ok
}

// OfferSignInAgain is OfferSignIn where vibe looks at sbx on purpose, again (just before creating a sandbox, after questions
// that may have taken long): a sign-in made earlier in this command, which has lapsed since, is offered again; one declined is
// not asked again; one not yet offered is offered.
func OfferSignInAgain() bool {
	signInOffer.mu.Lock()
	if signInOffer.answered && signInOffer.ok {
		signInOffer.asking, signInOffer.answered, signInOffer.ok = nil, false, false
	}
	signInOffer.mu.Unlock()
	return OfferSignIn()
}

// sbxSignedOut says whether what sbx printed says that it isn't signed in to Docker, or that the sign-in it holds has expired,
// which only signing in mends. "Docker" is in it so that a sandbox program's own talk of signing in isn't taken for sbx's.
func sbxSignedOut(said string) bool {
	lower := strings.ToLower(said)
	return strings.Contains(lower, "not signed in to docker") ||
		(strings.Contains(lower, "failed to refresh token") && strings.Contains(lower, "token is expired"))
}

// againAfterSignIn runs attempt with ctx: one sbx command, giving what it printed. When that says sbx isn't signed in to Docker,
// the sign-in is offered (OfferSignIn) and, once made, attempt is run once more: try, fail, mend, try again, once. A second
// failure says that the sign-in was made, so that nobody goes round again. The second run is given as long as the first had
// (ctx's deadline is how long sbx may take, not how long a person takes to sign in), and is still ended when ctx is
// cancelled; a ctx cancelled during the sign-in isn't run again, and says so.
func againAfterSignIn(ctx context.Context, attempt func(ctx context.Context) (said string, err error)) error {
	deadline, timed := ctx.Deadline()
	allowance := time.Until(deadline)
	said, err := attempt(ctx)
	if err == nil || !sbxSignedOut(said) || !OfferSignIn() {
		return err
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("sbx is signed in to Docker now, but this was cancelled during the sign-in, so it wasn't run again: run it again")
	}
	again := ctx
	if timed {
		var cancel context.CancelFunc
		again, cancel = context.WithTimeout(context.WithoutCancel(ctx), allowance)
		defer cancel()
		// Still ended by the caller's cancelling, as the first run was; not by the deadline the sign-in used up.
		defer context.AfterFunc(ctx, func() {
			if errors.Is(ctx.Err(), context.Canceled) {
				cancel()
			}
		})()
	}
	if _, err = attempt(again); err != nil {
		return fmt.Errorf("sbx was signed in to Docker and the command run again, but it failed again: %w", err)
	}
	return nil
}

// failedCode is a command's exit code as an error, for againAfterSignIn: commands on the terminal say how they ended by it.
type failedCode int

func (c failedCode) Error() string { return fmt.Sprintf("sbx ended with exit code %d", int(c)) }

// watching is w, keeping the end of what passes through it in seen.
func watching(w io.Writer, seen *tail) io.Writer { return io.MultiWriter(w, seen) }

// terminalStderr is what sbx run on the terminal is given as its stderr: the terminal itself, unless a sign-in can be offered,
// when what it says is also kept in seen, to tell a signed-out sbx by. A pipe can change what sbx (and the agent's terminal
// program it attaches) make of the terminal, so it is only put there when it can be of use.
func terminalStderr(seen *tail) io.Writer {
	if !CanOfferSignIn() {
		return os.Stderr
	}
	return watching(os.Stderr, seen)
}
