package main

import (
	"context"
	"strings"
)

// createOnceMore runs create (sbx making sandbox name) and, when it fails, says plainly that the failure is sbx's: the log
// showed sbx's own words (an image it couldn't unpack, on Windows 2026-12-09) and then vibe's, which read as vibe's trouble. A
// failure that left no sandbox behind is tried once more, saying so, as some (an image unpacked badly, a download cut short)
// pass on a second try; once only, as one that is the profile's own fails the same each time. A create cut short by its
// caller, or that left a sandbox (or of which sbx can't say), isn't tried again: a second create would collide with it.
func createOnceMore(ctx context.Context, name string, create func() error) error {
	err := create()
	if err == nil || ctx.Err() != nil {
		return err
	}
	note("sbx couldn't create sandbox '%s'%s: the error above is sbx's own%s", name, createFailureCause(err), rebootAdvice())
	// With a restart pending a second try fails the same way, a screenful more to scroll past the banner.
	if sayIfRestartPending() {
		return err
	}
	if there, existsErr := sandboxExists(name); existsErr != nil || there {
		return err
	}
	note("  trying once more: sbx left no sandbox behind, and failures like this one can pass on a second try")
	if err = create(); err == nil || ctx.Err() != nil {
		return err
	}
	note("sbx failed again creating sandbox '%s'%s%s", name, createFailureCause(err), rebootAdvice())
	sayIfRestartPending()
	return err
}

// createFailureCause is what an sbx create failure means, in words a person knows, where vibe knows sbx's: "" otherwise, rather
// than a guess.
func createFailureCause(err error) string {
	said := err.Error()
	if strings.Contains(said, "unpacking image") || strings.Contains(said, "failed to extract layer") {
		// A disk too full to install sbx's upgrade was behind the one seen (Windows VM, 2026-12-09).
		return " (Docker couldn't unpack the agent's image: a disk short of space is one cause, so look at the free space where Docker keeps its images)"
	}
	return ""
}
