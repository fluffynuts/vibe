package main

import (
	"vibe/internal/companion"
	"vibe/internal/sbxrun"
)

// servePage serves a page (a sandbox's, or the Profiles page). From then on the page asks sbx on its own, from its requests, so
// nobody is offered a sign-in on the terminal (see sbxrun.SignIn): sbx's menu would appear there from a request, and hold it.
func servePage(cfg companion.Config) (*companion.Server, error) {
	sbxrun.SignIn = nil
	return companion.Start(cfg)
}
