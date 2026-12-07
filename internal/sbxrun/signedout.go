package sbxrun

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
)

// SignIn, when set, has the user sign sbx in to Docker, on the terminal, and says whether it was done. vibe sets it for a
// command run on a terminal (and not with -f), and clears it before the page or a terminal session share the process: nobody
// is to be asked over either.
var SignIn func() bool

// signInOffered is whether this process has offered the sign-in: it is offered once, so nobody is asked round and round.
var signInOffered atomic.Bool

// OfferSignIn offers SignIn, the first time it is asked for in this process, and says whether sbx was signed in.
func OfferSignIn() bool {
	signIn := SignIn
	if signIn == nil || !signInOffered.CompareAndSwap(false, true) {
		return false
	}
	return signIn()
}

// sbxSignedOut says whether what sbx printed says that it isn't signed in to Docker, or that the sign-in it holds has expired,
// which only signing in mends. "Docker" is in it so that a sandbox program's own talk of signing in isn't taken for sbx's.
func sbxSignedOut(said string) bool {
	lower := strings.ToLower(said)
	return strings.Contains(lower, "not signed in to docker") ||
		(strings.Contains(lower, "failed to refresh token") && strings.Contains(lower, "token is expired"))
}

// againAfterSignIn runs attempt, which runs one sbx command and gives what it printed. When that says sbx isn't signed in to
// Docker, the sign-in is offered (OfferSignIn) and, once made, attempt is run once more: try, fail, mend, try again, once. A
// second failure says that the sign-in was made, so that nobody goes round again. The second run has what is left of the
// first's context: one with a short deadline can run out while the user signs in, which is said as its failure.
func againAfterSignIn(attempt func() (said string, err error)) error {
	said, err := attempt()
	if err == nil || !sbxSignedOut(said) || !OfferSignIn() {
		return err
	}
	if _, err = attempt(); err != nil {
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
	if SignIn == nil {
		return os.Stderr
	}
	return watching(os.Stderr, seen)
}
