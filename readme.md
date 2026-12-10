# vibe

Create, start and attach to [Docker Sandboxes](https://github.com/docker/sbx-releases) for
contained agentic coding — driven by **profiles**, so different teams/repos can bring their
own tooling (a .NET + Elasticsearch profile, a Rails profile, whatever a repo needs) without
touching the tool itself. 

It runs on Linux, macOS and Windows — wherever `sbx` does.

Whilst the initial implementation is focused around using Claude within the container,
in theory, any agent supported by sbx can be used.

This software is in alpha state. It works reasonably well for me, but I make no guarantees.

## Requirements

Vibe uses Docker Sandboxes (sbx) under the hood. This immediately sets limitations on
supported installation targets:

1. Linux: just about any distro with kvm enabled
2. Windows: at least windows 11
3. OSX: requires Apple silicon

## Install

vibe needs [Docker Sandboxes (`sbx`)](https://github.com/docker/sbx-releases) installed. Once vibe is
installed, `vibe --install-sbx` installs (or upgrades) it for you, from sbx's latest stable
release (never an RC or nightly):

- **Linux:** it runs the install script inside the release, with only its AppArmor step under
  `sudo`, so sbx still lands in your own `~/.docker/sbx`, not root's.
- **macOS** (Apple Silicon, Sonoma or newer): it asks how. It can unpack the release into
  `~/.docker/sbx` (no admin rights needed). It can copy `Sbx.app` from the release's `.dmg` into
  `/Applications`, linking `sbx` into `~/.docker/sbx/bin`. Or, when Homebrew is installed, it can
  run `brew install --cask docker/tap/sbx`.
- **Windows** (x64): it asks whether to run the release's MSI just for you (no admin rights
  needed) or for every user (Windows asks for admin rights).

Either way it tells you if sbx's folder isn't on your `PATH` (on Windows, the MSI adds it, so
you open a new terminal), and prints the version it installed. `-f` takes the first option
without asking, and reinstalls when the latest release is already installed.

**Linux and macOS:**

```sh
curl -fsSL https://raw.githubusercontent.com/fluffynuts/vibe/master/install.sh | sh
```

**Windows** (PowerShell):

NB: docker sandboxes do not support windows 10. You will need at windows 11.

```powershell
irm https://raw.githubusercontent.com/fluffynuts/vibe/master/install.ps1 | iex
```

Either one downloads the latest release for your machine, checks it against the release's
checksums, and runs `vibe --install` from it. That puts the `vibe` binary in `~/.local/bin` and
its configuration in `~/.vibe`. On Windows it adds `~\.local\bin` to your user `PATH` if it isn't
there already (open a new terminal to pick it up); on Linux and macOS, where that depends on your
shell's profile, it tells you what to add. If `sbx` isn't on your `PATH`, it offers to install it for you
(`-f` installs it without asking, as it switches on the Windows features; with no terminal to ask on, it only tells you to run `vibe --install-sbx`).
On Windows, it also checks that the Windows features sbx needs, `HypervisorPlatform` and
`VirtualMachinePlatform`, are on, and enables them with `dism` if they aren't. `dism` needs admin
rights even to look, so unless vibe is already running as administrator, it asks first and Windows
asks for admin rights. If it had to enable them, **restart Windows** before using vibe: the install
ends with a red banner saying so. While Windows has a restart pending (for anything: it can't say what
for), anything that starts a sandbox warns of it and goes on, and a start or create that fails ends with
the banner again. Restart, don't Shut down: with Windows' Fast Startup on (its default), Shut down
hibernates Windows rather than ending it, and the restart stays pending (`shutdown /s /t 0` is a full one). Once they're found on, later installs
don't check again.
On Linux, it checks that `/dev/kvm` exists (if not, the kvm kernel modules aren't loaded, or
virtualization is off in your BIOS/UEFI) and that you can read and write it. If you can't, it names
the group to add yourself to (usually `kvm`), or tells you to log out and back in if you've been
added since you logged in (or, without logging out, `newgrp kvm`, then vibe from the shell it starts).
The install only warns; after that, vibe checks again before anything that would start a sandbox
(creating, attaching, `--headless`, a rebuild, `--update-sandboxes`, Start or Rebuild on the page),
and refuses with the same advice, rather than leave sbx to fail part-way.
`install.sh` needs `curl` or `wget`, and `unzip` (or `python3`).

Run the same command again to upgrade, or, once vibe is installed:

```sh
vibe --upgrade
```

To pass options to the `vibe --install` they run, such as an `--update-strategy` (see
[Upgrading](#upgrading)):

```sh
curl -fsSL https://raw.githubusercontent.com/fluffynuts/vibe/master/install.sh | sh -s -- --update-strategy merge,keep
```

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/fluffynuts/vibe/master/install.ps1))) --update-strategy 'merge,keep'
```

## Download

Every push to master publishes a [release](https://github.com/fluffynuts/vibe/releases/latest)
with a zip per platform, each for x86-64 and ARM: `vibe-linux-amd64.zip`,
`vibe-macos-arm64.zip`, `vibe-windows-amd64.zip` and so on, plus a `SHA256SUMS`. The names don't
change between releases, so `https://github.com/fluffynuts/vibe/releases/latest/download/<name>`
always gets the newest. To install by hand, unzip it anywhere and run `vibe --install` from the
folder it makes. The binary reads its bundle from beside itself, so keep the folder together.
A development build (one made from source, its version with no build number, such as a zip made for testing) asks before it
replaces a release in `~/.local/bin`, as the release would be gone (`vibe --upgrade` brings one back); with no terminal to ask
on, it leaves the release; with `-f` (`vibe --install -f`), it replaces it without asking. It replaces another development
build without asking.
macOS may block the unsigned binary the first time: `xattr -dr com.apple.quarantine <folder>`.

### Upgrading

`vibe --upgrade` (`-U`) checks GitHub for newer releases of vibe and of Docker SBX, then lists
what it found with everything selected, for you to deselect what you'd rather leave; enter starts the
upgrades straight away, with no confirmation step. When there's
nothing newer, it says "vibe and sbx are up to date". Deselecting everything stops with "nothing
selected to update" and a non-zero exit. `-f`, or running with no terminal, upgrades everything
it found without asking.

- **vibe:** it downloads this machine's zip into a temporary folder, checks it against the
  release's `SHA256SUMS`, unpacks it into another, and runs `vibe --install` from there. That
  replaces the installed `vibe`, even while another vibe session is running it. `-f` and
  `--update-strategy` are passed on to that `--install`.
- **Docker SBX:** it's upgraded to its latest stable release, the same way `--install-sbx` installed
  it (on macOS and Windows, whichever way you picked). An sbx that `--install-sbx` didn't
  install, such as one from a `.deb`, is left for you to upgrade the way you installed it.
  Upgrading sbx restarts its daemon, which pulls running sandboxes out from under their vibes
  (and has been seen to hang while they run), so before anything is downloaded, vibe lists
  every sandbox running (vibe's or not) and asks whether to stop them all for it, as
  `vibe --stop-all` does. Say no, or run with no terminal, and sbx is neither downloaded nor
  changed (vibe is still upgraded). Say yes and sbx is downloaded, then you're asked again just
  before it's installed, with what is running then (what started meanwhile pointed out): they're
  only stopped after that second yes, so they aren't down for the download. With `-f`, they are
  stopped without asking, but only when there is an sbx upgrade to install.

While a sandbox session runs, vibe makes the same checks in the background. When the session ends,
it lists anything newer it found and suggests `vibe --upgrade`. It says nothing when everything is up
to date, when a check fails, or when the checks haven't finished by the time you exit.

### Going back a release

`vibe --downgrade` is the way back when a new vibe or Docker SBX breaks something: it lists the
release before the installed one of each (for sbx, the stable release before it: no RCs or
nightlies) with **nothing selected**, for you to pick what to go back on. Run it again to go back
another; `vibe --upgrade` offers the newest again whenever you want it.

- If any sandbox is running or any vibe is attached to one, it lists them first and asks whether
  to stop them all, as `vibe --stop-all` does. Say no and sbx is neither downloaded nor gone back
  on; vibe still is, unless a vibe is still running. Then it downloads what you picked, and asks
  again, with what is running then, before stopping anything.
  Then it installs. When vibe is one of those picked, it first backs `~/.vibe` up *beside*
  it, as `~/.vibe-backup-<date>_<time>.zip` (the last three are kept; logs and caches are left
  out). Going back on sbx alone leaves `~/.vibe` as it is, so it isn't backed up. A failed
  download, a vibe still running, or a backup that can't be made, stops it with nothing changed.
- It always asks: `-f` is ignored, and with no terminal it changes nothing.
- **vibe** goes back the way `--upgrade` goes forward: the older release's zip, checked against its
  `SHA256SUMS`, runs its own `vibe --install` (`--update-strategy` is passed on). A development build
  has no release before it. A sandbox built by the newer vibe may need `vibe -C`.
- **Docker SBX** goes back the way `--install-sbx` installed it, on Linux and on macOS (tarball or
  `.dmg`). Installed by Homebrew or by the Windows MSI, it says how to go back by hand instead.
  A sandbox made under the newer sbx may need `vibe -r`.

The list comes from each project's releases feed on GitHub, which needs no sign-in; only when the
installed release is older than the feed's newest ten is GitHub's API asked (60 calls an hour
without sign-in).

The first `vibe --install` (and vibe's first run, if you skip `--install`) also sets up
`~/.vibe/settings.yaml` for your machine. It asks how much memory each sandbox gets, in 4g steps
up to half your machine's memory, and how many CPUs, any number from 1 to one less than your machine
has, starting on half of them (see [CPUs](#cpus-a-sandbox-gets)). It asks which agent sandboxes run by default, from the agents `sbx run
--help` lists, how vibe starts by default (with a terminal, or headless: the `mode` setting, which a profile or `--terminal`/`--headless` can override), and which library features a guided profile starts with selected. Each question
starts on the package's choice. Creating a new sandbox asks again which agent it should run,
starting on that default (or on the profile's own `agent`, when the profile exists already). It asks
this first, before any profile is made, because a guided profile only offers the features that work
with that agent. A rebuild (`-r`, `-R`, `-C`) at a terminal asks again, starting on the sandbox's agent: it's the way to change it (the profile's features it can't use are warned of, and a Claude sandbox's memories are checked for first, and kept in the host store rather than discarded if the new agent can't use them). `-f`, `--update-sandboxes` and the page's Rebuild keep the agent. With `-f`, or no terminal, it keeps the package's choices and only
lowers the memory, if it's more than your machine can give (and a `cpus` already set, if it's more
than your machine can spare). Every later `--install` makes the same checks on your `settings.yaml`,
and changes nothing else in it.

`vibe --setup` asks those questions again (default memory, CPUs, default agent, how vibe starts by default (with a terminal, or headless: the `mode` setting), and the features a guided
profile starts with selected), starting on your current choices, and saves the answers in
`~/.vibe/settings.yaml`. It then offers to store a default GitHub token for new sandboxes to push with
(see [Letting the agent push](#letting-the-agent-push)). It needs a terminal, and
`~/.vibe/settings.yaml` to exist (so run `vibe --install` first).

`vibe --install`, run from a release's folder (which is all the install scripts and `--upgrade`
do), goes through every file the package ships
into `~/.vibe` (`config.yaml`, `settings.yaml`, `defaults/`, `profiles/`, `library/`) and keeps
your edits:

- **New in this release:** copied, and listed.
- **You never edited it:** updated to the new version without asking.
- **Only you changed it:** kept as it is.
- **You deleted it:** stays deleted.
- **No longer in the package:** removed if you never edited it. If you did, you're asked whether to
  keep yours or remove it. With nobody to ask it's kept, and listed at the end for you to delete if
  you don't need it.
- **A feature that is a base feature now** (like `clipboard-bridge`): an old copy of it still in
  `~/.vibe/library/` is never used any more. You're asked whether to remove it or move it to
  `~/.vibe/retired/library/`, and with nobody to ask it's moved.
- **Changed by both you and the release:** you're asked. If the two sets of changes merge
  cleanly (git's three-way merge, so git needs to be installed), you see your file beside the
  merged result and choose between keeping yours, using the merged version, or overwriting yours
  with the new one. That last choice first shows your file beside the new one, to confirm. If they
  don't merge, you see your file beside the new one and choose between keeping yours and
  overwriting it.

This works by keeping the package's version of every file from the last install in
`~/.vibe/package-files/`. That's what tells your edits apart from the release's, the way git uses
a merge base. A file you keep holds on to its old original, so a later upgrade can still merge
it. Files installed before `package-files` existed have no original, so the first upgrade can't
merge them and asks you to keep or overwrite each one that differs. Your own files in `~/.vibe`
are never touched: `instances/`, `memories/`, profiles vibe generated for you, and so on.

With `-f`, or with no terminal to ask on, a file changed on both sides is left as it is, and the
install ends with a warning and a non-zero exit. `--update-strategy` (`-u`) settles those files
without asking, and also runs unattended:

| Strategy | Merges what merges | Everything else |
|---|---|---|
| `merge,keep` (or `merge`) | yes | yours is kept, with the new version beside it as `<file>.updated` to merge by hand |
| `merge,update` | yes | overwritten with the new version |
| `update` | no | overwritten with the new version |
| `keep` | no | yours is kept, and no `.updated` files are written; run again with another strategy to take the changes later |

A `.updated` file is never used by vibe itself: it doesn't run as an install script or get
copied into a sandbox.

### Keeping sandboxes up to date

New vibe features, like the clipboard bridge or `vibe-review`, reach a sandbox when its profile is
composed again from the library and the sandbox is rebuilt from the profile. vibe does both for you,
when they're needed:

- **A profile** is out of date when composing it again, from the features it records, would give
  something different. Composing records a hash of what it wrote (`composed-hash`), so vibe can
  tell a library change from your own edits. Your `agent-instructions.md` and Claude theme don't
  count: they're carried across.
  - **Not edited since it was composed:** it's re-composed, after a backup (`vibe --restore` rolls
    back), as `vibe -C -f` would.
  - **Edited by hand:** it's left alone, with a warning. `vibe -C` re-composes it when you're
    ready, replacing your edits (backed up first).
  - **Composed before vibe kept the hash:** it's older than this vibe, so it's re-composed (backed
    up first), unless it's identical to a fresh composition anyway.
  - **Not composed from the library** (written by hand, copied, blank, or vibe's own): there's
    nothing to update.
- **A sandbox** is out of date when what it would be built from now differs from what it was
  built from: the kit, the agent, the environment, the published ports, and the folders of this
  machine's it's given (its memories, the review's inbox, the clipboard's history, the NuGet packages and package requests).
  Its Claude theme doesn't count. A sandbox built before vibe kept track (of any of these) is out
  of date. vibe keeps the parts of that as well as their fingerprint, so it lists what changed, under added,
  changed and removed: a library step (by its description; a file is known by where it goes, so one whose
  description changes is changed, not removed and added), an environment variable, a published port, a folder
  now given. On a terminal, each kind of step has a colour of its own. A sandbox built by a vibe from before the parts were kept can't say, and says that instead;
  one that is up to date has its parts recorded when its session starts, so its next change can be named.
  A re-compose (`vibe -C`, or the Admin tab's), which always rebuilds, says the same of the rebuild it is about
  to make, or that nothing the sandbox is built from has changed.
  Rebuilding carries across
  what vibe knows of (agent memories, theme, GitHub token, timezone, the conversation), but
  anything you installed by hand, or kept outside the workspace, goes with the old sandbox.

**When a session starts**, `vibe` brings its folder's profile and sandbox up to date first. A rebuild
is counted down, on a terminal, for you to change your mind:

```
vibe: sandbox 'my-app' is out of date: what it's built from has changed:
vibe:   added:
vibe:     - install step: Install redis-server
vibe:   changed:
vibe:     - file: Run the startup scripts for: start-clipboard, start-redis
rebuilding it in 5s — Enter to go now, s to skip this time, Ctrl-C to quit
```

`s` starts the sandbox as it is; Ctrl-C quits, changing nothing. With no terminal, there's no
countdown. `vibe --no-auto-update` starts the sandbox as it is for one run, and `autoUpdate: false` in
`~/.vibe/settings.yaml` (or a profile's `settings.yaml`) turns all of this off.

**`vibe --update-sandboxes`** does the same for everything at once, starting no session: every
profile in `~/.vibe/profiles` (each once, however many sandboxes share it), then every sandbox vibe
has a record of, each left running or stopped as it was. A sandbox with a vibe attached is left
for its next session start (`vibe --stop-all` first, to update those too). One whose folder no longer
exists is skipped, and left as it is: a sandbox can't be built for a folder that isn't there, so any
rebuild (this, `-r`, `-C` or the Admin tab's) checks first, rather than removing it and failing to
make it again. `vibe --cleanup` deletes it.

Rebuilding is destructive, so it first lists what it will re-compose and rebuild, and asks once; with
nothing out of date, it doesn't ask. `-f` goes ahead without asking, and with no terminal to ask on, it
won't go ahead without `-f`. Once it's going, it never stops to ask: when sbx has a question, the
rebuild fails with sbx's question as the reason. It carries on past a failure, ends with a summary, and
exits non-zero when anything failed, so with `-f` it suits a cron job:

```
vibe --upgrade -f && vibe --update-sandboxes -f
```

**After an install** (`vibe --upgrade` runs one from the new release), vibe lists the profiles and
sandboxes the new vibe takes as out of date, and says what to do: `vibe --update-sandboxes` now, or
leave each to be brought up to date when its next session starts. When sbx can't say what it has, it
says it couldn't check.

## Building

`make` builds `vibe` into the repo root (and `make test`, `make vet`, `make fmt-check`, `make check`, `make clean`
do what they say). Without make, `./make.sh` (bash) and `./make.ps1` (PowerShell) take the same
targets. The binary finds its bundle relative to its own location, so leave it where it is built
and put it on `PATH` with a symlink — or use `vibe --install`.

The companion page's tests (jsdom, and a real Firefox) fail rather than skip when what they need isn't there, because a
skipped test passes: `make test-deps` (or `./make.sh test-deps`, `./make.ps1 test-deps`) installs jsdom from the lockfile and
the Firefox that the pinned Playwright runs (it needs the Node versions in the `engines` of `uitest/package.json`: it doesn't install Node). They also
fail when what is installed isn't what `uitest/package.json` pins, since `node_modules` doesn't follow a branch: run it again
after switching to one that pins other versions.

`./tools/check-apt-packages.sh`, run **inside a sandbox** (whose apt is the image's: Debian and Docker Hardened
Images; the CI machines' is Ubuntu's), lists the apt packages the library's install scripts ask for and says which the
image doesn't have: the `mysql-server` mistake, found before a build instead of during one. It reads the names the
scripts spell out, lists every one it checked so a missing one is plain to see, and exits 1 if any has no candidate. A
name that is only a fall-back for another (`libaio1` after `libaio1t64`) is reported missing, as it should be.
It isn't part of a release (the zips hold only the bundle below).

`make dist` (or `./make.sh dist`) packages a zip in `dist/` holding the binary and that bundle,
for this machine or for whatever `GOOS`/`GOARCH` are set to. `make dist-linux`, `make dist-windows` and `make dist-macos`
package one for that platform (amd64 for Linux and Windows, arm64 for macOS: Apple silicon; set `GOARCH` for another, as in
`make dist-macos GOARCH=amd64` for an Intel Mac). Every push to GitHub does this for
Linux, macOS and Windows on both amd64 and arm64 (`.github/workflows/build.yml`), after running
the tests on all three, and attaches the zips to the workflow run. A push to master also
publishes them as a GitHub release, versioned as `VERSION` plus the run number (`0.1.57`,
which `vibe --version` reports too). Setting `BUILD` does the same for `make dist`.

The version lives in one place: the `VERSION` file at the repo root, which holds major.minor
(`1.4`) and is bumped by hand. The third part is the CI run number, so every release is a
valid semantic version newer than the last (`1.4.57`), and GitHub lists the newest first. The
version is embedded into the binary, and `vibe --version` prints it with the commit it was built
from, which `go build` records by itself (`-dirty` when there were uncommitted changes), and the
build date.

## Usage

```
vibe                       # use $PWD, profile derived from its folder name
vibe /path/to/code         # use an explicit folder
vibe -n/--name custom .    # override the derived sandbox name
vibe -p/--profile foo      # use profile "foo" instead of the derived one
vibe -s/--stop [path]      # stop the sandbox for path (default: $PWD), asking
                           #    first when that would cut off an agent's turn,
                           #    its background work or a terminal session; with
                           #    -f, it doesn't ask, and no sandbox there isn't
                           #    an error
vibe --cancel [path]       # cancel what the companion page for path has under way
                           #    (the agent's turn, an Admin action); the sandbox
                           #    keeps running
vibe -S/--stop-all         # stop every running sandbox, in parallel, showing each
                           #    one's progress (asks first; -f: without asking)
vibe -c/--ssh [path]       # ssh into the sandbox for path
vibe -r/--re-init [path]   # remove and recreate the sandbox from its profile
vibe -r -f/--force         # ...without prompting
vibe -f                    # ...and, for an unknown profile, create a blank one
                           #    instead of asking
vibe -R/--re-create [path] # delete the profile too (backed up first, and your choices in
                           #    it kept: see below), then re-init: it re-prompts for a new one
vibe -N/--no-companion     # ...without serving the companion page this run
vibe --no-start            # ...doing the setup (create, -r, -R, -C) but not starting the sandbox or companion;
                           # prints "type vibe to get started" unless -f is given (handy for cron)
vibe --git-token [path]    # give the sandbox for path a GitHub token to push
                           #    with, renew or change it, or take it away
vibe --batch-git-token     # tick the sandboxes to give one GitHub token to (type to
                           #    narrow the list), and give it to them
vibe --jobs N              # ...to N sandboxes at a time (default 4)
vibe --sandboxes a,b,c     # ...naming them instead of ticking (for a script, with
                           #    --git-token-env VAR)
vibe --git-token-env VAR   # ...a new sandbox (or --git-token) the token in $VAR,
                           #    without asking
vibe --git-read-only       # ...a token from $VAR that can read but not push,
                           #    read-only (the agent fetches; you push)
vibe --git-rules R[,R]     # ...and these rules for pushing, without asking:
                           #    feature-branch, no-default-branch
vibe --no-git-token        # ...no token for a new sandbox, without asking;
                           #    with --git-token, take its token away
vibe --migrate FROM TO     # move folder FROM to TO, its sandbox with it (see below)
vibe -l/--list             # list every sandbox and its state (see below)
vibe -a/--info [path]      # show the sandbox's settings, its companion page and how to
                           #    reach it from another machine, and, while it runs,
                           #    its uptime and memory and disk use
vibe -H/--headless [path]  # start the sandbox for path and serve its companion page,
                           #    from a vibe in the background (see "Headless")
vibe --headless --foreground
                           # ...staying in the foreground, until Ctrl-C
vibe --restart [path]      # end the vibe already running for path, leaving its sandbox
                           #    running, and take over (asks first if that would
                           #    interrupt anything; -f: doesn't)
vibe --restart --terminal  # ...taking over with a terminal, on a sandbox that was headless
                           #    (--restart alone keeps the mode of the vibe it ended)
vibe --terminal [path]     # start with a terminal attached: what plain vibe does, unless
                           #    `mode: headless` is in the profile's user-preferences.yaml or settings.yaml, or ~/.vibe's
vibe -r --headless         # rebuild the sandbox, then go headless (also with -R and -C):
                           #    what `vibe -r --no-start && vibe --headless` does
vibe -M/--manage           # serve the Profiles page on its own, until Ctrl-C
vibe -x/--cleanup          # pick profiles and sandboxes to delete, grouped by
                           #    profile, with the likely trash selected
vibe -d/--delete [path]    # pick whether to delete the sandbox for path, its
                           #    profile, or both (-f: both, without asking)
vibe -i/--install          # copy the bundle into ~/.vibe and the binary into
                           #    ~/.local/bin; from a newer release, upgrade
vibe -i -u/--update-strategy merge,keep
                           # ...settling files changed on both sides without
                           #    asking: keep, update, merge,keep, merge,update
vibe -U/--upgrade          # check for newer vibe and sbx releases, pick which
                           #    to install (-f: all of them, without asking)
vibe --downgrade           # go back to the release before the installed vibe
                           #    or sbx (none picked to start; going back on
                           #    vibe backs ~/.vibe up first)
vibe --update-sandboxes    # bring every profile and sandbox up to date with the
                           #    library, starting no session (see "Keeping
                           #    sandboxes up to date"); asks first, unless -f
vibe --no-auto-update      # start the sandbox as it is, even when it's out of date
vibe -I/--install-sbx      # install the latest stable Docker Sandboxes (sbx);
                           #    on macOS and Windows, asking how (-f: the first
                           #    way, even when up to date)
vibe -v/--version          # print the version, commit and build date
```

Every option has a long and a short form. `-s`, `-c`, `-a`, `-r`, `-R`, `-C`, `-d` and `--git-token` resolve the sandbox
name exactly as a normal run would, so `vibe -s && vibe` restarts whatever you were working on.
`-l` and `-x` work on every sandbox at once and take no path.

`-x`/`--cleanup` is for the profiles and sandboxes a machine accumulates. It lists every profile, with
the sandboxes vibe built from it under it, and then the sandboxes `sbx` has that vibe has no record
of, as a checkbox list (space selects, enter is done). Each line says what's worth knowing when
deciding whether it's trash:

- **A profile:** its features, how many sandboxes it has, and flags: no sandboxes, every sandbox or
  folder gone, out of date, edited by hand, features missing from the library.
- **A sandbox:** its folder, and whether it's running, stopped or gone from sbx, whether its folder
  is gone, whether a vibe is attached, whether it's out of date.

What's likely trash starts selected: profiles with no sandboxes, profiles whose sandboxes are all gone
(from sbx, or their folders), and sandboxes gone from sbx or whose folder is gone. Deselect what you
want to keep.

**Selecting a profile deletes all of it:** the profile, all its sandboxes, their records, agent
memories, clipboard history, conversations and GitHub tokens, and the profile's backups. There's no
undo. **Selecting a sandbox** deletes it and what vibe keeps for it; its profile stays. Either way the
sandbox's record goes, as a record claims its published host ports whether or not anything is
listening, so one left behind would reserve those ports against every sandbox made afterwards.

Before anything is deleted, everything that will go is listed by name and path, and you're asked
once. A failure doesn't stop the rest; a profile is kept when one of its sandboxes couldn't be
removed, so it can be tried again. Some things aren't offered, with a note saying why: a sandbox with
a vibe attached (stop it first), and profiles that ship with vibe, which the next upgrade would bring
back. There is no unattended form of this: `-x` always asks, and `-f` has nothing to skip.

`--migrate FROM TO` moves a folder vibe has a sandbox for, and the sandbox with it. sbx can't point a
sandbox at another folder, so it's rebuilt for the new one, under the name the new folder gives it (a
folder called `TO` gives sandbox `to`). What vibe keeps for it goes along: the agent's memories and the
page's conversation (filed under the new folder's path, which is where the agent looks for them), its
GitHub token, clipboard history, timezone, theme and page address. What a rebuild loses, it loses: anything
installed in the sandbox by hand, or kept outside its folder. `TO` mustn't exist yet (vibe moves the
folder there itself), and has to be on the same disk. It says what it will do and asks first (`-f`
doesn't), and checks everything it can before changing anything; a vibe running in `FROM` has to be
ended first.

`-a`/`--info` shows the sandbox's profile, agent, memory setting, timezone and, for a guided profile, the
library features it was composed from. Once it has had a companion page, it shows the page's address (and
whether a vibe is serving it now), and the `ssh -L` command that reaches it from another machine: it
forwards the page's port and the sandbox's published ports (the clipboard's, which the page embeds), each to the same number,
as the page only answers on its own port. The host name in it is this machine's own; use whatever name
the other machine knows it by. sbx publishes a sandbox's ports on this machine's loopback alone, so
without such a forward, they can't be reached from elsewhere. While the sandbox is running, it also shows how long it
has been up (since it was last started) and the memory and disk it is using, read from inside it:

```
sandbox   vibe
folder    ~/code/opensource/vibe
profile   vibe
agent     claude
memory    12g
timezone  Africa/Johannesburg
features  go, node
status    running
uptime    3h 35m
mem used  1.9 GiB of 11.8 GiB (16%)
disk used 1.5 GiB of 19.5 GiB (7%)
docker    340.0 KiB of 48.9 GiB (0%), on a disk of its own
```

"mem used" counts what the sandbox can't hand back on demand, so the page cache isn't included.
It's a snapshot, so check it while the sandbox is at its busiest (building, running tests) before
deciding to give it less memory. "disk used" covers the sandbox's image and everything written
over it. Docker inside the sandbox keeps its images on a separate disk, shown as "docker". A
stopped sandbox isn't started just to answer: you get its settings only.

`-d`/`--delete` is for one folder's sandbox and profile. It offers both in a checklist:

```
[x] remove the sandbox <sandbox name>
[ ] remove the profile <profile name>
```

The sandbox starts selected, because the next `vibe` in that folder rebuilds it. The profile starts
deselected, because it can hold work that's harder to redo. If other sandboxes use the profile, its
line names them. Only things that exist are offered. A profile that only ships with vibe has no
copy in `~/.vibe` to delete, so it isn't offered. `-f` deletes both without asking. With no
terminal and no `-f`, nothing is deleted. vibe logs what it removed and what it kept. As with
`-x`, removing the sandbox drops vibe's instance record for it too.

`-l`/`--list` prints one line per sandbox, in four groups: `RUNNING`, `UNKNOWN` (sbx reports a
state other than running or stopped), `STOPPED`, then `GONE` (vibe has a record of it but sbx no
longer has the sandbox). Within each group, names are sorted ignoring case:

```
RUNNING  vibe  phoenix
UNKNOWN  sbx   hand-made
STOPPED  vibe  crit
GONE     vibe  old-project  /home/me/code/old-project
```

The columns are state, owner (`vibe` if vibe made the sandbox, `sbx` if it was made with sbx
directly) and name. `GONE` lines also give the sandbox's folder. Every state is seven characters
wide, so the name always starts at column 16. To get just the names of running sandboxes, use
`vibe -l | awk '$1=="RUNNING" {print $3}'`. The state is coloured only when the output is a
terminal and `NO_COLOR` isn't set. Notes about `UNKNOWN` and `GONE` sandboxes, such as what sbx
said or `--cleanup`, go to stderr, so scripts don't see them.

`-c`/`--ssh` needs `sbx setup ssh` to have been run once on this machine: when it hasn't, vibe runs it, saying so.

While vibe runs, it titles your terminal tab `VIBE: <folder>` (e.g. `VIBE: ~/code/vibe`), so you
can tell which tab is which project. Most terminals show this as-is, including Konsole, Terminator,
Windows Terminal and iTerm2. Konsole only shows it if its tab title format includes `%w`. Inside
tmux or screen, it names the pane unless they're set to pass titles on. Terminals that can save a
title (xterm, GNOME Terminal and others) get theirs back when vibe exits. Elsewhere vibe's title
stays until something else, usually your shell's prompt, sets another. Sandboxes created for
Claude Code get `CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1`, so Claude doesn't replace the title with
the conversation's. Set it to `0` in a profile's `env` to let Claude set it again.

## I don't have access to a paid model - can I still use vibe?

Yes! Select OpenCode as the agent during setup, and once the sandbox has started, select a
free model with the `/models` command. Zen and Miro models should work.

## Where the configuration lives

There are two layers. `~/.vibe` (override with `$VIBE_HOME`) is the master copy, and the bundle
next to the binary is the fall-back — so a vibe upgrade replaces the bundle without touching
anything you've changed.

On its first run vibe seeds the overlay: it creates `~/.vibe`, copies the bundle's `config.yaml`,
`settings.yaml` and the whole `defaults/` tree there, then asks, one at a time, whether to copy
each bundled profile across. Decline and the profile still works — it's just read from the bundle
until you take a copy.

```
vibe: first run — setting up /home/me/.vibe
vibe: copy profile 'valleyrunner' into /home/me/.vibe/profiles? [y/N] y
vibe:   copied config.yaml, settings.yaml, defaults/
vibe:   copied profile 'valleyrunner'
```

After that:

- **Single files override one at a time, by relative path.** `~/.vibe/settings.yaml` replaces the
  bundle's — it is not merged into it, the whole file wins. Same for `config.yaml`.
- **`defaults/` and each profile override whole.** Once `~/.vibe/defaults/` exists, that directory
  *is* the defaults: the bundle's is ignored entirely, so a script you delete from your copy is
  gone rather than reappearing from underneath, and one you add joins the sequence in number
  order. `~/.vibe/profiles/valleyrunner/` works the same way against the bundle's profile of that
  name. The trade is that new default scripts shipped by a vibe upgrade don't reach your copy on
  their own — diff `~/.vibe/defaults` against the bundle's after upgrading.
- **Profiles vibe creates land in `~/.vibe/profiles/`.**

## A folder with no profile yet

The first time you run `vibe` in a folder, the derived profile usually doesn't exist yet. Rather
than failing, vibe offers to create it:

```
vibe: no profile 'foo-browser' yet in /home/me/.vibe/profiles
vibe: create it how?
❯ guided profile creation
  copy an existing profile
  create a new blank profile (no optional features)
(↑/↓ to move, enter to select, q to quit)
```

Copying clones the chosen profile's whole directory — config, settings, install scripts and agent
files — and renames it, which is the quickest way to start from something close to what you need.
A blank profile is what guided creation makes when no feature is picked: a `config.yaml` naming it, and the base features every profile has (the clipboard page, the review tab's tooling), so the vibe app is whole. Add your own `install-scripts/` and `agent-files/` as you like. A blank profile an earlier vibe made had nothing in it, not even those, so its sandbox had no clipboard page: `--re-compose` adds the base features to one nobody has added to (backing it up first, and carrying your instructions and choices across), and leaves one with scripts or files of yours in it as it is, saying what it lacks; `vibe -R` builds a fresh profile for your own files to be moved into.

Either way the new profile is written to `~/.vibe/profiles/<name>/`, and copying reads the source
profile from wherever it currently wins — your overlay if you have a copy of it, the bundle
otherwise.

`vibe -f` skips the question and creates a blank profile; `vibe -p <existing>` uses a profile you
already have without creating anything. With no terminal to ask on, vibe says so instead of
guessing.

### Claude colour themes

Every sandbox ships vibe's Claude Code colour themes, Amber, Blue, Cyan, Green, Orange, Purple,
Red and Yellow, from `defaults/agent-files/.claude/themes/`. They keep Claude's reply text white and
colour the accents: highlighted `code` in replies, the lines around your input, Claude's spinner
and the mode indicators. The exception is "bypass
permissions", which uses the same colour as real errors and so stays red. `/theme` switches
between them at any time.

Creating a sandbox asks which one the agent starts with. The list is exactly the themes in
`~/.vibe/defaults/agent-files/.claude/themes/` (or the bundle's defaults, if there's no
`~/.vibe/defaults`), so adding or deleting a theme file there changes what is offered. A
`~/.vibe/defaults` seeded before themes existed has none, and the question is then skipped; copy
the bundle's `themes` folder in to get them. A profile's own `agent-files/.claude/themes/` are
deployed as well, and `/theme` can switch to them, but they aren't offered here:

```
vibe: select claude theme
❯ default
  amber
  blue
  cyan
  green
  orange
  pink
  purple
  red
  yellow
```

The answer is recorded in the profile's `user-preferences.yaml` (`theme:`; see *Choices kept for a profile*). A rebuild (`-r`, `-R` or `-C`)
doesn't ask again. It reads the theme the old sandbox's agent is actually set to, including any
change made with `/theme` since, before removing it. If it can't, it uses what the profile
recorded, and it asks only when neither is known. `-f`, or running without a terminal, takes that
answer, or Claude's default, without asking.

### Timezone

Creating a sandbox asks which timezone it keeps its local time in, starting on this machine's
(from `TZ`, `/etc/localtime`, or on Windows, its timezone setting mapped to the matching IANA
zone). There are a few hundred zones, so the list scrolls: type to narrow it (`johan` finds
`Africa/Johannesburg`), ↑/↓ to move, enter to choose and Esc to keep the default. `-f`, or
running without a terminal, takes this machine's without asking.

The answer is recorded in the sandbox's `instances/<name>.yaml`, and vibe puts the sandbox back on
it at every session start, so it holds even if something in the sandbox changes it. That means
pointing `/etc/localtime` at the zone, writing `/etc/timezone`, and exporting `TZ` from
`/etc/sandbox-persistent.sh`. The last of these matters most: sbx starts the sandbox's processes with
`TZ` set to a bare offset (`SAST-2`, say), which overrides `/etc/localtime` and names no zone, so
anything asking for the zone's name (Node's `Intl`, .NET's `TimeZoneInfo.Local`) gets nothing
useful. Every shell the agent runs sources that file first, so tests and tools it runs see the
real zone. `-C/--re-compose` and `-R/--re-create` ask
again, starting on the recorded zone; `-r/--re-init` keeps it. A sandbox from before vibe recorded
one is put on this machine's.

### Status band

Every sandbox also ships `vibe-band`, a Claude Code plugin from
`defaults/agent-files/.claude/skills/vibe-band/` that draws a line above the prompt: the sandbox
name, the project folder (the workspace, which doesn't follow the agent's `cd`), and git status in powerline style (branch, then `+` staged, `~` modified,
`?` untracked, `✘` conflicted, `↑`/`↓` ahead/behind, `#` stash count). It refreshes every 2 seconds and after each
turn. A second line, `copy-paste at: <url>`, shows the
clipboard page's address (from `clipboard-url`), or `copy-paste at: (starting)` until the clipboard server is
listening and vibe has confirmed its host port for this boot. The sbx claude kit mounts `~/.claude/skills/` read-only, so vibe installs the plugin under `~/.local/share/vibe/plugins/vibe-band/` and lists that folder in `CLAUDE_CODE_PLUGIN_DIRS` (in the sandbox's `~/.claude/settings.json`); Claude Code loads it from there, so nothing needs configuring. To leave it out, delete
the folder from `~/.vibe/defaults/agent-files/.claude/skills/` to leave it out. As with themes, a
`~/.vibe/defaults` seeded before it existed won't have it until the bundle's copy is added.

### Companion page

Whenever vibe opens a sandbox it also serves a page for it on your own machine, prints its address
(`companion page: http://localhost:10000/#…`) and opens it in your browser. It is what you'd otherwise
reach for the sbx TUI for, scoped to the sandbox you're working in. Its header shows what the infobar
in the sandbox does — the sandbox, its folder, and the folder's git branch and status — and below that
are tabs. When the agent uses one of vibe's Claude themes, the page picks up its colour, subtly: a stripe
along the top, the project's name, the chosen tab and focus outlines, so you can tell which sandbox's page
you're looking at:

- **Conversation** — talk to the agent from the page, with the sandbox's clipboard page (see
  `clipboard-bridge` below) embedded beside it: paste images and files anywhere on the tab and they go
  to the clipboard. Both start right under the tab bar: the status button and **New conversation** sit at the tab bar's
  end, beside the CPU and memory meters (on the Conversation tab alone), the clipboard has no bar of its own (its corner
  icon opens it in a tab of its own, and a slim banner over it says when it isn't answering). The line between the two (it shows under the pointer) drags to share the width, each keeping at least a fifth, and the share is kept for the page; ←/→ move it from the keyboard, and a double-click puts back the usual two thirds. The prompt box grows as you type, up to half the column. The agent's replies, and your prompts, are shown as Markdown — headings, lists, tables, code — built
  as text, so nothing in them can become markup on the page; links open only to this machine's own pages. A block of code has a copy button (two pages) at its top right. A block the agent tagged `markdown` is drawn as the Markdown it is (formatted, as text: no markup, no links followed), and its button copies the Markdown source it was written in, so a pull request description can be read formatted and pasted raw; a block with another tag is code, coloured by that language (see next), and one with none is code as it was. A fenced block tagged with a language
(`go`, `js`, `csharp`, `sh`, `diff` ... whatever Chroma, the highlighter the Review tab uses, knows by name, alias or file extension) is
coloured by the host as the Review tab's files are: the page asks for each block that comes into view, two at a time, and keeps the
answers. Only the tag says the language: it is never guessed from the text, so an untagged block, a plain one (`text`) or a language
unknown to Chroma is shown as it was, with nothing said. A block past 5,000 lines or 200 KB is not coloured, and says so under it, as
does one that colouring failed for, or that took so long to colour that vibe stopped it (a few of those turn colouring off until vibe
restarts, as for files). Colours follow the theme, and what is copied is the code as written. A review comment named by its number (#24) is a link to it on the Review tab. A pull request or issue named so ("PR #110", "pull request #110", "issue #12") is a link to it on GitHub, opening in a new tab, when the repository is there (its `upstream` remote, or else `origin`); otherwise it is plain text, never taken for a review comment. The tools the agent uses between what it says are gathered into one line (`⚙ 8 tool uses · Bash ×6, Read ×2`, with `· 2 failed` and red when some failed), open while it is working so you see them as they happen, and put away once it speaks or the turn ends; click the line to see each tool and its result. A group you opened or closed yourself stays as you left it. The conversation search looks inside the groups only when its tools box is ticked, and going to a match opens the group. A file the agent names in code (`doc/plans/a.md`) is a button, never a link, once vibe has checked that it is a text file or an image (png, jpg, gif, webp: one that really is the image its name says; a text file with such a name is shown as the text it is) in the sandbox's folder (so `safe.directory` and a file that isn't there stay plain code; one that isn't there yet becomes a button when the agent's turn, or its work in the background, ends, as it may name a file before writing it). A file vibe won't show whole is still a button, muted, its tooltip saying why: too big (text over 1 MB, a picture over 10 MB), not text, or outside the sandbox's folder (`~/.gitconfig`). Opened, the viewer says so, and offers what it can: for text, its first 1 MB or its last 1 MB (cut at a line; the end of a log is usually what you want) or all of it; for a picture, Show it anyway; never more than 100 MB, which could freeze the tab (past that, a text file offers only its first or last 1 MB). The last 1 MB is numbered as the file's lines are, except past 100 MB, where counting them would mean reading it all. Where it shows nothing of a file, it offers to copy its path: for a file in the folder, its path on your machine, to open it there. A file outside the folder is never shown, nor looked at: the agent chooses these paths, so the folder is what keeps a page from showing anything else on your machine. A name without its folder (`update-info.ts`, written beside `local-tasks/update-version.ts`) is found in the folder, when one file there has that name (among those git keeps or would: never in what it ignores, such as `node_modules`); a name two files have stays plain, rather than be guessed at. Agents are also told to name files by their whole path. The button shows the file over the conversation, read-only, as Markdown if it is Markdown, with a button to copy it (open it in your own editor from there). The bar over it works as a browser's does: Back, Forward and Reload, then the file's path (read-only, to select or copy), the copy button and a close button. Following a link in a file shown is a step on in a history, so Back returns to the file you came from, at the place you were reading it (and Forward goes on again, until you follow another link); Reload reads the file afresh, keeping your place. Closing the viewer ends the history. A file that isn't Markdown is coloured by its language (the same colouring the Review tab gives a diff), up to 1 MB and 10,000 lines; past that it is plain, with a line saying why. So is a Markdown link to such a file (`[the plan](docs/plans/a.md)`, `[next](./b.md)`), showing the link's words; inside a file being shown, a path written `./` or `../` is from that file. A link to anywhere else stays its words and address. An image is shown as the picture, on a light checkerboard so a transparent one shows on a dark theme. An SVG is drawn as a picture too (as an image, never as part of the page, so a script in it doesn't run), with a button to its source and back; named at a line (`icon.svg:12`), it opens at that line of its source. Only text files up to 1 MB, and pictures up to 10 MB (a screenshot is easily past 1 MB), inside the sandbox's folder are shown (a path that leaves it, by `..` or a link, is never offered), and vibe never runs anything for it.
  Your prompt is sent exactly as you typed it; only how it's shown changes, so fence pasted console output
  in ``` (and put globs like `*.go` in backticks) to keep it as it is. **My prompts as Markdown**, in the
  Admin tab's **Settings** card, turns that off for your prompts, in that browser, if you'd rather see them as you typed them.
  A `:name:` in what the page shows (the agent's messages, yours, review comments) is drawn as its emoji, as GitHub draws them,
  but never in code, nor one stuck to a word (`a:b:c`). Typing a colon and the start of an emoji's name in the prompt, or in a review comment or reply (`:roc`, `:+1`, `:D`) opens a list of the emoji it could be, at the
  colon: **Tab**, **Enter** or a click puts the emoji in, the arrow keys choose another and **Escape** closes the list, leaving
  what you typed; typing the closing colon of a whole name (`:tada:`) gives the emoji too. A few emoticons become their emoji when
  the word is finished, by a space, Enter or sending: `:D` 😀, `:)` and `(:` 🙂, `:(` 🙁, `:/` 😕, `:P` 😛, `;)` 😉, `:'(` 😢 and
  `<3` ❤️ (`:D` leads the list, so Enter after it gives 😀). Only where one starts a word, so `http://`, `C:/` and `12:30` are left
  as they are, and never in code. Ctrl+Z undoes any of it. **Emoji: complete :names: and turn :) :D into emoji**, beside the other
  setting, turns all of it off, in that browser.
  Each message shows the time it was said, and each prompt you send carries ticks like a chat message: one grey tick once vibe has
  it, two grey ticks once it has reached the sandbox, and two blue ticks once the agent has started
  answering. If it has been answering for an hour without a word, the pane says it may be stuck (it's
  left running: stopping it is up to you, with **Stop**, or `vibe --cancel` from a terminal). For as long as it is answering, three dots below its latest message show it's still at it,
  as in a chat app. When the agent's context is full, it first summarises the conversation so far to make
  room, which can take a few minutes with nothing else to show: the pane says so while it does. Typing `/` at the start of a prompt lists the agent's slash commands, filtered as
  you type with the closest match picked: Tab (or Enter) completes it, the arrow keys pick another.
  vibe learns the list from the agent as it starts, so it shows once the agent has answered a prompt.
  Until vibe sees the clipboard page answer the pane shows a placeholder; if it still isn't
  up after 30 seconds, a **Start it** button runs the kit's `start-clipboard` in the sandbox (harmless
  if it is already running). The conversation, and what you are typing, outlive vibe: start it again
  and the page carries on where it was. vibe also keeps a copy of the agent's record of the session
  (in `~/.vibe/companion/`), and gives it back to a sandbox that has been rebuilt (by `--re-compose`,
  say), so the new agent remembers it too. The page's tab icon is the sandbox's agent's, and it says
  what the agent is up to even while you're on another tab: a grey dot pulses while it works, and a
  blue dot shows it has finished, until you come back to the page. The Conversation tab does the same
  while you're on another tab, until you open it. Once the agent has answered you can
  send the next prompt, even if it left something running that it is waiting on (a review page, say):
  sending ends that. Links to pages on `localhost` in what the agent says can be clicked.
  If the sandbox was stopped (sbx stops one left idle) when you send a prompt, vibe starts it and says so in the conversation while it does; that line goes as soon as the sandbox is up, and stays only if it couldn't be started, where it explains the error.
  The **Model** and **Effort** drop-downs, under the prompt and centred between **Stop** and **Send** (so they
  stay put while a turn runs; in a narrow column they take a row of their own), choose what claude is asked to
  use (they're there for a Claude sandbox). They have no labels: the entries say what they are ("Opus 5.5", "High effort"), and screen
  readers and tooltips still have the names Model and Effort. The model drop-down has no **Default** entry: you are always on a model, and the one claude uses
  by default is marked "(default)". The first time the page sees none chosen it keeps that model in the profile's `user-preferences.yaml`, so what
  you use stays what you use when claude's default later changes (only the "(default)" mark moves); a model switch always needs your choice.
  The effort drop-down keeps **Default effort** (claude doesn't say what its default effort is). The lists are claude's own. vibe keeps the last ones it was given for each sandbox (in
  `~/.vibe/companion/`), so the drop-downs are full the moment the page opens, and asks claude again in the
  background, without waking a sandbox that's asleep; the first time there's nothing kept, so it just asks. Then, as a session goes on, they're asked for again at the end of a turn once the last answer is ten minutes old
  (claude's default and models can change under a vibe left running), silently: no spinner, nothing locked, nothing said; a new default or a new model is
  just taken in, and a failure goes to vibe's log. The one thing said is when the model or effort you're using was offered and isn't any more
  (the bubble opens, amber), and a drop-down that is open waits until it's closed to change. If asking at the start
  fails, the kept lists carry on, and the **i** button's bubble says how old they are and why (with **Retry**, which wakes
  the sandbox to ask). The plain models are in the drop-down by the name the agent gives them, which carries the version ("Opus 5.5"; vibe asks claude what each alias stands for, in the same trip, and keeps it), biggest first where vibe knows the size (fable, opus, sonnet, haiku, as claude.ai lists them) and then any other by name, and **Other…** opens the rest the agent lists (each by what that is called now, then the alias it's kept as), or
  takes a model's full name. Efforts are the ones claude's `--effort` takes. Everything in the drop-downs is in title case ("Low", "Opus 5.5"); what's kept and given to claude is the name as it is (`low`, `opus`). A change applies from the next
  prompt, even while the agent is answering. Changing the model puts the effort back to **Default**, to be
  chosen again, as what an effort means differs between models; and for a conversation already under way it asks
  first, because the next prompt re-reads the whole conversation, which is slower and costs more (Cancel puts
  the drop-down back). The choice is kept as `model:` and `effort:` in the profile's `user-preferences.yaml`, so it
  outlives vibe, the page and a rebuild, and `--re-compose` carries it across; what's in the profile's
  `settings.yaml`, and then the global one, is the default under it (a model or effort from it is shown as in force, choosing one here overrides it for this profile, and for the effort **Default** can't take it away; the bubble says where such a
  value comes from). What's good to know is in a bubble over the **i** button beside them,
  which takes no room, so nothing in the page moves when it comes and goes: that a change applies from your next
  prompt (the bubble has **Don't show me this again**, remembered by that browser, after which the button still
  carries a dot when there's something to know, which goes once the bubble has been looked at and closed, and opens the bubble when pressed); that the agent says it ran
  another model than was asked for, which is said at the end of every such turn, in amber, and can't be switched
  off; and, when there are no lists at all (nothing kept, and claude couldn't be asked), why (with **Retry**).
  A choice that couldn't be kept is said in a dialog over the frosted page, to be answered. While the
  agent's lists are on their way and none are kept (the first time in a sandbox), the whole widget is dimmed and
  disabled with a spinner and "Loading models…", and is marked busy for screen readers; after 30 seconds it's
  usable anyway, and the bubble says it's still asking. With lists kept, the drop-downs stay usable and only a
  spinner shows while they're asked for again. Beside the drop-downs, in a slot of its own, the page says
  something only when it's news: that the models are loading, or that the agent ran another model than was
  asked for ("ran …", in amber). That it ran what was asked is what's expected, and the bubble has it if wanted.
- **Review** — the changes in the sandbox's folder, worked out on this machine, read with go-git by a helper process (vibe itself, held to a memory limit and stopped when its time is up), which runs nothing the repository's own config names, since the sandbox can write that; no git is needed on the host. It covers uncommitted changes (
  untracked files with them; or a branch's, or a commit's), with the agent's review comments under the
  lines they're about: side by side (or in one column), with the hidden lines between changes a click away,
  and a tree of the changed files beside it (a quarter of the width; drag its edge to resize) with a filter
  that keeps the files whose path has every word typed. Ask the agent for a review and it uses `vibe-review` (and its skill) to comment,
  set a reading order, and say when it's done. Reply, resolve, dismiss or reopen a comment there (Ctrl+Enter replies and, with **Next after reply** ticked in the bar, goes on to the next comment, ready to reply to it); **Ask
  the agent** sends your reply as a question, which it answers on the comment (the turn shows in the
  conversation too; three dots show on the comment while it answers). Comment on a line yourself with the **+** over its number, on changed lines and on lines opened from a gap alike (Shift-click a second **+** to comment on the lines between, or drag a **+** onto another line's to move the comment you're writing there; Write, with a formatting toolbar and Ctrl+B / Ctrl+I / Ctrl+K, or Preview it as
  Markdown): your comments and replies wait, editable and deletable, until **Submit to agent** sends them
  all as one turn, and takes you to the Conversation tab. The agent answers on each, and changes code only where a comment asks it to. A comment of yours can still be edited after it's sent: it's marked **edited** (click that to see what it said), and goes to the agent again with the next Submit, saying what changed; it can no longer be deleted. Files are shown in the tree's order (folders first, each by name), so the tree, the files and the comment arrows all go the same way; the agent's reading order is shown as a numbered step on its files, in the tree and in their headers. Code is coloured by its language (worked out on this machine, a file at a time as you scroll to it; a file over 10,000 lines or 1 MB is left plain, saying so). A file's lines are drawn as it comes near the screen, and dropped again once it is well away from it, so a review of hundreds of files is quick to show and to move about in; a file with comments is always drawn. The browser's own find (Ctrl+F) sees only the files drawn so far, so the bar has a search of its own (the magnifier, or Ctrl+F or F3 on the tab; Ctrl+F again from inside it is the browser's own find): it finds what is typed, without regard to case, in the lines of every file shown (not those the filter hides, nor those ticked Viewed), says how many ("2 of 7"), and Enter and Shift+Enter (or its arrows) go to the next and previous, drawing that file and marking the match. Each file in the tree has an icon for what happened to it (added, changed, deleted, renamed) and how many comments it has; the bar says which comment you're at ("3/5 comments"), with arrows to step through them, and a speech-bubble button that slides a pane of every comment in over the diff: short cards (where, its state, how it starts, its replies), filtered to All, Open or Yours, ordered by file path or agent reading order (the same setting as under the count, kept in step), or newest first; click one to go to it. A click anywhere outside the pane, Escape or the button again closes it (selecting a card's words, even past its edge, doesn't). The arrows go in path order, as the files are shown, or (click the count to choose) in the agent's reading order, which this browser remembers. An image or file pasted on the tab goes to the clipboard page, to reach the agent with your next message (the bar says how many are waiting); text pastes as text. A comment on a line the diff doesn't show is shown under that line all the same, with the lines around it opened. With no review open, the tab offers to start one: of the uncommitted changes, of this branch against the default one, or of the commits not yet pushed; either asking the agent to review it (the diff shows at once, its comments as it makes them) or just showing the diff, to review yourself. **Close review** finishes with one (it's kept, and can be reopened: the tab says what it was of, with the agent's note, when it started, and how many of its comments are still open, resolved or dismissed, over **Reopen that review**); a review whose diff has nothing left in it, say once its changes are committed or pushed, closes by itself (not while the agent is at work on it, nor once you've reopened it). So does one whose folder has switched to another branch (or a detached HEAD) since it was started, or reopened: a review of a feature is confusing once the folder is back on master. It says which branches, is kept, and isn't reopened by switching back; reopen it yourself. Stopping the agent (**Stop**, or Escape in the prompt) while it is still writing a review asks first, since it ends the review: the review is dropped, and another can be started at any time; a review nothing running here is writing, and the agent hasn't touched for 3 minutes, says how long it has been quiet (it may have stopped, or be writing from a terminal, which vibe can't see), and closing it asks first, then drops it. The tab works in the top of the folder's git repository: start vibe there, as in the sandbox, which has only its folder, the agent can't use git on a folder below the top (vibe says so when it starts). A comment whose lines read differently now is marked as such. When lines above a comment come or go, it follows its code to its new line, and says where it was made. That happens when the diff is worked out, which is when the tab is first shown and on **Refresh**, so a comment the agent makes after changing code can sit on the wrong line of an older diff: when the agent's turn ends, the page asks vibe whether the code has changed since (a question that only looks: it moves no comment and closes no review), and if it has, says so beside Refresh while this tab is open (the diff is left alone, as you may be reading it), or, with another tab open, works the diff out afresh when you come back to this one. A turn that changed nothing does neither. Going to a comment that is on a file the held diff doesn't have (listed under "On files not in this diff") asks the same question, and says so only if the code has changed, in a toast with a Refresh of its own, since the comments pane can cover the note beside Refresh; with the diff current, that file simply isn't in it, and nothing is said. **Hide whitespace changes** in the bar leaves out what changed only in indentation or spacing (this browser remembers it). Tick a file **Viewed** to fold it away and dim it in the tree ("3/8 viewed"); if its change changes after, it's unticked and says so. When the agent
  updates the review (a comment, an answer, finishing it), a dot shows on the tab until you open it, or
  click or type anywhere in it if it's already open. A review that can't be read (damaged, or grown too large) says so on the tab, with **Start afresh**, which sets it aside in the review folder's `history/` and begins an empty one. Reviews are kept in
  `~/.vibe/reviews/<sandbox>/`, so they outlive the sandbox stopping or being rebuilt; `--migrate` takes
  them along, and deleting the sandbox deletes them. A sandbox built before this has no review folder
  until it's rebuilt.
- **Network log** — every host the sandbox has tried to reach, with hit counts and whether it was
  allowed or blocked, refreshing every couple of seconds while the tab is showing. Filter by status or
  search for a host. A blocked host has an **Allow** button, an allowed one a **Block** button; click
  a row to see everything sbx said about it. A dot on the tab says when a host is **newly blocked**:
  one you haven't seen blocked. Opening the tab clears it, and a host you've seen and left blocked
  (or chose to block) doesn't raise it again; one that was allowed and is blocked again does. A
  browser's first visit takes what's already blocked as seen, so a long history isn't news, and the
  dot is per browser. Hosts a rule now allows aren't counted. The Conversation tab says so too, with
  **Dismiss** (not told of these hosts again, in this sandbox) and, beside it, ▾ **Never tell me about
  these, in any sandbox**: for the hosts every new sandbox reaches for, such as an agent's telemetry.
  vibe keeps those in `~/.vibe/quiet-hosts.yaml` (safe to edit by hand) for every sandbox's page. They
  stay blocked, and this tab still lists them, marked **not told of**, with **Allow** as before and
  **Tell me again**, which takes a host off the list.
- **Network rules** — the rules that apply to the sandbox, a box to allow or block a host, and
  **Remove** for the sandbox's own rules. sbx forgets a sandbox's own rules (those scoped to it, made
  here, by approving a request, or with `sbx policy ... --sandbox`) when the sandbox is removed, so vibe
  keeps a copy in `~/.vibe/rules/<sandbox>.json`, taken afresh after every change made here, when a
  session ends, and just before a rebuild removes the sandbox; each copy replaces the last, so a rule
  you removed stays gone. A sandbox vibe makes again (rebuilt, re-composed, or removed with sbx and made
  anew) gets them back, and the rebuild says which; one that won't go back (a pattern this page
  refuses, say) is reported with the `sbx` command that would add it. The kit's rules come back with
  the profile, and global ones never went. `--migrate` takes the copy along, and deleting the sandbox
  deletes it.
- **Filesystem rules** — the same, read-only (sbx doesn't log filesystem access yet).
- **Activity** — how the day's time split between repositories and branches, for a timesheet, in every folder vibe has
  opened (the sandboxes it has, and those it ran in the last 14 days, even if deleted since); it is on the Profiles page too. Time
  is **measured** while a sandbox's page runs (a prompt, the agent answering, you typing or clicking on the page, a review
  comment, the folder's git status changing: vibe keeps a line for each, at most one a minute, in `~/.vibe/activity/`), and
  **estimated** (~) from git's record otherwise (HEAD's reflog and each branch's: commits, checkouts, merges, rebases, kept for a branch since deleted), read with go-git, as the
  Review tab reads, never by running git. Branches are grouped by the repository's name on origin, so every checkout of one is
  together. The day's time is rounded to the **nearest** step chosen on the tab (15 minutes, half an hour, an hour: kept as
  `activityRounding` in `~/.vibe/settings.yaml`) and shared between the branches in whole steps, the steps left over going to
  those with the most left over, so no branch is more than a step off and small tasks don't lose the day their sum. Switching to
  a branch, or pulling it, counts only when work follows; branches worked on at once each
  count in full, and the bars show each one's share of the day. Branches are grouped under their repository, whose heading has its
  total and share; both are in order of time, the longest first. The rows start closed, and one opens at a time: click a branch to see, side
  by side, a **Summary** of its day in 1 to 3
  lines and its **Commits** (yours, authored that day, with "merged master" and "rebased onto master" for those, `:bug:` codes
  drawn as emoji), each with a copy button. The summary is made by a one-shot Claude in the sandbox of the page you're on, without
  being asked, the first time a day's commits are shown and whenever they change; only the commits' first lines are sent, and
  summaries are kept in `~/.vibe/activity/summaries/`, shared by every vibe (one summarises at a time; the others say which). Its
  rules are yours to edit, in `~/.vibe/activity/summary-rules.md`, or on the Admin tab's **Activity summaries** card (linked from
  the tab's (i)), which has a week's rules too. A closed row says when its summary is being made, or failed, and has a copy button for its summary, with the branch's
  **ticket link** first when it has one: set it in the row's (i) (a Trello card, a Jira or GitHub issue, any web address), and
  the row gets a link to it. Links are kept in `~/.vibe/activity/tickets.json` by repository and branch, for every vibe, and
  forgotten once the branch is gone from every checkout and from origin, and nothing in the last 14 days mentions it.
  A row's **(i)** shows when it was worked on, and where. A branch with no time once rounded and no commits is hidden, behind a
  line that shows it. The arrows step through the last 14 days (the log and summaries are kept that long), and the date between them opens a list
  of the days kept; **Return to today** shows on any other day. **Week** shows the week (Monday to Sunday) as a pie by
  repository beside a column per day, stacked by repository, with a list of each repository's hours and share: pick one, in
  either chart or the list, to see its branches' week and days below. A branch's row opens to a **summary of its week** (up to
  10 lines, the most important first, under the rules in `~/.vibe/activity/week-summary-rules.md`) beside its commits by day,
  with a copy button; **Expand all** opens every row, and **Collapse all**, once all are open, closes them. Each repository keeps its colour (then a colour and a
  pattern: 45 of them) while it's worked on in the 14 days, kept in `~/.vibe/activity/fills.json`; **Colour-blind-friendly**
  (under the columns, kept as `activityColourBlind` in `~/.vibe/settings.yaml`) draws them in three hues told apart by pattern
  too, and is on by itself in the system's high contrast. The **(i)** by the step buttons explains how the time is counted. On today, **Needs
  attention** lists, as things are now, folders with
  uncommitted changes and branches with commits not pushed, asking GitHub (with this machine's `gh`) before saying so, as the
  local copy of a branch on GitHub can be out of date.
- **Admin** — what `vibe --info` shows of the sandbox, and what you'd otherwise go to a terminal for:
  start or stop it, rebuild it from its profile (`-r`), re-compose it with features added or taken away
  (`-C`), restore a backup of its profile (`--restore`), and save the agent's memories now. It also says
  which vibe and Docker SBX are in use (and, after an `--upgrade` or `--downgrade`, that the vibe installed
  is used once this sandbox's vibe is restarted), whether newer releases of either are out (with a dot on
  the tab when they are; hovering over the tab says which), and shows
  the sandbox's GitHub token, read-only, with a link to make or renew one on GitHub, and the other sandboxes whose token has expired or expires within 3 days (from vibe's records; `vibe --batch-git-token` renews several at once). An expired one, here or in another sandbox, puts a dot on the tab. Each action shows the
  command it matches and asks first, and nothing that takes the sandbox away runs while the agent is
  answering. An action taking far longer than it should (3 minutes for start, stop or saving memories,
  15 for a rebuild) is flagged as possibly stuck, with what to check, while vibe keeps waiting for it;
  **Cancel** on the action's card ends it (a rebuild asks first, as it may leave the sandbox half-made),
  and the card then says what state the sandbox is in. `vibe --cancel` does the same from a terminal.
  When the sandbox is stopped or rebuilt, from here or with `vibe --stop` or sbx, vibe keeps
  serving the page; the terminal session attaches again once the sandbox is back (Ctrl-C ends vibe).
  Its **Agent permissions** card chooses the `--permission-mode` the Conversation tab's agent runs in (Bypass permissions,
  the default, as the sandbox is the boundary; Auto; Accept edits; Manual; Don't ask; Plan), kept as `permissionMode:` in
  the profile's `user-preferences.yaml` and told a running agent before your next prompt. It says the mode the agent
  reports being in, and warns, there and in the Conversation tab's status balloon, when that isn't the one chosen, with
  Claude Code's own words when it refused the change: an organisation's managed settings can disable bypass, and Claude
  Code then runs in another mode without saying so (in Manual nothing that needs approval can run, as nobody can approve
  it here). When it's bypass that was refused, the warning has **Use Auto**, which such a policy allows. Each time Claude
  Code refuses the agent something, the conversation says so in a line of its own, with why and the mode it was in, a
  button for the mode that would have let it through (**Use Bypass permissions**, or **Use Auto** where bypass is what
  was refused; none in bypass itself, where Claude Code still refuses a few things), and **Agent permissions…** to the
  card. When the mode the agent is in, as Claude Code reports it, isn't the one chosen, an amber label beside Send says
  so (as chosen, there's nothing to say, and nothing is shown); pressing it opens the card.
  It also edits your [instructions to the agent](#your-instructions-to-the-agent): **Save** asks what to do when the file has
  changed on disk since (merge, overwrite, or reload), and **Optimise** asks the agent for a tidier
  version, leaving out what's repeated or already in the universal file, for you to **Accept** or
  **Revert** (Ctrl-Z works throughout). While a session is attached, vibe keeps its messages out of the
  terminal, which is the agent's screen then, and prints them when the session ends; the terminal's
  title says when the agent is optimising.
- **Profiles** — every profile on the machine, with the sandboxes built from it, to clean up what's
  trash: the same as [`vibe --cleanup`](#usage), with the same flags and the same rules. Each sandbox's row has its folder
  and the branch checked out there (or "detached at" a commit, or "not a git repository"), read from the folder's git
  HEAD by vibe itself (no git, no sbx) when the tab is shown, and again when its sandboxes change. The filter (`/`
  gets to it, Esc clears it) narrows the list to what matches every word typed: names, folders,
  features, and words like `running`, `stopped`, `out of date` or `trash`; a profile whose name matches
  shows all its sandboxes. Selections the filter hides still count, and are listed when deleting. **Select likely
  trash** selects profiles with no sandboxes, profiles whose sandboxes are all gone, and sandboxes gone
  from sbx or whose folder is gone; **Delete selected…** lists exactly what will go, by name and path,
  and asks once. Selecting a profile deletes all of it, with its sandboxes. What can't be deleted says
  why: this page's own sandbox, a sandbox with a vibe attached, and profiles that ship with vibe. Each
  row also has what can be done to it: a sandbox can be started with a vibe of its own (**Start…**, as from the power menu: sbx stops a
  sandbox nothing is attached to within a minute, so starting one alone would do nothing lasting), stopped (as `vibe --stop` does), rebuilt
  (and left running or stopped as it was), or updated when it's out of date; a guided profile can be
  re-composed (its sandboxes rebuilt after) or, when it or a sandbox of its is out of date, updated as
  `--update-sandboxes` would. This page's own sandbox is the Admin tab's to work on, and one with a vibe
  attached can only be stopped. Each action runs as the page's one action at a time, with **Cancel**,
  like the Admin tab's, and anything that rebuilds asks first.

Every change shows the exact `sbx` command it will run and waits for you to confirm. A change only ever
adds or removes a rule scoped to *this* sandbox: global and org rules are listed but not touched, and a
rule that would match every host (`*`, `**`), or far more than one site (`*.com`, `*:443`, `0.0.0.0/0`), is
refused — that is for the sbx CLI. The network log offers **Allow** only for a single host: what's logged is
whatever the sandbox asked to reach, so it can be a pattern of the agent's making.

The page needs `sbx` to be signed in (`sbx login`), the same as `sbx policy` does; until then it says so.

The agent's sign-in is tried, not only read: `claude auth status` only says that a credential is set, so each time vibe
starts the sandbox (headless, as for the page, or with a terminal session, where it says nothing on the terminal, which is the agent's) it tries the agent with a tiny prompt (`Reply with OK`, on Haiku, kept out of
the conversation), and the Admin tab's **Sign-in** card says what it found. A key Anthropic refuses, or a sign-in that has
lapsed, shows as **Refused** or **Signed out** there, in vibe's log, and on the Conversation tab, before you send anything; a try that fails some other way (Claude Code saying it couldn't verify the sign-in, say) shows as **Check failed**, with **Sign in** all the same.
A sandbox found stopped and started again (sbx stops an idle one; the page wakes it) is tried again only if the last try
didn't work: a refused key costs nothing to try, and one that works would cost tokens at every wake. The try costs about 600 tokens (it loads none of the agent's tools, MCP servers or instructions; an older Claude Code that doesn't know the flags for that gets the agent's whole set-up, about 35,000); the card's checkbox turns it off for the profile (`checkSignIn: false` in its
`user-preferences.yaml`). **Check now** tries again, as does storing a new key, and signing in from the card. A sandbox
keeps the credential it started with: signing in replaces sbx's (a key becomes your subscription), but a running sandbox goes
on with the old one. So a sign-in whose check doesn't then answer (refused, or failing some other way: a sandbox still on its
old credential doesn't always say it is refused) rebuilds the sandbox, then tries again (a minute or two; the agent's memories
are kept): a restart never brought a sign-in to the agent, a rebuild always did. A new key still refused restarts it instead,
a restart being enough to bring a key to the agent; when
that would stop something (work the agent left running, a terminal session, the page's own vibe's included, a shell opened with `vibe -c`) the card says what, with **Restart anyway** (**Rebuild anyway** for a rebuild).
sbx fixes how it hands a sandbox its credential when it makes the sandbox, and one made while sbx held an API key is handed
that key for good (its `SBX_CRED_ANTHROPIC_MODE` is `apikey`), whatever you sign in with. A key still refused, or failing
some other way, after its restart offers **Rebuild now**. A prompt that meets a refused key mid-turn
(Claude retries one for minutes) is stopped at the first refusal, and the Conversation tab says why and what to do. A sandbox made while sbx held an API key, while sbx holds a sign-in now (however it got
there: the card, `sbx secret`, another sandbox's sign-in), shows as **Needs a rebuild**, on the card (with **Rebuild now**) and the
Conversation tab: its agent fails however it is signed in, and not always as refused. vibe asks sbx what it holds only for such a sandbox.

When sbx has been signed out of Docker (`sbx logout` does it, and stops your sandboxes), a sandbox sbx has stopped can't be
woken. With no terminal to answer on (as vibe runs it for the page), `sbx exec` fails at once, pointing to `sbx login`; on a
terminal it starts a sign-in flow and waits for a browser. vibe recognises both (the command it names, and the flow's
docker.com address, not sbx's words), and says sbx is signed out at once, with the Sign-in card on the Admin tab to put it
right, rather than waiting out the start. That address is never shown to you: a wake runs a command in the sandbox, whose
output the agent can make, and an address printed there could be a Docker sign-in of the agent's own that you would be
authorising. A failure nothing recognises (sbx may have reworded it) is the last resort for
`sbx login`, asked at most once in two minutes: it is the host's own sbx that prints the address then, and signed out the
message gives it, with the code; signed in, it finishes without one, and the message says signing in isn't the cause. Whatever it finds, the message says that it was asked and to report what sbx said, since it only runs for a message vibe doesn't know. Be aware that the agent can make it run: a failed wake is the output of a command run in the sandbox, which the agent can make print and fail as it likes, and nothing tells that from sbx's own failure, so a sandbox that wants to can have your `sbx login` run, at most once in two minutes. Signed in that does nothing (it says you are signed in); signed out it leaves a sign-in code to expire, which is never shown to you. Any other
failure to start a sandbox is given in sbx's own words, shortened (300 characters, control characters removed). What sbx
printed for a wake that failed or was slow, whole but for control characters and 64 KB, is kept in
`~/.vibe/sbx-wake.log` (it starts again at 256 KB), as the first and last failure of a run of tries and not each. A sandbox being
waited for (at session start, and for its memories) is given up on at once when sbx is signed out. The page brought back into
view wakes the sandbox, and one that finds sbx signed out is passed on to the page, which shows the same banner (and Admin
card) a failed prompt does, without a prompt. Any vibe command run on a terminal (and not with `-f`) whose sbx
command finds sbx signed out of Docker (`vibe -c`, `--stop`, `--list`, a start, a rebuild) offers `sbx login` there, and once
you are signed in runs that sbx command again, once: if it fails again, vibe says so and stops, rather than asking again. It is
offered at most once per vibe command, and not once the page is up (the page asks sbx on its own, and a terminal session may
hold the terminal): the page's Sign-in card is for that. A sign-in sbx can't make because the one it holds has expired
("token has invalid claims: token is expired") has vibe offer to sign sbx out and in again for you: signing out stops every
running sandbox, so it asks first, naming the vibe sessions it would end (and defaulting to no when there are any); said no to,
it says how to do it later. Unless this machine's clock is off (checked against github.com's): every token Docker hands out
then looks expired on arrival, in the same words, so vibe says to fix the date, time or timezone instead, and leaves your
sandboxes running.

The page follows your system's light or dark setting. To have it differ (to try the other theme without changing your whole
desktop), the power menu at the top right ends with **System theme** (the default), **Dark theme** and **Light theme**: the
one the page is in is ticked. The choice is kept in this browser, in a cookie (`vibe-theme`, for a year), not in vibe's
settings. A browser shares a host's cookies between its ports, so one choice holds for every sandbox's page and the Profiles
page, and a page that is open follows a choice made in another within a few seconds (at once when it comes back into view).
It is applied before the page is drawn, so it doesn't flash the other theme first. Choosing **System theme** goes back to
following your system. (`localhost` and `127.0.0.1` are different hosts to a browser, so each has a choice of its own.)

Its address is the same at every start (the port is kept in the sandbox's instance record, and so is a
secret token, in `~/.vibe/companion/<name>.token`), so a bookmark keeps working. The page lives as
long as vibe does: when the session ends it shows "vibe is not running for this sandbox", and
reconnects by itself when you run vibe again. So that's hard to miss, the tab's icon gets a red cross
and the page goes behind frosted glass saying so, within a few seconds, even in a background tab;
**Dismiss until it reconnects** clears the glass (the cross and the status top right stay). Both go
when vibe is back. A second vibe for the same sandbox leaves the first's page
be and just prints its address.

Because the page can change what the sandbox may reach, it is built to be out of the sandbox's reach: it
listens on `127.0.0.1` only, answers only requests for `localhost`/`127.0.0.1`/`::1` on its own port (so
not DNS rebinding, and not anything sent through `host.docker.internal`), needs the token on every call
(it rides in the URL's `#fragment`, which browsers keep from servers and logs), takes changes only as
same-origin JSON POSTs, and shows host names as text, never markup. The token is never written into the
sandbox.

**Headless.** `vibe --headless [path]` (`-H`) is the companion page with no terminal attached: for a
sandbox that already exists (run `vibe` there once first, as creating one asks a few things), it brings
it up to date as a session start does, starts it if it's stopped, runs its start-up, and serves its
page, which is then where you work with it.

It does that from a vibe it leaves running in the background: what needs your terminal (another vibe
in the folder, the countdown to rebuilding an out-of-date sandbox) happens first, then it waits for
the background vibe to say its page is up, prints the page's address and where it logs
(`~/.vibe/logs/<sandbox>.log`, started afresh each time), and gives you your terminal back. If the
background vibe can't get going, the end of its log is shown, and it exits non-zero. Running
`vibe --headless` again while one is running just points at it. To use the page from another machine,
`vibe --info` gives the `ssh -L` command that forwards its ports there. The agent has to be logged in
already: nobody sees its login screen. Each time the sandbox starts, a headless vibe checks, and warns in
its log if it isn't (when sbx leaves logging in to the agent; when sbx supplies credentials itself, vibe
can't tell, and says nothing). A prompt from the page that fails for it says what to do: `vibe` in the
folder, in a terminal, then `/login` there. Plain `vibe` in the folder attaches a
terminal alongside it, without asking: the headless vibe carries on serving the page, and an
out-of-date sandbox isn't rebuilt under it (`vibe --restart` does that). Rebuilding or deleting (`-C`,
`-r`, `-R`, `--delete`) still asks what to do about it first.

**`--restart`** ends whatever vibe has the folder (in a terminal or headless, saving its agent's
memories, and leaving the sandbox running) and takes over **in the mode the one it ended was in**: after a headless vibe,
a fresh headless vibe, to pick up a new vibe after `--upgrade` say; after a terminal session, a terminal session. So
`vibe --restart` is all that needs typing, whichever it was. `--terminal` or `--headless` with it says otherwise (`vibe --restart --terminal`
gets a terminal on a headless sandbox), and says so by being used; where it only repeats the mode that would
have been kept, vibe says it needn't have been typed. With nothing running, it starts as plain `vibe` does. It asks first when that would interrupt something: another
terminal's session, an agent part-way through a turn, or work the agent has running in the background, which ends with it (it asks the other vibe's page). `-f` doesn't
ask; with no terminal and no `-f`, it says what would be interrupted and doesn't. A folder held for a
rebuild isn't restarted. `vibe --stop && vibe --headless` restarts the sandbox too. `vibe -r --headless` (or `-R`, `-C`) rebuilds the sandbox and then goes headless, as `vibe -r --no-start && vibe --headless` does: the rebuild's questions come first, at your terminal, as they would without `--headless`, and nothing is started if the rebuild fails. It doesn't go with the other actions (`--delete`, `--info`, `--stop` and so on). `--foreground` keeps it in the
foreground instead, for tmux, `nohup` or a systemd user unit.

It carries on until another vibe asks it to stop (or, in the foreground, Ctrl-C or SIGTERM), and then
saves the agent's memories (after Ctrl-C, it leaves the sandbox running).
`vibe --stop` ends it too (asking first, as `--restart` does, when its agent is part-way through a turn or has work running in the background), then stops the sandbox: with no terminal, nobody would see it carry on
without one, still running an old vibe after an `--upgrade`, say. Stop on the Profiles page does the
same. Stop on its own page's Admin tab stops just the sandbox and keeps the page up, as you're looking
at it; its Start brings the sandbox back, and vibe runs its start-up again. sbx itself stops a sandbox
about a minute after nothing is attached to it. So while the page is in view, it keeps the sandbox
awake (a tiny command in it every 20 seconds), and so does vibe while the agent is at work, answering
or with something it left running (a review page, say), page in view or not; otherwise, out of sight, it
lets sbx stop it, and starts it again
as soon as you're back (unless it was stopped on purpose). The page's own background checks never wake
a stopped sandbox, and the clipboard pane keeps its page while its server is away, picking up again by
itself when it's back. A prompt sent while the sandbox is stopped starts it first, saying so in the
conversation, and is answered once it's up (or says why it couldn't start, after three minutes).

**`vibe --manage`** serves the Profiles tab on its own, for no sandbox or folder: every profile and
sandbox, to clean up, without a session open. It keeps its own port and token (in
`~/.vibe/companion/manage/`), so its address stays the same, and serves until Ctrl-C. Run it again while
it's being served, and it opens the one already there.

`companion:` in `settings.yaml` (bundle or profile) sets what happens by default: `open` (the default —
serve it and open the browser), `serve` (serve it and only print the address — for when you have a bookmark,
or no desktop), or `off`. `-N/--no-companion` turns it off for one run. vibe doesn't open a browser
over ssh, or on Linux without a display; it prints the address instead.

### CPUs a sandbox gets

`sbx` gives a sandbox every CPU of the host's unless told otherwise, so a build in it (`dotnet build`
with all cores, say) can leave your machine nothing to run vibe, your browser and `sbx` itself on:
the companion page then goes slow, and may say vibe has disconnected. vibe tells `sbx` how many to
give (`sbx create --cpus`): the `cpus` setting, and when there's none, **half the machine's**,
rounded down. A new sandbox asks, offering any number from 1 to one less than the machine has, so
the host always keeps one, in a list that scrolls and narrows as you type (like the timezone one). It's the same question as the memory one: `-f`, or no terminal, uses the
setting, or half. A `cpus` more than the machine can spare is lowered to the most it can.

A sandbox's memory and CPUs are kept in its record, so a rebuild keeps what it was created with, not
whatever the settings say by then (a sandbox made before vibe kept them uses the settings). A rebuild
you start at a terminal (`-r`, `-R`, `-C`) asks both questions again (and which agent it runs), starting on the sandbox's own
values: it's the way to change them. With `-f`, `--update-sandboxes`, `--migrate` or the page's
Rebuild, nothing is asked and the recorded values are kept. A sandbox already built keeps the CPUs
it has until it's rebuilt.

### The agent's light

Beside the CPU and memory bars, a small light says whether the agent is busy: it blinks while the
agent is working on a prompt from the Conversation tab, more slowly while it has answered and left
something running (a server, a watcher), amber if it has been quiet for minutes and may be stuck, and
is dark when the agent is idle. It's there on every tab, so it says so when the Conversation tab has
nothing new to show; its tooltip says what it is for. It follows the conversation the page has with
the agent: work in an attached terminal session isn't seen, and agents the page can't talk to have
no light.

On the Conversation tab, the round **i** button left of **New conversation**, at the tab bar's end, says what the agent has
going on, in a balloon below it, so it takes no room above the conversation. What resolves itself (work left running in the background, a context being
compacted) pops up and closes itself after 5 seconds, and the button keeps a pulsing blue dot while background work runs.
What needs you ("no output for at least N minutes", a stop that hasn't taken effect) pops up and stays until it is no
longer true or you close it, with a steady amber dot. Clicking the button shows the list at any time (or that there is
nothing); it then stays open until you close it (the button again, its ✕, or Escape). While background work runs, the
balloon has a **Stop it** (or **Stop them all**) button: between the agent's answers it is the way to stop that work.
Each task is listed by the label the agent gave it as it started it ("Wait for PR #43's CI to finish"), with the command
itself in a row beneath, closed until you open it; a task the agent gave no label is listed by its command, as before.
Anything that changed while you were on another tab, or in another window, pops up when you come back.

### CPU and memory bars

At the far right of the companion page's tab bar, whichever tab is showing, two small bars say how busy
the sandbox is:

```
CPU (12 cores) [====      ]
MEM (8g)       [=====     ]
```

CPU is the share of the time the cores were busy over the last few seconds; memory is what the sandbox
can't hand back on demand (the page cache isn't counted), the same as `--info`'s "mem used". The labels
say what the sandbox was given. A bar turns amber from 70% and red from 90%; the tooltip has the figures
and how old they are, and a screen reader is told the percentages. Both are read from inside the sandbox
every few seconds, in the background, so a sandbox with every CPU busy never holds the page up: when it's
too slow to answer, the bars grey and say how long ago they were read. A stopped sandbox shows empty,
greyed bars and isn't woken to be measured. In a narrow window the bars move toward the tabs, then scroll
with them.

### Letting the agent push

Out of the box, the agent in a vibe sandbox has no git credentials: it can commit, but you push — and
so you read the code first. If you'd rather hand the agent a plan that takes a few commits and let it get
on with it, a new sandbox can be given a GitHub token. It's opt-in, and never required: creating a
sandbox asks, and no is the default answer.

- **no** — you commit and push yourself.
- **your default token** — the one `vibe --setup` stored, if you stored one.
- **a new token just for this repository** — vibe asks how long it should last (7, 30 or 90 days;
  7 to start with), then opens GitHub's page for a new fine-grained token, filled in with a name
  (`vibe <sandbox>`), the repository's owner, that expiry and the permissions the agent needs
  (Contents, Pull requests and Workflows: read and write; Actions, Commit statuses and Issues: read, so the agent can
  watch CI and read what failed). GitHub doesn't let a link choose the
  repository, and its form starts on *All repositories*, so vibe lists what's left for you to do there
  first, and waits for enter before opening it: change *Repository access* to *Only select
  repositories* and choose the repository, check the permissions, generate the token, and paste it
  back into vibe (each picked out in its own colour, unless `NO_COLOR` is set).
- **a token you already have** — paste it.

Whichever you pick, the token shows as a `*` per character as you paste it (so a paste that came out
short, or twice over, is plain to see; a token pasted twice is caught and asked for again), and vibe
checks it with GitHub. It shows whose it is and when it expires, and checks it can push to the folder's
repository (the `origin` remote) by asking for what `git push` asks for first, which changes nothing.
For a token GitHub turns down, or one that can't push there, vibe asks what now: *try again* (paste
another), *use it anyway*, or *continue without a GitHub token*. A classic token (`ghp_…`) or the one `gh auth token`
prints (`gho_…`) works, but reaches every repository your account can, so vibe warns you about it.
A fine-grained token that can push is also checked for the owner's other repositories it was given.
GitHub can't be asked that directly: its repository list shows every repository the token can read,
and every token can read every public repository, your organisations' included. So vibe reads that
list for the owner's repositories alone: a private one the token can see at all is one it was given,
and each public one gets the same harmless push check, several at a time (up to 300 of them; vibe says
if there were more). If the token reaches any of them (it was left on *All repositories*, or given an
extra one), vibe warns, lists them, and asks what now: narrow it on GitHub (editing a token's
repository access doesn't change the token) and have vibe check again, use it as it is, try a
different token, or continue without one.

vibe then asks what the agent should be told about pushing, beyond never force-pushing, which it is
always told: *only work in a feature branch*, and *never push the default branch* (open a pull request
instead). Both start deselected. These are instructions to the agent, not enforced by anything. If you
need the default branch protected, set up a branch rule on GitHub.

The token never enters the sandbox. vibe gives it to sbx as the sandbox's own secret
(`sbx secret set github --sandbox <name>`, on stdin), and sbx's proxy adds it to the sandbox's requests
to GitHub, so `git push` over HTTPS and `gh` both work in there. The agent's rules go in
`~/.config/vibe/git-push.md` in the sandbox, and every sandbox's agent instructions point it there.
If `origin` is an SSH URL, the agent is told to push over HTTPS, since the proxy only covers HTTPS.

Git won't commit without an author name and email, and a sandbox can come without them (its `~/.gitconfig` is
sbx's to make). So at every session start vibe looks at the agent's global git config, and if the author is
missing, says the agent can't commit, and whether it can push (a local commit is yours to throw away; a pushed one
isn't), and offers to give it the author from your own global git config (`git config --global user.name`
and `user.email`), showing what it would use; it only fills in what's missing. With a terminal session it asks at the
terminal (`-f` says yes). With `--headless` it asks on the companion page instead, in a dialog over the whole
page that has to be answered: *Give it my author*, *No, leave it*, or *Later*. *Later* leaves a reminder above the
conversation's prompt (with *Fix…* to answer after all, and *Dismiss*), and it asks again whenever the sandbox is next
started. Your answer is kept in the profile's `user-preferences.yaml` as `gitAuthor: import` or `gitAuthor: leave` (see *Choices kept for a profile*; `--re-create` keeps it unless you say no). `import` gives a sandbox missing an author yours without asking; `leave` never asks and leaves
it as it is. To decide without being asked, write `gitAuthor: import` or `gitAuthor: leave` in a profile's `settings.yaml`, or in
`~/.vibe/settings.yaml` for every profile at once; a choice kept in the profile's preferences wins over them, and the profile's `settings.yaml` over the global one.
Whenever an answer is kept (a real yes or no, or `-f` saying yes, or a click on the page) vibe says so, once, with how to undo it: which profile it applies to, the line to delete in its `user-preferences.yaml` to be asked again, and what to change it to for the other answer. A kept answer applies to every sandbox of that profile.

vibe remembers when the token expires (GitHub says, when vibe checks it). From three days before, every
session start says so; once it has expired, the session start asks whether to renew it there and then
(with `-f`, or no terminal, it only says so). Renewing opens GitHub's list of your tokens: click the
sandbox's, then *Regenerate token*. That gives a new value with the same repository and permissions,
so there's nothing to pick again; choose how long it should last, and paste it into vibe, which checks
it and hands it to sbx. A running sandbox picks up the new token straight away. The agent's rules
carry the expiry date too, and tell it that if GitHub stops taking the token, it should stop and ask you
to run `vibe --git-token`, not look for another way to push. If the token has gone from GitHub's list,
make a new one instead.

The default token `--setup` stores lasts 30 days unless you pick otherwise, and `--setup` renews it
the same way. Renewing or replacing it offers the new value to every sandbox that was given the
default, since the token they hold stops working once it's regenerated. A new sandbox isn't offered an
expired default.

`vibe --git-token [path]` gives an existing sandbox a token, renews or changes the one it has, or
takes it away. Renewing is its first choice, picked to start with when the token has expired or is
about to. A rebuild
(`-r`, `-R`, `-C`) keeps the token and rules the sandbox had; `--delete` and `--cleanup` remove them.
`vibe --info` shows whether a sandbox has one. With no one to ask (`-f`, or no terminal), a new
sandbox gets no token unless `--git-token-env VAR` names an environment variable holding one (never
the token itself on the command line, where anyone on the machine can read it). That token is
checked the same way, and turned down if GitHub won't let it push, unless `--git-read-only` says read-only is what you
want. `--git-rules` picks the rules.

**Read-only.** A token that can see the repository but not push can still be useful: the agent fetches, pulls and reads
with `gh`, commits, and tells you what is ready for you to push. On a terminal, vibe offers it as a choice beside *try
again* and skipping; a script says so with `--git-read-only` (with `--git-token-env`), and without it such a token is
turned down as before. The sandbox is recorded as read-only: `--info`, the Admin tab and the batch's list say so, and the
agent's instructions are about reading from GitHub, not pushing (its rules for pushing are kept, for when it can push).
The check from inside expects GitHub to refuse a push ("read-only, as chosen"), and says plainly if it doesn't. In a
batch, a sandbox whose repository the token can only read is given it read-only only if that was accepted (on the
terminal or with the flag), and the summary says which; otherwise it is skipped. Renewing keeps a sandbox read-only
unless the new token can push; whenever a read-only sandbox is given a token that can push, by any way, vibe says it isn't
read-only any more.

`vibe --batch-git-token` is for when several sandboxes push with the same token and it has been
regenerated, which kills the old one in every sandbox holding it. It lists the sandboxes vibe knows
(each with what its token is now, from vibe's own records: GitHub isn't asked), with none ticked: type
to narrow the list (it matches the folder too, not just the name), Space ticks the highlighted one, Ctrl-A ticks everything shown (or unticks it), Esc
clears what is typed and then quits, and ticks stay when the filter hides them. Then you choose the
token once (your default, a new one, one you have, or the one another sandbox has), and it is given to
each ticked sandbox, keeping that sandbox's own rules (`--git-rules` sets them for all). The token is
checked with GitHub against each sandbox's repository: one it can't push to is skipped, and the rest go
on. It is given to 4 sandboxes at a time (`--jobs N` says otherwise; 1 is one after another): a spinner says
how many are done and which are under way, each one's lines are shown together when it is done, and the
run says how long it took. A sandbox that isn't running is not started to be given its token (nor by
`--git-token`, which works the same way): its agent's instructions for pushing are written at its next
start. Each running sandbox that got the token is then checked from inside: a dry-run push (it sends nothing) from its workspace
to its repository, as the agent would push, which GitHub refuses when the token the sandbox has may not push. (GitHub's own API
can't say: it answers with your account's access, not the token's.) A sandbox that isn't running isn't started for it. `--git-token`
does the same check. The summary says which got it, with old and new expiry, what the check found (a sandbox GitHub refused is
marked ⚠, with how to try again), and which didn't get it, and why. On a terminal
it asks; a token is never typed into the page.

For a script, name the sandboxes instead of ticking them, and give the token in a variable:
`vibe --batch-git-token --sandboxes a,b,c --git-token-env GITHUB_TOKEN`. A name vibe doesn't know is refused
(saying which) before anything is given; the token is checked and given as above, never made your default
token; and it exits with an error if any sandbox didn't get it. `--sandboxes` on a terminal without
`--git-token-env` names the sandboxes and asks only which token.

### Choices kept for a profile

What you choose through vibe for a profile (the Claude theme, whether a sandbox with no git author is given yours, and the model and effort the Conversation tab asks for) is kept in `user-preferences.yaml` in the profile's folder:

```yaml
theme: amber
gitAuthor: import
model: opus
effort: high
```

It's yours to edit (delete a line, or the file, to go back to being asked, or to the default), and vibe keeps what else you put in it, comments included, when it changes a line. It is not part of what composing a profile wrote, so choosing something never makes a profile look as if it had been edited by hand (which would leave it out of the automatic updates), and it carries across `-C/--re-compose` and an automatic update; `-R/--re-create` makes the profile afresh but keeps this file: with `-f` it is kept without asking, and otherwise vibe lists what is in it and asks whether to keep it (Enter keeps it). Answering no deletes it with the rest of the old profile. What a choice is, when more than one place says: the profile's preferences, then the profile's `settings.yaml`, then `~/.vibe/settings.yaml`.

A profile vibe generated (guided) has a `README.md` in its folder saying so: its files may be edited, but a re-compose or an automatic update replaces them (after backing the profile up; `vibe --restore` lists the backups), while `user-preferences.yaml` and `agent-instructions.md` are yours and carried across. It's not part of what makes a profile out of date or edited, so rewrite or delete it freely; vibe adds it again only when there isn't one, and never to a profile you made by hand.

Vibes before v0.1.146 kept the theme and the git author answer in files of their own (`claude-theme`, `git-author`), and the model and effort in the profile's `settings.yaml`, and moved them here. That is no longer done: such a file (in an old profile restored from a backup, say) is not read, and counts as an edit to the profile, so delete it and choose again. A `model:` or `effort:` in `settings.yaml` is still read, after this file's.

### NuGet packages and private feeds

The `dotnet` feature gives a sandbox the host's NuGet **package cache**, read-only, and nothing
else of `~/.nuget`: its config (private feeds' addresses and credentials) and its plugins stay
on the host, and the agent can't plant code in a package your own builds then run.

- **Packages the host already has** are used as they are.
- **Code that looks for packages itself.** NuGet and MSBuild use the fallback cache; code that finds a package's assemblies on its
  own (`Microsoft.Extensions.DependencyModel`, which RazorLight uses to compile templates) doesn't look in a fallback folder, only in the
  probing paths the app runs with, `NUGET_PACKAGES`, or `~/.nuget/packages`. For a package whose assemblies aren't copied to the output
  that failed with "Cannot find compilation library location for package". The feature sets `GenerateRuntimeConfigDevFile=true` in the
  sandbox, so the SDK writes the fallback cache into `runtimeconfig.dev.json` as a probing path (not with `nuget: overlay` or shared, where the cache is `NUGET_PACKAGES`).
  The setting applies to every build in the sandbox, and each leaves a `bin/**/*.runtimeconfig.dev.json` in the workspace, which your
  host sees: it names the sandbox's own cache (`/home/agent/.nuget/packages`, which a host doesn't have, and the runtime ignores a probing
  path that isn't there) and your cache. It is a build output, not source: leave it to your `.gitignore` for `bin/`.
  `link-nuget` runs at every session start, under `sudo`, which drops the variables the sandbox was made with, so it reads them from PID 1's
  environment, where they stay. A changed script only reaches a sandbox by rebuilding it, whose first boot has the variables: what this
  adds is a log that doesn't say "nothing to do" at each later start, and a first boot that failed being put right at the next.
- **Public packages** (nuget.org) the sandbox restores itself, into a cache of its own, with your
  cache as a read-only fallback beside it. The files the sandbox's restore writes
  (`obj/project.assets.json`, `obj/*.nuget.g.props`) name the sandbox's cache, so your IDE needs
  its own restore after a fetch (see below). `nuget: overlay` in `settings.yaml` is an
  **experiment** that overlays your cache at its own path in the sandbox instead, so those files
  name your cache's path and your IDE resolves them once the packages are in it. It isn't the
  default because a restore that needs a version *beside* one your cache already has fails with
  "Permission denied" (the overlay shows every directory from your cache as root's, which the agent
  can't write to). It also needs a disk that survives sleep in the sandbox and a cache path with no
  comma or colon, and falls back to the above without them. `vibe-nuget fetch` makes the sandbox look
  again for a package it had looked for before you fetched it, since an overlay keeps its "not found".
- **Your IDE and what the sandbox restored.** What the sandbox restores from nuget.org lands in its
  own layer, which your IDE (Rider, say) can't read: references go red until your cache has the
  packages. The Admin tab's **Packages** card, whose second part is **Packages your IDE can't see** (the first, **Packages the agent asked for**, is the requests below), says how many packages the
  sandbox's restores left that your cache lacks (it reads the `obj/project.assets.json`
  files in the sandbox's folder, as data, and checks each name and exact version), lists them by
  framework, and **Fetch them** downloads them on this machine, with your own NuGet config, into your
  cache, in one restore per framework, with a bar across the top of the card showing how many of them are in
  your cache so far (the host counts them there, since a restore says nothing until it ends). Pressing Send on the Conversation tab looks first: if some are missing, or the agent has requests waiting for your approval, a dialog holds your prompt and asks what to do: **Review them** (takes you to the Packages card), **Fetch them first** (the agent that builds would download its own copies, which your IDE can't see), **Send anyway** or **Cancel** (Escape is the same); Send stays pressable, and each press asks again; with `packages: allow` they're fetched first without asking, and your prompt goes when they're in. The Admin tab's dot says when there are some to fetch; with
  `packages: allow` they're fetched without asking. A package no feed has is named and left. Each project's
  own resolved set is fetched as its own restore (what two projects resolved needn't be consistent together,
  and NuGet refuses a mix), and when NuGet fails on a package it won't name, vibe finds it by restoring halves,
  says which and what NuGet said, and fetches the rest. It's
  the same fetch, into the same place, as a package the agent asks for: only the sandbox's own
  packages are never moved into your cache, since a file the sandbox wrote there would run on your
  next build. After a fetch, restore in the IDE if it still shows red: the files the sandbox generated
  name its own cache first (with `nuget: overlay`, they name yours).
- **Before it restores or builds**, the agent asks `vibe-nuget status` what you have waiting (requests to approve, packages your IDE can't see), and is told to say so and wait, not to download its own copies meanwhile. That's the agent's instructions, not something vibe enforces; the Conversation tab's own check on Send (above) is the one that holds your prompt.
- **After you fetch what the sandbox downloaded itself,** the files it generated (`obj/project.nuget.cache` and the like) still name its own copies, since its own cache is looked in first, and a restore, `--force` or not, leaves it so. Your IDE heals that with a restore of its own. `vibe-nuget status` tells the agent, and `vibe-nuget tidy` does it: it drops the sandbox's own copy of the packages those files name that your cache has too (nothing else, and never anything outside the sandbox's own cache), and the build's derived path caches; the agent's `dotnet restore` after that writes files naming your cache. Run it again and it finds nothing to do. The Conversation tab says so while it's so, with a button to ask the agent: once
  asked, it says the agent is tidying up until its turn ends, and then, if a project still names the sandbox's copies (one outside
  the solution it restored, say), that its tidy-up didn't reach every project, with the button again.
- **A package from a private feed** the sandbox can't sign in to. When its restore fails with
  `NU1101` or `NU1102`, the agent asks you for it with `vibe-nuget fetch <id> <version>`. The
  request waits on the companion page's **Admin tab**, with what it is to your project (a new
  package, an upgrade or a downgrade from what the default branch has, or one already used
  that's only missing from your cache, worked out from the project's files and not from the
  agent's word). Tick what to allow and press the button, which says what it will do (**Allow all 3**, or **Allow 2, deny 1** when you've unticked one; what you leave out is answered at once, so the agent isn't left waiting, and told it may be a slip so it asks you), or **Deny them all**; a line on the card says what you decided; vibe then
  fetches them on this machine with your own NuGet config, so every feed and credential you have
  works with nothing to set up, into the cache the sandbox reads. What you approve together is fetched together, in one restore for each target framework, by the same
  code that fetches what your IDE can't see; a package NuGet fails on fails its own request, in NuGet's words,
  and the others still come. Set `packages: allow` in
  `settings.yaml` to skip the asking.
- **vibe never restores the agent's project** on the host, which could run its code. It restores
  a throwaway project of its own, for exactly the package asked for, with `Directory.Build.props`,
  `.targets` and `Directory.Packages.props` switched off.
- **A `nuget.config` in the sandbox's folder** is used for a fetch only once you approve it on the
  Admin tab, which shows its sources and warns of any that take the name of one of yours (the
  credentials you keep for that name would be sent to the new address). An approval is of the
  file's content: any change asks again.
- Requests are answered while vibe is running for the sandbox with its companion page served
  (not `-N`, nor `companion: off`); otherwise they wait. A sandbox whose folder holds vibe's own
  (your home folder, say) or NuGet's gets no fetches, and says why: the agent could change what
  a fetch does.
- `nuget: shared` in `settings.yaml` goes back to sharing all of `~/.nuget` read-write, for
  anyone who'd rather have no friction. Creating such a sandbox says what the agent can then do.

Existing sandboxes pick this up when they're rebuilt (`vibe --update-sandboxes` does it).

**Not yet tried:** credential providers (NuGet plugins, such as Azure Artifacts'), which should
work for the host's fetch as for any restore. If you rely on one, please try `vibe-nuget fetch`
and file an issue saying what happened. Windows and macOS hosts are covered by the standalone
scripts in `docs/vm-tests/nuget`, which haven't all been run yet. A source in an approved
`nuget.config` given as a relative path is relative to vibe's throwaway folder, not your project.

### Checkbox prompts

Anywhere vibe asks you to select several things — the guided feature picker, `-x`/`--cleanup`, `-d`/`--delete` —
enter doesn't answer straight away (`--upgrade`'s list is the exception: it just goes ahead). What you selected is listed back, one item per line, and the
list is still there to go back to:

```
Confirm selection:
  - dotnet: the .NET SDK
  - redis: the Redis server

Continue? [Y/n]
```

Enter takes the default and goes ahead; `n` returns to the checklist with everything still
checked, so fixing a near-miss costs one keypress instead of the whole selection; Esc or Ctrl-C
abandon the prompt altogether.

## How a sandbox is built

`vibe` is a single self-contained binary; everything else it needs lives alongside it in the
unpacked bundle, and `~/.vibe` overlays that bundle file for file (profiles directory for
directory):

```
vibe                  # the binary
readme.md
settings.yaml         # base settings — memory, published ports, etc.
config.yaml           # base sbx kit fragment — permissions/ports/env shared by every profile
defaults/             # tooling applied to every profile, regardless of tech stack
  install-scripts/
  agent-files/
library/              # selectable features a guided profile is composed from
  <feature-name>/     # same shape as a profile — see "Library features"
  base/               # features every guided profile always gets (background-work, clipboard-bridge, copyable-blocks, prerequisites, review, timezone)
profiles/
  <profile-name>/
    config.yaml          # profile-specific kit fragment, merged over the base one
    settings.yaml         # profile-specific settings, merged over the base ones
    install-scripts/      # profile-specific setup steps, run after defaults'
    agent-files/           # profile-specific files, deployed after defaults'
    agent-instructions.md # your instructions for this profile's agent, loaded every session
    kit-instructions.md   # the features' instructions (guided profiles; re-composing rewrites it)
agent-instructions.md     # your instructions for every sandbox's agent, loaded every session
```

On each run, `vibe` derives the sandbox's **profile** (`--profile`, else `--name`, else the
target folder's leaf name) and generates a kit spec for `sbx create --kit` from:

- `config.yaml`: base merged with the profile's (maps merge recursively, lists append, and any
  other value the profile sets wins).
- `settings.yaml`: same idea, but for `memory`, `agent`, `publish` and friends — see below.
- `setup.install`: every script under `defaults/install-scripts/`, in their own numeric order,
  followed by every script under `profiles/<name>/install-scripts/`, in theirs. The defaults
  always run to completion before the profile's scripts start.
- `setup.files`: every file under `defaults/agent-files/`, then `profiles/<name>/agent-files/` —
  each deployed at the same relative path under `/home/agent` inside the sandbox. A profile file
  at the same path as a default file overrides it.
- `startup`: if either agent-files tree provides `.local/bin/on-start`, it's added as a
  backgrounded root step. Make it idempotent — it also gets re-invoked (harmlessly) on every
  `vibe` attach, to work around `setup.startup` not firing on a sandbox's very first boot.
- `agentInstructions.content`: the base kit's content, with the profile's `kit-instructions.md`
  appended. sbx offers these to the agent as reading for when a feature is relevant.

### Your instructions to the agent

Two files are yours, for standing instructions the agent should always follow:

- `~/.vibe/agent-instructions.md`: for every sandbox (`vibe --install` makes it, empty).
- `~/.vibe/profiles/<profile>/agent-instructions.md`: for that profile's sandboxes (made, empty, with
  the profile).

They're merged, the universal file first, under "Universal instructions" and "Project-specific
instructions" headings, and a blank file is left out. Unlike the features' instructions, the agent
loads them at the start of **every** session, including each prompt from the companion page. For
Claude, vibe writes the merged text to `~/.claude/vibe-instructions.md` in the sandbox and imports it
from `~/.claude/CLAUDE.md`; Gemini gets the same through `~/.gemini/GEMINI.md`, and Codex gets the text
itself in `~/.codex/AGENTS.md`. vibe's part of those files sits between `<!-- vibe: instructions … -->`
markers, and the rest is left alone: the agent writes there too, when asked to remember something.
Other agents don't load them yet.

One more thing is in what the agent loads every session: when the profile has the `copyable-blocks` feature, vibe puts a
short "Text for the user to paste (from vibe)" section ahead of yours: the feature's rule in brief (one fenced block with only
the text, tagged `markdown` or `text`, four backticks round text that holds a code block). The kits' instructions are
reading for when a kit is relevant, and an agent asked for a pull request description doesn't think one is, so the full text
in `kit-instructions.md` was never opened, even with a pointer to it.

They're applied whenever a sandbox starts, and straight away to running sandboxes when you save one
from the companion page's Admin tab. A session already open in the terminal picks changes up when it
restarts, or when you ask it to re-read `~/.claude/vibe-instructions.md`.

A guided profile from before this keeps the features' instructions in its `agent-instructions.md`:
the next time it's used or re-composed, they move to `kit-instructions.md` and an empty
`agent-instructions.md` takes their place. A hand-made profile's `agent-instructions.md` was its
author's own, and becomes its project instructions as it is. Re-composing carries the profile's
`agent-instructions.md` across.

## Writing a profile

A profile only needs `config.yaml` to exist. Everything else is optional — which is why vibe can
offer to create a blank one for a folder it hasn't seen before.

**Install scripts** (`install-scripts/NN-name`) run as a shell script, in filename order. Add
directives as `# vibe: key: value` comment lines anywhere in the file:

- `# vibe: description: ...` — shown while the step runs (defaults to the file name)
- `# vibe: user: 1000` — which user runs the step (defaults to `0`, root)

An install script must be self-contained: `setup.files` are not on disk yet while `setup.install`
runs, so a step that calls `/home/agent/.local/bin/<helper>` from an `agent-files` tree fails with
"not found" every time. `agent-files` scripts are for startup (`on-start`) and for the user to run
by hand.

**Agent files** (`agent-files/<path>`) are deployed verbatim to `/home/agent/<path>`. Directives
work the same way, plus:

- `# vibe: mode: 755` — deployed file mode (defaults to `0755` for anything with a shebang or
  under a `bin/` directory, else `0644`)
- `# vibe: onlyIfMissing: true` — only deploy if the destination doesn't already exist (defaults
  to always overwriting)
- `# vibe: startup: false` — for a script in `.local/bin`, keep it out of the generated `on-start`
  (defaults to true, so a feature's service scripts are started without having to say so). Mark a
  helper the agent or the user runs on demand — like the clipboard's `clipboard-url` — with this.

For a file whose format can't carry a `#` comment (JSON, binary, ...), put the same `key: value`
lines in a sidecar file named `<file>.vibe` next to it instead — e.g. `settings.json.vibe`. The
sidecar itself is never deployed.

Directive lines (inline or sidecar) are stripped from the deployed content, so they never leak
into a real script or config file.

**`settings.yaml`** merges these fields (all optional):

```yaml
mode: headless       # how vibe starts: headless (serving the companion page, no terminal) or terminal (the
                     #    default). Layered like the rest: a profile's settings.yaml overrides this one, so one
                     #    profile can be headless and the others not; a profile's user-preferences.yaml (where a
                     #    `mode:` is safe to put: it never makes a generated profile look edited by hand) overrides
                     #    both. --terminal and --headless say otherwise
                     #    for one start; a folder with no sandbox yet starts in a terminal, which makes it;
                     #    --restart keeps the mode of the vibe it ends
memory: 12g          # sandbox memory limit; a new sandbox asks, starting here, capped at
                     #    half the host's memory
cpus: 8              # CPUs a sandbox gets; a new sandbox asks, from 1 to one less than the
                     #    host has. Unset: half the host's (sbx alone would give all of them)
agent: claude         # which coding agent to run
nugetDir: ~/.nuget    # the host's NuGet folder: its packages are given to the sandbox, if it has them
nuget: fallback       # fallback (default): packages read-only, nothing else; overlay: the same, overlaid at their own path (experimental); shared: all of nugetDir, read-write
packages: ask         # ask (default): packages the agent asks for wait for you on the Admin tab; allow: fetched at once
model: sonnet         # the model the Conversation tab asks claude for, as a default; what is chosen in the drop-down there is kept in the profile's user-preferences.yaml, and wins over this. Unset: claude's own default
effort: high          # the effort the Conversation tab asks claude for (low, medium, high, xhigh or max, as claude's --effort takes). Unset: claude's own default
permissionMode: auto  # the --permission-mode the Conversation tab runs claude with: bypassPermissions (the
                      #    default), auto, acceptEdits, manual, dontAsk or plan. auto where an organisation's
                      #    managed settings disable bypass: claude then falls back to its own settings'
                      #    defaultMode, which the page warns of. For one profile, put it in that profile's
                      #    user-preferences.yaml (safe there: it never makes a generated profile look edited by
                      #    hand), which wins over this, and is what the Admin tab's Agent permissions card
                      #    writes. A change is told a running agent before your next prompt
memoryRoot: ~/.vibe/memories   # where per-sandbox agent memories are backed up
defaultFeatures:      # library features a guided profile starts with selected
  - dotnet
env:                  # extra environment variables passed to `sbx create -e`
  SOME_VAR: value
publish:              # ports to publish, and (optionally) a stable URL env var for each
  - name: clipboard
    ports: [5390]
    urlEnv: VIBE_CLIPBOARD_URL   # sandbox env var set to http://localhost:<host port>
```

The host port behind each `publish` entry is fixed in `urlEnv` when the sandbox is created, but a
mapping can change afterwards (`sbx ports --publish`). So at every session start vibe also asks
`sbx ports` for the live mappings and writes each entry's URL to
`/home/agent/.local/state/vibe/published/<name>` inside the sandbox, for helpers there to read in
preference to the variable. If sbx can't confirm a port, the file says so on a second
`unverified:` line.

A host port is chosen when the sandbox is created, but the sandbox's record (which makes it permanent, and keeps other
sandboxes off it) is written when the sandbox has been made, which can be minutes on (a build with Playwright or .NET). So that
vibes started together don't choose the same port, each port is reserved as it is chosen: a lock file in `~/.vibe/ports/`
that other vibes see at once, held until the record is written (or the create fails). It is a lock, so a vibe that dies
leaves nothing to clean up. The lock files are empty and stay; they are harmless.

`publish` entries append across base → profile, so a profile only needs to list what it's adding.
`defaultFeatures` is the exception that replaces rather than appends, and it is read from the base
settings only — it is what the guided picker starts with selected, so it is consulted before the
profile it is creating exists. A feature the sandbox's agent can't use (see `# vibe: agents:`
below) is left out, with a note saying so. Naming a feature the library doesn't have is an error, with the
closest real name suggested:

```
vibe: defaultFeatures in ~/.vibe/settings.yaml: no library feature 'dotnte' — did you mean 'dotnet'?
```

## Library features

`library/<feature>/` holds the building blocks a **guided profile** is composed from: when vibe
offers to create a profile for a folder it hasn't seen, one of the options is to pick features
from this list and order them. A feature is shaped like a small profile, and every part is
optional:

```
library/
  redis/
    config.yaml           # kit fragment — ports, permissions, environment
    settings.yaml          # settings fragment — publish, memory, ...
    install-scripts/       # setup steps, renumbered into the profile's sequence
    agent-files/           # files deployed into /home/agent
    agent-instructions.md  # appended to the profile's agent instructions
```

A feature that only works with some agents says so beside its description, in the same file:
`# vibe: agents: claude` (a comma-separated list; none means every agent). Guided creation only
offers it for a sandbox running one of those agents, and re-composing only offers it to such a
sandbox, or to a profile that has it already, so that taking it out stays your choice. A profile
is shared by every sandbox for its folder, so it may still reach a sandbox running another agent:
vibe warns when it does, and installs it anyway.

Composing writes all of that into the new profile: install scripts are renumbered so the features
run in the order you picked, `agent-files/.local/bin/*` scripts get an `on-start` generated to run
them, and the `config.yaml` / `settings.yaml` fragments are merged into the profile's own, and the
`agent-instructions.md` ones into its `kit-instructions.md` (lists append in feature order; anything the profile itself sets wins). A
feature therefore carries the ports, permissions and instructions its tooling needs — the
`clipboard-bridge` base feature is what gives a sandbox the clipboard page, its published port and
`$VIBE_CLIPBOARD_URL`, and the agent instructions for using it.

A startup script is also how a feature keeps itself current: install scripts run once, when the
sandbox is created, so anything that should be refreshed on every sandbox start belongs in a script
in `agent-files/.local/bin/`, which the generated `on-start` runs (as root: re-enter as the agent
user for anything written under `/home/agent`, or the agent can't replace it later).

The generated `on-start` runs twice for each sandbox start: sbx runs it as the sandbox boots, and vibe runs it again
when a session starts (its "nudge"), so a script has to be safe to run again, and the two can overlap while a slow
service is still starting. So **it takes a lock** (`flock`, on `/tmp/on-start.lock`) and one run waits for the other
instead of running its scripts among theirs. The lock is the kernel's: it goes when the process holding it does, however
that ends, so a killed run can't leave one behind; and it is taken so that the daemons a script starts don't inherit it
(`flock -o`), or the first service left running would hold it for good. A run waits at most `VIBE_ON_START_LOCK_WAIT`
seconds (90 by default, a constant in the script), then says it gave up and ends without error: the run in front of it is
starting everything anyway. If the lock can't be had at all (no `flock`, a lock file it can't open) the scripts run
without it, and the log says so. The log, `/tmp/start-services.log`, also says how long each script took (`start-mysql-8.4
took 3 s`), how long the whole run did (`=== took 18 s ===`), and how long a run waited for another. A script that starts
a service should itself be safe against a second copy of itself (it can be run by hand too): `start-mysql-8.4` takes its
own lock for the data folder's first set-up.

A feature vibe no longer has — `diffity`, whose reviews are on the companion page's Review tab now — is
left out, with a note, wherever it's still named: in `defaultFeatures`, and in a profile's recorded
features when it's re-composed or updated.

`clipboard-bridge` lives in `library/base/`: a **base feature**, which every guided profile is
composed with and which is never offered as a choice (a `defaultFeatures` entry, or a recorded
`# vibe: features:` entry, that names it is dropped silently). A profile composed before that, or
by hand, has none of it, and says so when a sandbox is created from it: `vibe --re-compose` rebuilds
a guided profile with it (and recreates the sandbox). It is for sharing images (and text) with the agent. Pasting an
image into the agent's terminal goes through sbx's clipboard bridge, which comes back empty on
Linux hosts, so the feature gives you a page in your browser instead (the agent gives you its URL
via `clipboard-url`, or open `$VIBE_CLIPBOARD_URL`). Paste on it, drop files on it, or pick them,
and each item reaches the agent with your next message (not part-way through a turn, so there's time to
give it a title): a Claude Code hook (`UserPromptSubmit`, registered by vibe's `vibe-clipboard` plugin, as
`vibe-band`'s are) hands over anything not yet delivered, with short text
inline and images as paths for the agent to read. Every item on the page shows whether it has
been sent yet, and has **Copy** (to put it back on your own clipboard) and **Delete** buttons; **Clear all** empties the
history at once (asking first).
The item you pasted or copied last is also what Ctrl-V in the agent's terminal attaches: at every
start, `start-clipboard` puts a fallback in front of sbx's `sbx-clipboard` shim that serves that
item whenever sbx's answer is empty. The history keeps the newest 25 items (and no more than 250 MB of
them), in `~/.vibe/clipboard/<sandbox>/` on your machine: vibe mounts that into the sandbox, where it
shows as `~/.local/state/vibe/clipboard/`, so what you pasted survives the sandbox being rebuilt (`-r`,
`-C`). `--delete` and `--cleanup` remove it with the sandbox. A sandbox made before this keeps its
history inside itself until it is next rebuilt. `start-clipboard` waits for the server to say it's
listening: a server that crashes is reported at once, and one that hasn't started within 30 seconds is
reported as stuck. Either way the companion's clipboard pane shows why. The server logs to
`/tmp/clipboard.log` and `/tmp/clipboard-server.log`.

The other base features, which every guided profile has too:

- **`prerequisites`** makes sure the image has what the features and vibe's own scripts assume: `curl`, the
  certificates, `gpg`, `tar`, `gzip`, `xz`, `flock` and Node.js (the clipboard page's server and `vibe-review` are written
  in it), with `npm` beside it (the Docker Hardened Images Node is `node` alone, and an agent finding `node` expects
  `npm`). The image promises none of them, and its Debian one has neither Node nor `xz`. It asks apt for only what is
  missing, in one run, or for nothing when it's all there; if that run fails because the image lacks one of the packages
  (apt installs nothing when it can't find one name), the tools, Node and `npm` are asked for separately, Node falling
  back to Debian's own. Anything still missing is named in `/tmp/sbx-setup.log`. A feature still checks for the tools it uses
  itself, which costs nothing when they're there.
- **`background-work`** tells the agent that the user's next prompt ends whatever the last run left running in the background (the page asks the user first), so it should finish work inside the turn, or start what must outlive it detached (`setsid nohup`) and look at it next turn. Like `copyable-blocks` it is only an instruction, and its short form is in what the agent always loads; a sandbox composed before it needs `vibe -C` to have it.
- **`copyable-blocks`** tells the agent to put text you will paste elsewhere (a pull request description, a commit message) in one fenced block with nothing else inside it, tagged `markdown` when it is Markdown, so the page's copy button takes just that text, and the page shows it formatted. Its remarks go outside the block. It is only an instruction, so an agent may not follow it; a sandbox composed before it needs `vibe -C` to have it.
- **`timezone`** installs `tzdata`, which the image lacks, so the sandbox can be set to your timezone at every session
  start (a project whose tests expect a timezone gets it).
- **`git-pager`** gives git a pager the sandbox has: Debian's git pages through `pager`, which the image hasn't, so `git diff`
  and `git log` in the sandbox's terminal failed ("cannot run pager"). It sets the system's `core.pager` to `less` (or `cat`
  without it), leaving a pager already set, a `pager` that is there, and your own `~/.gitconfig` alone. A sandbox composed
  before it needs `vibe -C` to have it.
- **`apt-tools`** lets the agent install a tool it needs from apt, and use it, without stopping to ask; only from the apt
  repositories the image already has, as npm, PyPI and the like have carried malicious packages (tell it in a profile's
  `agent-instructions.md` (`~/.vibe/profiles/<name>/agent-instructions.md`) when it may use those). It tells you what it installed, since a rebuild loses it: a tool needed
  again and again belongs in the profile. It is only an instruction, so an agent may not follow it; a sandbox composed before it
  needs `vibe -C` to have it.
- **`review`** is the tooling behind the Review tab: the `vibe-review` command and its skill.

The profile that comes out is an ordinary profile directory: edit it afterwards like any other.
Composing happens **once**, when the profile is created — the library is never read again, so a
profile carries the version of its features that existed the day it was generated. A generated
profile records what it was made of in its `config.yaml`:

```yaml
# vibe: features: dotnet, redis
```

which is what `vibe -C/--re-compose` works from: it rebuilds the profile from those features as
they are *now* and re-inits the sandbox, so a feature that has since gained an egress rule, a
published port or an instruction reaches the profiles built from it. The profile is regenerated
rather than merged into — re-running the composition over the existing files would append every
fragment a second time, duplicating permissions and published ports — so hand-edits to it are
lost, and it warns of that up front, in yellow, before anything else (enter accepts; `-f` skips the question). The profile is zipped into `~/.vibe/backup/<sandbox>-<date>_<time>.zip` first (the last three per sandbox are kept), (`-R/--re-create` zips the profile the same way before it deletes it), and `vibe --restore [path]` lists them, rolls the profile back to the one you pick (after confirming) and, for a profile that was composed from the library, offers to re-compose from it, which goes on as `vibe --restart --re-compose` does: a vibe running for the folder is ended first (asking, if that would interrupt anything), and the new one starts in the mode it was in (a blank, copied or hand-written profile is just put back as it was); `-f` restores the newest without asking. Before rebuilding it shows the same feature
checklist as guided creation, with the profile's current features selected, so you can add a feature or
drop one you no longer use (and reorder them); with `-f` the recorded features are kept as they are. Profiles written by hand or copied
record nothing and are refused rather than guessed at; add the comment line above
to adopt one. The refusal comes first, before any running vibe is stopped or anything asked. A profile an earlier vibe created blank is not refused: one nobody has added to is composed from the base features alone, as a blank profile is now; one with scripts or files of yours in it is left as it is, and the sandbox is rebuilt from it. One made blank before vibe recorded that has no such line, so it is refused as a hand-written one is; add `# vibe: blank: yes` to its `config.yaml` to have it treated as blank.

Overriding one bundled feature (a base one too, as `~/.vibe/library/base/<feature>/`) means dropping your own `~/.vibe/library/<feature>/` next to it — Your copy beats the shipped one whole, so what vibe changes in the feature afterwards never reaches a profile composed from it: whenever a profile is composed, vibe says which of the features being composed are read from a copy of yours that differs from the shipped one (naming the files, and a `diff -r` to see them), and is silent about one that is the same.
unlike `defaults/`, that replaces only the feature you copied, so features the bundle adds later
still show up.

### The `go` feature

Go, as `go` and `gofmt`, for a sandbox whose agent builds or tests Go code (vibe itself, for one): the new sbx
claude sandbox ships without it. The install script installs the `golang-1.26` package from the Docker Hardened Images
repository, which puts `go` and `gofmt` on every shell's PATH, an agent's included. A project whose
`go.mod` asks for a newer Go than that makes `go` download the toolchain it wants on first use.

- **The sandbox may reach** `proxy.golang.org` and `sum.golang.org`: where toolchains and modules come from, and the
  checksums they are checked against. Modules hosted elsewhere (a `github.com` dependency is fetched through the proxy,
  but a private one is not) need their hosts added to the profile.
- **A step that fails is a warning, not a failed sandbox:** it is written to `/tmp/sbx-setup.log`, which the agent's
  instructions point to if `go` isn't there.

### The `mysql-8.4` feature

Oracle's own MySQL Community Server **8.4** (the long-term-support series), for a sandbox whose project needs a
database on `127.0.0.1:3306`, or a `mysqld` of its own on the PATH (a throwaway test database, say). The sandbox's image
is Debian, which has no Oracle MySQL (its "mysql" packages are MariaDB), so the install script downloads Oracle's
generic Linux tarball, checks it against a pinned SHA-256, and unpacks it into `/opt/mysql-8.4`, linking `mysqld`,
`mysql`, `mysqladmin`, `mysqldump` and the rest from `/usr/local/bin`. The tarball bundles its own OpenSSL and the rest;
what it takes from the system is libaio (which Debian 13 names differently, so the script links it into the unpacked
folder: nothing outside it is touched), libnuma and, for the `mysql` client, libncurses. The image has none of them
promised, so each is installed if it is missing, and a program that still can't find one is named in the log.

- **The start:** `start-mysql-8.4` runs when the sandbox starts. The first time, it initialises `/var/lib/mysql-8.4`,
  with a `root` account with no password (the server listens on 127.0.0.1 only, in a sandbox, and `MYSQL_UNIX_PORT`
  names its socket, so `mysql -uroot` just works). It starts the server with no option file read (a `my.cnf` left by
  another package can't stop it), and waits until it answers. Starts take turns (the sandbox's own at boot and vibe's
  at the start of a session can overlap), so the data is set up once; and a log someone else made and closed doesn't
  stop the agent running it by hand (it keeps a log of its own beside it). It never initialises over data that is there, and
  refuses a folder it can't read or one with other files in it, rather than touch it.
- **The version is pinned,** in the script, with a checksum for each architecture (Oracle has a minimal x86_64 build, a
  tenth of the size, and no minimal ARM one, which gets the full 786 MB). To move to another 8.4 release, change
  `VERSION` and the checksums (Oracle publishes an MD5 beside each file on its downloads page, and the pinned SHA-256s
  are of files whose MD5 matched). The release being served is downloaded from `cdn.mysql.com`'s `Downloads` folder, and
  once there is a newer one from its `archives`: both are tried.
- **The version is in the feature's name** so that a later series (a `mysql-9.x`, say) is a sibling beside it, each
  with its own folder and data: differences between Oracle's releases are large enough that one feature shouldn't
  quietly change from one to another. Pick one: two servers can't share port 3306.
- **The sandbox may reach** `cdn.mysql.com` (found from the script's own URLs).
- **A step that fails is a warning, not a failed sandbox:** it is written to `/tmp/sbx-setup.log`, and the server's own
  log is `/tmp/mysql-8.4.log`.
- **Tried on x86_64** on the Debian image: the real download, the install, an initialise and start, a restart that
  keeps the data, an application user over TCP, and a `mysqld` started from the PATH as an ordinary user. The ARM build is
  pinned and checked against Oracle's MD5 but has not been run.

### The `mariadb` feature

MariaDB, for a sandbox whose project wants a MySQL-compatible server and isn't fussy about which. The image is Debian,
whose `default-mysql-server` package is MariaDB under the MySQL names (`mysqld`, `mysql` and `mysqladmin` are all
there), and that is what this installs. `start-mariadb` starts it when the sandbox starts and waits until it answers,
and the agent is told how to reach it: `sudo mysql` for administration (root signs in through the socket), and a user
and database of its own for the project, over TCP.

- **It is not Oracle MySQL.** A project that needs MySQL's own behaviour (its JSON, authentication or SQL differences,
  or a library that starts a `mysqld` and expects MySQL's) needs the `mysql-8.4` feature instead. This feature used to be
  called `mysql`, when the image was Ubuntu and the package was Oracle's: a profile that lists `mysql` has to name one of
  these two now.
- **A step that fails is a warning, not a failed sandbox:** it is written to `/tmp/sbx-setup.log`, and `start-mariadb`
  logs to `/tmp/mariadb.log`.

### The `pwsh` feature

PowerShell 7, as `pwsh`, for a sandbox whose agent (or project) runs scripts in it. The install script
downloads the release for the machine (x64 or arm64) from GitHub, checks it against the release's published checksum,
unpacks it into `/opt/pwsh` and links it from `/usr/local/bin/pwsh`, so any shell finds it, an agent's
included. PowerShell's telemetry and its check for a newer release at every start are turned off, and the agent is told
that `pwsh` is there and how to run it (`pwsh -NoProfile -Command '...'`, `pwsh -NoProfile -File script.ps1`).

- **The version is pinned,** in the script, with a checksum for each architecture: a build gets the same PowerShell
  every time. To move to another, change `VERSION` and both checksums (each release publishes them as `hashes.sha256`);
  to do it for yourself without waiting for a release of vibe, copy the feature to `~/.vibe/library/pwsh/` and change it
  there (see above).
- **ICU is installed first:** PowerShell is .NET, which stops at start without the ICU library ("Couldn't find a valid
  ICU package"), and the image doesn't promise it. The step installs the newest `libicu<version>` the image's apt has
  (`libicu76` on Debian 13), whatever the PowerShell release. Without it, the log said PowerShell "won't run" and the
  step took it away again.
- **The sandbox may reach** `github.com`, `objects.githubusercontent.com` and `release-assets.githubusercontent.com`:
  what the download redirects to.
- **A step that fails is a warning, not a failed sandbox:** it is written to `/tmp/sbx-setup.log` in the sandbox, which
  the agent's instructions point to if `pwsh` isn't there. A new install is moved into place only once it has unpacked,
  and the one that was there is put back if the new one can't be linked or won't run, so an install that fails leaves
  a working PowerShell as it was.

### The `pnpm` feature

[pnpm](https://pnpm.io), at the version the project says it wants.

- **How the version is chosen:** `pnpm` in the sandbox is a [corepack](https://github.com/nodejs/corepack) shim, which reads
  `packageManager` from the nearest `package.json` each time it is run and fetches exactly that pnpm (the first time; then
  from its cache, checked against the hash in the field if there is one). A project that changes its pin is followed the
  next time `pnpm` runs, without rebuilding the sandbox. A project with no `packageManager` gets corepack's default
  pnpm. The feature itself names no version.
- **What is installed:** corepack (from npm: the image's Node has none) and the `pnpm` shim in `/usr/local/bin`, and Node
  and npm if the image lacks them.
- **The sandbox may reach** `registry.npmjs.org`, which is where corepack and each pnpm come from, so the first `pnpm` in a
  project, or after its pin changes, needs the network.
- **A step that fails is a warning, not a failed sandbox:** it is written to `/tmp/sbx-setup.log`, which the agent's
  instructions point to if `pnpm` isn't there.

### The `playwright` feature

[Playwright](https://playwright.dev) with the browsers an agent reaches for, already in the sandbox, so that a visual
check of a site built in it, or an agent driving another site, isn't stopped by "I don't have a browser, and can't
download one". It **adds time to building the sandbox**: a few minutes, the system libraries taking longest.

- **What is installed:** the latest Playwright, globally (`playwright`, `npx playwright ...`); **headless Chromium**
  (Playwright's headless shell, which is what a headless launch runs) and **Firefox**, in `/opt/ms-playwright`; and the
  system libraries they need, from apt. About 233 MB is downloaded and 588 MB used. The libraries are fetched while the
  browsers are. `PLAYWRIGHT_BROWSERS_PATH` is set to the folder for every Playwright in the sandbox, whichever version a
  project uses, and the folder belongs to the agent's user.
- **From a script:** `NODE_PATH` points at the global packages (`/usr/lib/node_modules`), so `require('playwright')` works
  in any throwaway script (an ES module uses `createRequire`); a project's own `node_modules` still comes first. The build
  log warns if Playwright was installed anywhere else. There are no Python bindings: the agent is told how to install the
  ones matching the installed version, so they use the browsers already there, if it wants Python.
- **What isn't:** WebKit, and the full Chromium that a headed run (or `channel: 'chromium'`) wants, which is a larger
  download (about 190 MB more): `npx playwright install chromium` (or `webkit`) adds them. There is no display in a
  sandbox, so tests run headless, as Playwright does by default.
- **A project that pins another version** of Playwright downloads its own revision of a browser into the same folder
  (`npx playwright install firefox`), which the sandbox's network allows. At the latest version, the installed browsers
  are used as they are. The version installed is the latest *at the time the sandbox is built*, so a rebuild may pick a
  newer one, and the log says which.
- **The npm cache:** the install runs npm as root, with a cache of its own in `/root/.cache/npm` (not `~/.npm`, in the agent's home, which would then be root's and make the agent's own `npm install` fail with EACCES, and not `/tmp`, where anything in the sandbox could have made it first). The `pnpm` feature's step does the same, and a test requires it of every install step that runs npm.
- **The sandbox may reach** `registry.npmjs.org`, `cdn.playwright.dev` (where the current Chromium is offered from, and
  only from) and `playwright.download.prss.microsoft.com` (Firefox's fallback), the `azureedge.net` hosts older versions
  of Playwright download from (`playwright`, `playwright-akamai` and `playwright-verizon`). The libraries, and Node and
  npm (which the image doesn't have, so the step installs them first), come from the image's own apt repositories,
  which need no rule.
- **A step that fails is a warning, not a failed sandbox,** in `/tmp/sbx-setup.log`. The last step launches both browsers
  headless, as the agent's user, and logs their versions (`installed Playwright 1.64.1: launched headless: chromium
  156.0.8078.4, firefox 157.0`); if one won't launch, the log has the first lines of what the browser said, which name
  why.
- **Tried on x86_64**, on the Debian image (2026-11-05): Playwright's own check of the machine lists the libraries it
  needs for Debian 13, and the step installs npm; the browser downloads and the launch check have not been run since the
  image changed. It is written for arm64 too (Playwright picks its own builds), but that hasn't been run yet: if
  you try it there, the line above in `/tmp/sbx-setup.log` is the thing to look at.

## State

Alongside the configuration, `~/.vibe` (override with `$VIBE_HOME`) is where `vibe` keeps its own
state:

- `instances/<name>.yaml` — which profile and target folder created a sandbox, its timezone, and
  the host port each of its published container ports was given. It is the single source of truth for both:
  `--re-init` reads the profile back so it doesn't need `--profile` repeated, and re-claims the
  recorded host ports so a sandbox's URL stays stable across a rebuild.
- `companion/<name>.token` — the secret token for a sandbox's companion page (readable only by you),
  removed with the sandbox. Its port is in the instance record, as `companionPort`.
- `git/sandboxes/<name>.token` — the GitHub token a sandbox's agent pushes with, if you gave it one
  (readable only by you), kept so a rebuild can hand it on, and removed with the sandbox. The instance
  record says where it came from (`gitToken: default` or `own`), when it expires (`gitTokenExpires`)
  and the rules the agent was given (`gitRules`). `git/default.token` is the default one `--setup`
  stored, with its expiry beside it in `git/default.token.expires`.
- `memories/<name>/` — an agent's backed-up memories across a `--re-init`, when the profile's
  agent supports it. They can only be read out of a *running* sandbox, so once you have agreed to
  remove it, vibe starts a stopped one just long enough to ask whether it holds any before it goes.
  They are also copied back out each time a session ends, so the host copy keeps up. Ctrl-C
  during that copy asks before quitting. Answering yes puts back the memories the store held
  before the copy started, so an interrupted copy never leaves a mix of old and new ones.
  Whenever a sandbox is made, what its store holds is copied into it, whichever run saved it (unless you
  said no to "Preserve agent memories?" on a rebuild, which starts the new sandbox without them): a
  rebuild that saved the memories and removed the sandbox, then failed to make the new one (the
  image fetch can fail), says the memories are safe, and the next run makes the sandbox and puts them
  back. A sandbox sbx fails to make is said to be sbx's failure (in plain words where vibe knows sbx's,
  such as Docker not unpacking the agent's image), and, when sbx left nothing behind, is tried once more. A rebuild from the
  page that fails twice so, leaving no sandbox, offers **Try again** where it says so (the Admin tab's Last action, or below the
  sign-in card), once: a second failure says where to look further (`sbx ls`, and the kit sbx was given, kept for a look). (`vibe --delete` removes the store with the sandbox.)
- `running/<pid>.lock` — one per vibe process with a folder open (anything but `--ssh`, `--stop`,
  `--stop-all`, `--list`, `--install` and `--cleanup`), locked for as long as that process lives. A second vibe
  for the same folder warns that one is already running, gives its PID, and offers to exit,
  continue anyway (leaving the other running beside it), or stop the other one first (it saves its
  agent's memories, and is killed if it goes 90 seconds without getting any further). `-f` continues
  anyway without asking. A rebuild, re-compose or delete takes the sandbox away from the other vibe,
  so it isn't offered "continue anyway", and `-f` stops the other one first, unless it's in the
  middle of work (a rebuild half done), which `-f` won't end: it refuses, and says so.
- `running/<pid>-<n>.lock` — a vibe holding another folder for a while, besides its own: rebuilding
  that folder's sandbox from the Profiles page, or with `--update-sandboxes`. The file says what it's
  doing, so a vibe started in that folder says so too ("vibe (PID n) is rebuilding sandbox 'x'"),
  suggests waiting for it, and warns that stopping it ends the rebuild part-way, along with that
  vibe's own session.

A record outlives the sandbox it describes — `--re-init` tears the sandbox down but keeps the
record, since the ports it remembers are what the rebuild re-claims.

Allocating a host port consults every instance record, not just the running sandboxes: a port
another record claims is skipped even when nothing is listening on it, because that sandbox may
be stopped and will want its port back on the next start. Within one creation the ports already
handed out are skipped for the same reason — the sandbox that will bind them doesn't exist yet.
Failing that, vibe walks upward from the container port until it finds something free.

These sit next to `config.yaml`, `settings.yaml` and `profiles/`; only the latter three are
configuration, and an overlay holding nothing but state is seeded on the next run.

Earlier versions also kept a `ports/<name>-<container-port>` file holding the same host port as
the instance record. Nothing reads it any more; if your `~/.vibe` has one, it is safe to delete.
