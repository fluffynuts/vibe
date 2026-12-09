package main

import (
	"fmt"
	"os"

	"vibe/internal/running"
	"vibe/internal/sbxrun"
)

func doSsh(vibeHome, name, target string) error {
	if exists, err := sbxrun.Exists(name); err != nil {
		return err
	} else if !exists {
		return fmt.Errorf("no sandbox named '%s' for %s — run vibe first", name, target)
	}
	host := name + ".sbx"
	if err := ensureSshSetUp(host); err != nil {
		return err
	}
	note("connecting to %s", host)
	// Recorded while open, so that what would cut it off (a restart for a new sign-in) says so first.
	shell, err := running.OpenShell(vibeHome, target)
	if err != nil {
		note("WARNING: couldn't record this shell, so a restart of the sandbox from its page won't know to wait for it: %s", err)
	}
	code, err := sbxrun.Ssh(host)
	shell.Release()
	if err != nil {
		return err
	}
	os.Exit(code)
	return nil
}

// sshConfigured and setUpSbxSsh are sbxrun's, apart for tests.
var (
	sshConfigured = sbxrun.SshConfigured
	setUpSbxSsh   = sbxrun.SetUpSsh
)

// ensureSshSetUp makes ssh know host, running 'sbx setup ssh' when it doesn't: a machine whose sbx was (re)installed apart from
// vibe has none, and vibe -c only said to run it (a Windows VM, 2026-12-09). sbx says it is safe to run again.
func ensureSshSetUp(host string) error {
	if sshConfigured(host) {
		return nil
	}
	note("ssh doesn't know %s yet, as sbx hasn't set it up on this machine: running 'sbx setup ssh' (once)", host)
	if err := setUpSbxSsh(); err != nil {
		return fmt.Errorf("%w\nRun 'sbx setup ssh' yourself, then try again", err)
	}
	if !sshConfigured(host) {
		return fmt.Errorf("no ssh configuration for %s, even after 'sbx setup ssh'\n"+
			"(checked ~/.ssh/config and everything it Includes, via 'ssh -G')\n"+
			"Run 'sbx setup ssh' yourself, and look at what it says.", host)
	}
	return nil
}
