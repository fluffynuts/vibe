# Disk usage beside the CPU and memory bars (idea, not specced)

Asked for 2026-12-03, after a demo: a user whose disk was already quite full worried that using vibe would make them run out. The
page shows CPU and memory at the top right, but says nothing about disk, so there was nothing to reassure them, or to warn them in
time. To be specced, with answers to the questions below, before it is built, on a branch of its own.

## What the worry is really about

The user's disk is the host's. What a sandbox shows from the inside (`df` in it) is its own disks: how full they are, and how large
they can grow. Both matter:

- **Inside:** a sandbox whose disk fills up breaks in confusing ways (installs fail, the agent can't write). A bar says so before then.
- **The host:** how much of the user's disk the sandboxes, sbx's images and vibe's own files take, and how much is left. This is the
  part that answers "will vibe make me run out?", and the in-sandbox figure alone doesn't: it says how much the sandbox uses of its own
  limit, not how much that takes on the host.

## What a sandbox shows (seen in this one, 2026-12-03)

| Mount | What it is | Size here | Count it? |
| --- | --- | --- | --- |
| `/` (overlay) | the sandbox's own disk: its changes over a read-only image (see phase 1) | 20G, 5.3G used | yes |
| `/var/lib/docker` (`/dev/vdf`) | a separate disk for Docker inside the sandbox | 9.8G, almost empty | yes: images and containers fill this, not `/` |
| `bind-10`, `host` (`/home/…`, `.nuget/packages`, …) | the host's own disk, shared in | 1.8T | no: the host's, shown once as the host's (below) |
| tmpfs (`/dev`, `/run`, `/dev/shm`, `/run/secrets`) | memory, not disk | small | no |

`df -B1 --output=size,used,avail <mounts>` gives the figures in bytes. A percentage is used / (used + avail), as `df`'s Use% is
(some space is reserved).

## Phases (each usable without the next)

### Phase 1: the sandbox's disk, as an indicator (agreed 2026-12-03)

A disk bar beside CPU and memory, for the sandbox: the fuller of `/` and `/var/lib/docker`, labelled as the sandbox's disk ("this
sandbox's disk: 5.3G of 20G"), its tooltip listing both as used / size. It turns amber and then red as it fills, as the others do (if
they do; to check). It needs nothing from the host and doesn't wait on the questions below.

It is an indicator, not a measure of what the sandbox takes on the host, and its wording must not claim more:

- **The used figure is very likely this sandbox's own writes, not its image.** `/` is an overlay: three read-only lower layers and a
  writable upper one (`/proc/mounts`: `lowerdir=/run/bundles/<hash>/mounts/1:2:3`, `upperdir=…/mounts/0/upper`). The sandbox's
  disks (`lsblk`) are a 20G writable `vdb`, read-only `vde` (1.1G), `vdc` and `vdd` (KBs), and the 10G Docker `vdf`: the image
  comes in as read-only disks, and the 20G disk holds only what this sandbox changed on top of it (the kit's install steps, packages,
  caches, what the agent writes). This fits what the user sees: a new sandbox doesn't download the image again. So adding up several
  sandboxes' bars doesn't count the image more than once. Inferred by size and read-only flag (the mount folders can't be tied to the
  disks directly from inside), not confirmed with sbx.
- **The host may hold more than the bar shows**, if a disk file grows but doesn't shrink when files inside are deleted (common for VM
  disks; unconfirmed for sbx). The size (20G) is the ceiling either way, as far as the disk can't grow past it.

### Phase 2: the host (needs the sbx storage questions answered first)

1. **The host's free space**, in the bar's tooltip or a line of its own: on the disk holding the workspace and on the disk where sbx
   keeps its sandboxes and images, if that is another. vibe reads this on the host itself (`statfs`, or its Windows and macOS
   equivalents), with no sbx call.
2. **A warning when the host is nearly full** (say under 10% or a few GB free), in the status balloon, saying what takes space and
   what can be freed: stopped sandboxes that can be removed, old images.
3. **Possibly, what vibe itself adds on the host**: `~/.vibe` (logs, transcripts, clipboard items, kits), so it isn't a mystery.

## Cost

- The CPU and memory figures come from one `sbx exec` per poll, `cat /proc/stat /proc/meminfo` (`readSandboxLoad`,
  `src/vibe/usage.go`), as plain argv because sbx exec may join a shell script's words. Disk must not add a second exec to every
  poll (sbx can be slow: see the lesson on minimising sbx calls). Either fold `df` into the same exec safely, or read the disk
  every minute or so (it changes slowly), or both.
- The host's figures cost no sbx call at all.

## Questions for when it's specced

Questions 1 to 3 are for phase 2; phase 1 needs only 4 and 6.

1. **How a sandbox's disk sits on the host:** does the 20G disk (and the 10G Docker disk) take its full size on the host from the
   start, or grow as it is used (sparse or thin images)? And does space freed inside a sandbox come back to the host? To be found out
   on each OS (Linux, macOS, Windows), not assumed. It decides whether "at most 30G per sandbox" is a promise vibe can make.
2. **Where sbx keeps sandboxes and images on the host**, per OS, so vibe knows which disk to read. Can sbx say (a command, a
   setting), or is it a known folder?
3. **Can a sandbox's disk size be chosen** (a kit or sbx setting)? If so, a user with little space could ask for smaller ones.
4. **One bar or two** for `/` and the Docker disk? One (the fuller) keeps the top bar narrow.
5. **What the warning offers to free:** list stopped sandboxes with what each takes, and a button to remove one (asking first)?
   `sbx` image pruning?
6. **Thresholds** for amber, red and the host warning, and whether the user can change them.
7. **The terminal:** should `vibe` say at start when the host is nearly full, for users who don't keep the page open?

## Tests (when built)

- Go: parsing `df`'s output (mounts missing, a mount listed twice, odd sizes); choosing the fuller disk; the host reading behind an
  interface, so thresholds are tested without a real disk; no extra sbx exec per poll.
- jsdom: the bar, its tooltip and its colours; the host warning.
