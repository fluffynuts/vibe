# Usage meters: disk, and the agent's token use, on the top line (idea, not specced)

Was the disk-usage plan; widened 2026-12-08 with the agent's token use (rate-limit windows), and with moving every meter (CPU,
memory, disk, tokens) up to the page's top line. The disk sections are as they were.

## Where the meters go

Today CPU and memory sit at the right of the tabs' row. That row is getting busy (Conversation, Review, Network log, Network rules,
Filesystem rules, Activity, Admin, Profiles, and the plans board's tab would be one more), while the top line (the sandbox's name,
its folder and branch, the power button) has room to spare. **All the meters move to the top line, to the left of the power
button**: CPU, memory, disk, then the token windows. Small and side by side, each with its label and a tooltip for the detail.
Narrow windows: the meters fold to icons with their figure, then to their tooltip alone, before anything else on the line gives
way (to work out when built). The tabs' row then holds the tabs alone.

Asked for 2026-12-03, after a demo: a user whose disk was already quite full worried that using vibe would make them run out. The
page shows CPU and memory at the top right, but says nothing about disk, so there was nothing to reassure them, or to warn them in
time. To be specced, with answers to the questions below, before it is built, on a branch of its own.

# Disk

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

### Phase 3: where the space went (asked 2026-12-10; a branch after the file reference work)

An agent in one of the user's sandboxes ran out of disk (2026-12-10), and finding out why meant digging by hand. Wanted: a tree of
sizes, as qdirstat shows one (screenshot shared 2026-12-10): each folder with its share of its parent as a bar, the percentage, its
size, how many items, files and subfolders it holds, and when it last changed; sorted largest first; expanding folder by folder.
qdirstat's treemap (every file as a rectangle by size) is a nice-to-have after the tree, not a must.

- **Where:** a pop-over from the disk bar (phase 1): click the bar, browse the tree, with the treemap under it (the user's
  choice, 2026-12-10: "a browseable view with a treemap"); also from the Files tab when there is one (`docs/plan-editor.md`), on the
  sandbox's own disks (`/` and the Docker disk), each mount counted on its own (`du -x`): the host's folders shared in are the
  host's and would swamp it.
- **How:** one `sbx exec` per level opened, not one per folder (see the lesson on minimising sbx calls): `du` to a depth of 2 or 3
  from the folder opened, sizes in bytes, read once and kept until Refresh. A first look at `/` may take a while on a full disk:
  it says so as it goes, and can be stopped.
- **What it offers:** the path to copy; perhaps "Ask the agent about this folder". Deleting from the page is not part of it (the
  agent, or the user in a terminal, does that).

- **Space held by deleted files (seen 2026-12-10):** the full sandbox was freed by restarting it alone: files deleted while a
  process still had them open keep their space until that process lets go, and no folder tree shows them. The pop-over lists them
  in a row of its own ("held by running programs after being deleted"): each `/proc/<pid>/fd/*` whose link ends " (deleted)",
  with the program (`/proc/<pid>/comm`, its command line), the file's old path and its size (`stat -L` on the fd). Checked in a
  sandbox the same day: a 50 MB file held open by `sleep` and deleted was found with its pid, path and exact size. The same
  exec as the tree, run as root (sbx exec), as another user's processes' fds can't be read otherwise. Also a hint when `df`'s
  used is well above the tree's total. **Offers:** stop that program (asking first, naming it; the agent's own processes are
  among them), or empty the file in place (`: > /proc/<pid>/fd/<n>`, which frees the space without stopping anything, but the
  program may not expect it: say so); restarting the sandbox frees all of it, as it did here.

### Choosing a larger disk at setup (asked 2026-12-10)

The sandbox's own disk is 20G (seen in two sandboxes), and an agent filled one. Some users want to run vibe on a folder holding
several projects, which will fill it sooner. Wanted: a way to ask for a larger disk when the sandbox is made (`--setup`, the
profile, or the rebuild), if sbx allows it.

**What sbx v0.56.0 offers (read 2026-12-10, sbx installed with `vibe --install-sbx` in a sandbox):**
- `sbx create` has no disk flag (`--cpus` and `--memory` only).
- The Docker disk (`/var/lib/docker`) has a documented setting, `sandbox.disk.dockerVolume` (default `10g`, minimum 512 MiB):
  "Applies to sandboxes created after the change; existing volumes are never resized. Set DOCKER_SANDBOXES_DOCKER_SIZE to override
  one sandbox." So a larger Docker disk means a rebuild.
- The root disk (`/`, 20G) has no setting. The binary holds `DOCKER_SANDBOXES_ROOT_SIZE`, undocumented, beside
  `DOCKER_SANDBOXES_DOCKER_SIZE`: by its name, the same for `/`. **Unverified:** a sandbox can't make a sandbox, so it needs a
  try on the host: `DOCKER_SANDBOXES_ROOT_SIZE=40g vibe -r` (vibe runs `sbx create` with its own environment), then `df -h /` in
  the sandbox. If it works, it is undocumented: ask the sbx team whether it is meant to be used before vibe relies on it.
- `sbx df` shows the host's disk use by images, containers, volumes and the kit cache (for phase 2).

**Then:** a disk size in the profile (or `--setup`), passed as those variables to `sbx create`, and said on a rebuild ("this
sandbox's disk: 40G"). This answers question 3 below.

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

# The agent's token use

## The ask (2026-12-08)

Show how much of the subscription's usage windows is used: the five-hour and seven-day limits a Claude subscription has, which
otherwise show only when a turn is refused for them.

## Where the figures come from (seen 2026-12-08, Claude Code 2.1.333)

Claude Code's stream-json output (what vibe reads for every turn, and for the start-up's sign-in check) carries a line per turn:

    {"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour",
     "unifiedWindows":{"five_hour":{"utilization":0.04,"resetsAt":1796725800,"status":"allowed"},
                       "seven_day":{"utilization":0.2,"resetsAt":1796806800,"status":"allowed"}},
     "overageStatus":"rejected","isUsingOverage":false}}

`utilization` is 0-1, `resetsAt` Unix seconds: the same as Anthropic's `anthropic-ratelimit-unified-5h/7d` response headers. vibe
already receives it and ignores it (`internal/companion/conversation.go`, the `rate_limit_event` case). So:

- **No request of vibe's own:** no tokens spent to read it, beyond the turns and the start-up check (about 600 tokens) that happen
  anyway. Reading the headers directly would need the credential, which vibe never holds (sbx keeps it out of the sandbox) and a
  request per reading.
- **Keep the latest reading** per sandbox (with when it was read), put it in the page's state, and draw a meter for each window,
  its reset time in the tooltip ("resets 18:30, in 3 h 10 min").

## What the meters must say of themselves

1. **As of this sandbox's last turn.** The windows are the account's: use elsewhere (claude.ai, other sandboxes, a terminal
   session's agent) moves them unseen until the next turn here. The tooltip says how old the reading is; a reading older than its
   window's reset is shown as unknown, not as the old figure.
2. **Subscriptions only.** An API key has no such windows: what Claude Code sends then isn't known yet (to check); without a
   reading, no token meters.
3. **Claude Code's format, not a documented one.** Read loosely: a window, field or status it doesn't know is left out, never an
   error; `status` other than "allowed" (near or at the limit) colours the meter.
4. **Overage** (`overageStatus`, `isUsingOverage`): see "Watching for overage" below.

## Watching for overage (asked 2026-12-08)

The user has never seen a limit hit, and wants to know why: never near one, or limits passed and carried by the company's usage
credits (overage) without it showing? A meter of the moment can't answer that; a record over time can.

- **On credits, said plainly:** `isUsingOverage: true` turns the token meters amber with an "on credits" badge, its tooltip saying
  that the subscription's window is used up and the company's credits are paying.
- **A record of readings:** each reading kept (when, each window's utilisation and status, `overageStatus`, `isUsingOverage`), in
  a file of its own under `~/.vibe` (shared by every vibe on the machine, as the Activity tab's log is; pruned, say to 60 days).
  From it: each window's peak, the times a window wasn't "allowed", and the times overage was in use. Shown in the meters'
  tooltip ("7-day peak 62%; never limited; never on credits since 3 Dec"), and perhaps as a row of the Activity tab's Week view.
- **What a reading can't say:** it is of the moments vibe's agents worked; use elsewhere (claude.ai, a terminal's own claude)
  isn't seen, so "never on credits" means never when vibe looked, and says so.
- **Seen here, 2026-12-08** (this sandbox's sign-in, which may not be the user's work account): `overageStatus: "rejected"`,
  `overageDisabledReason: "out_of_credits"`, `isUsingOverage: false`, five-hour 4%, seven-day 20%. Overage rejected for want of
  credits would mean limits there are hard limits, not carried by credits: worth reading on the work account's sandbox.

## A chart of the record (asked 2026-12-08)

The token meter opens an overlay, as the (i) balloons do, with **Day** and **Week** views (as the Activity tab's):

- **What it plots is each window's fill over time**, not use per day: the five-hour window through a day (rising through a session,
  falling as it resets), the seven-day window through a week. A line at 100%.
- **Points only where there are readings** (turns, the start-up check, the scheduled check below): gaps are drawn as gaps, never
  joined, as vibe doesn't know what happened in them.
- **The answer the user is after, marked:** any moment a window wasn't "allowed", and any stretch with `isUsingOverage` true,
  shaded "on credits". An empty chart reads "never limited, never on credits while vibe was looking".
- **Use elsewhere shows indirectly:** a reading higher than the one before with no vibe turn between means use vibe didn't see
  (claude.ai, a terminal's own claude); the tooltip can say so.
- Drawn by the page itself (no charting library), in its light and dark themes; jsdom tests for the shapes and marks.

## A reading on a schedule (opt-in; asked 2026-12-08)

So the record has readings when nobody prompts, vibe can take one itself:

- **One for all vibes:** the record's file under `~/.vibe` gets a lock and the time of the last reading from any source. Each
  vibe looks now and then: a reading within the hour (a turn's, the start-up check's, another vibe's) means nothing to do;
  otherwise it takes the lock, looks again, and runs the check. While work goes on, turns keep it fresh and it costs nothing.
- **Only in a sandbox already running:** waking a stopped one for a reading costs far more than the reading; with none running,
  it waits, and the chart shows the gap.
- **The light sign-in check** (about 600 tokens on haiku, about $0.0001 a time, as the cache has lapsed after an hour): hourly
  all day is about a third of a cent a day; on a subscription, a sliver of its five-hour window. **Off unless turned on**, the
  setting saying that cost.
- **Per account:** sandboxes may be signed in to different accounts (or use an API key, which has no windows); readings are kept
  by the account `claude auth status` names, so one account's chart isn't mixed with another's.

## Questions

1. Should the reading also be kept across vibe restarts (the last one, with its age), so the meters aren't empty until a turn?
2. One reading for all the user's sandboxes (it is one account) rather than per sandbox: the newest any vibe has seen? That would
   need sharing between vibes (a file under ~/.vibe, as the Activity tab's).
3. A warning when a window passes some share (80%?), in the status balloon?
4. The record of readings: kept how long, and shown where (the tooltip, the Activity tab, both)?
5. The scheduled reading: every hour, or a choice of interval? Its setting per machine (user preferences), not per profile?

# Tests (when built)

- Go: parsing `df`'s output (mounts missing, a mount listed twice, odd sizes); choosing the fuller disk; the host reading behind an
  interface, so thresholds are tested without a real disk; no extra sbx exec per poll.
- jsdom: the bar, its tooltip and its colours; the host warning.
- Go: a `rate_limit_event` line kept as the latest reading (and one it can't read ignored); the page's state carrying it.
- jsdom: the token meters, their reset times and the reading's age; none without a reading; a reading past its reset shown as
  unknown; the meters on the top line, and folding on a narrow window; "on credits" when `isUsingOverage` is true.
- Go: readings kept in the record, shared by two vibes without losing one, pruned; peaks, times limited and times on credits
  worked out from it; readings kept per account.
- Go: the scheduled reading taken by one vibe of two, only past the hour, only in a running sandbox, never when off; the clock
  and the check stood in for.
- jsdom: the chart's Day and Week views, gaps left as gaps, limited and on-credits marks.
