# A rebuild says what changed: the parts a sandbox was built from, kept beside its fingerprint

- **Status:** accepted, built 2026-11-30/12-01 on `fix/git-pager` (PR #44). Tried by hand: an environment variable added to the
  profile, named as added at the next start; `vibe -C` removing and then re-adding redis, listing the redis steps removed and added
  and the startup runner as changed; the colours on a terminal.
- **Decided:** with the user, 2026-11-30 (asked for after an unexpected rebuild for the new git-pager step), and the list's layout and
  colours 2026-12-01.
- **Came from:** no plan; asked for and built on the same branch.

## Context

A sandbox is out of date when the fingerprint of what it would be built from now differs from the one recorded when it was built
(`kitFingerprint`; see [2026-10-14-profiles-and-sandboxes](2026-10-14-profiles-and-sandboxes.md)). A fingerprint says that something
changed, not what, so a rebuild the user didn't expect couldn't explain itself.

## Decision

- **The parts are kept beside the fingerprint, which is unchanged.** A sandbox's record (`state.Instance.KitParts`) keeps a line for
  each part of what the fingerprint is made of: the agent, each environment variable, each published port, each folder given, each kit
  step (install step, startup step, file), and the rest of the kit as one part, each with a digest of its content. The fingerprint
  itself is made exactly as before: changing it would have taken every sandbox as out of date at once.
- **What changed is the difference between the parts**, grouped as added, changed and removed. A step is known by its description, or
  else its path or command; **a file is known by its path** and named by its description. The startup runner's description lists the
  startup scripts, so adding redis changed it, and matched by description it was named as removed and added. A file whose description
  is only its name (two plugins each have a `plugin.json`) is named by its path. Records written before files were known by their
  paths still match a file whose description hasn't changed.
- **Said on the terminal as a list** at a session start that finds the sandbox out of date, and at a re-compose (`vibe -C`, the Admin
  tab's, a restore's), which always rebuilds: a heading for each of added, changed and removed, bold, and a line for each part, its
  kind coloured (startup steps green, files cyan, install steps yellow), plain without a terminal or with `NO_COLOR`. A re-compose with
  nothing changed says so. Where there is one line to fill (the `--update-sandboxes` list, the page), it is said on one line.
- **The record is what the sandbox was built from.** It is taken from the kit and settings as the build read them from the profile
  (`asRead`, a copy taken at once), not read from the profile again when sbx has finished, nor taken from the kit as handed to sbx:
  - A rebuild reads the profile, then saves the agent's memories and removes the old sandbox, and sbx then takes minutes over a big kit.
    An edit in that time isn't in the sandbox, so it mustn't be in its record, or the sandbox would pass as up to date without it (the
    user, editing the profile during a rebuild).
  - The build adds the Claude theme step after reading the profile, and the theme isn't fingerprinted (a choice, not a change to the
    sandbox): recording the kit as handed to sbx would take every sandbox as out of date.
- **Older records:** a sandbox recorded without parts says it changed but that what changed can't be named. One that is up to date has
  its parts recorded when its session starts (it was built from what it would be built from now), so its next change can be named.

## Consequences

- The first rebuild after upgrading to this vibe can't name its change; every one after can.
- A change is named by what its step says of itself: a step whose description changes alongside its content is named as one removed
  and another added.
- **Known gap:** the reason is worked out before the five-second countdown, and the kit is read after it. A profile edited during the
  countdown is named as changed but not built in; the next start finds it missing and rebuilds. It corrects itself, so it is said here
  rather than guarded against.
