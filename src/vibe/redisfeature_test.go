package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// runRedisInstall runs the redis feature's install step with stand-ins: sudo records what it is asked (in order), getent
// answers whether the adm group is there, and groupadd's answer for gid 4 is as given.
func runRedisInstall(t *testing.T, admThere, gid4Taken bool) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the step is for a Linux sandbox: it needs /bin/sh")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	taken := "0"
	if gid4Taken {
		taken = "1"
	}
	write("sudo", `echo "$*" >>`+calls+`
case "$*" in *"--gid 4"*) exit `+taken+`;; esac
exit 0
`)
	if admThere {
		write("getent", "echo adm:x:4:\nexit 0\n")
	} else {
		write("getent", "exit 2\n")
	}
	for _, tool := range []string{"date"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	script := filepath.Join(repoRoot(t), "library", "redis", "install-scripts", "01-install-redis-server")
	cmd := exec.Command("/bin/sh", script)
	cmd.Env = []string{"PATH=" + dir, "REDIS_SETUP_LOG=" + filepath.Join(dir, "log")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the step failed: %v\n%s", err, out)
	}
	recorded, _ := os.ReadFile(calls)
	return string(recorded)
}

// Debian's redis-server gives its log folder to the adm group (chown redis:adm), which the image hasn't: without it the package
// was left half-configured, with no /etc/redis/redis.conf, so start-redis couldn't start it (an agent found it so). The step makes
// the group first, Debian's gid 4, or another if 4 is taken.
func TestTheRedisStepMakesTheAdmGroupBeforeInstalling(t *testing.T) {
	calls := strings.Split(strings.TrimSpace(runRedisInstall(t, false, false)), "\n")
	if len(calls) != 2 || calls[0] != "groupadd --system --gid 4 adm" || !strings.Contains(calls[1], "apt-get") {
		t.Fatalf("sudo was asked %q: want the group made, then the install", calls)
	}
}

func TestTheRedisStepMakesTheAdmGroupWithAnotherGidWhenFourIsTaken(t *testing.T) {
	calls := strings.Split(strings.TrimSpace(runRedisInstall(t, false, true)), "\n")
	if len(calls) != 3 || calls[1] != "groupadd --system adm" || !strings.Contains(calls[2], "apt-get") {
		t.Fatalf("sudo was asked %q", calls)
	}
}

func TestTheRedisStepLeavesAnAdmGroupThereAlone(t *testing.T) {
	calls := strings.Split(strings.TrimSpace(runRedisInstall(t, true, false)), "\n")
	if len(calls) != 1 || !strings.Contains(calls[0], "apt-get") {
		t.Fatalf("sudo was asked %q", calls)
	}
}
