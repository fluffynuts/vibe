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
	if !sbxrun.SshConfigured(host) {
		return fmt.Errorf("no ssh configuration for %s\n"+
			"(checked ~/.ssh/config and everything it Includes, via 'ssh -G')\n"+
			"Run 'sbx setup ssh' once on this machine.", host)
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
