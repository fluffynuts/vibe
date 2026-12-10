# Every file the agent names says what it is (building on feat/page-polish)

**Done** on feat/page-polish (ee6cd9f, 723022d, 0e6fff7), hand-tested 2026-12-10. Beyond this plan: past the ceiling a text file
offers only its first or last 1 MB and its path (no "all"); Copy the path gives the file's path on the user's machine; the last
1 MB is numbered as the file's lines are, up to the ceiling (counting past it means reading it all).

Asked 2026-12-10, after `not-really.png` (a text file named as a picture) wasn't a button, and pictures over 1 MB weren't either.
The user should never wonder why one path is a button and another isn't, and should be in control: vibe guides them to the safe
choice, it doesn't decide for them. Agreed the same day.

## What it does

1. **A file that exists is a button, whether or not vibe shows it whole.** The page asks vibe about each path, as now; vibe now says
   for each one what it is: shown (as now), or why not. Those it won't show whole are drawn muted (a dotted underline), with a
   tooltip saying why: "4.2 MB, more than the 1 MB vibe shows", "not text (a binary file)", "outside the folder this sandbox works
   in". A path with no file behind it stays plain code with nothing said: most aren't paths at all (`safe.directory`).
2. **Clicking a muted one opens the viewer, saying why, with a way through where there safely is one:**
   - Text over 1 MB: **Show the first 1 MB**, **Show the last 1 MB** (a log's end is where it's usually read), **Show all of it**,
     with the size and a warning that the tab may be slow. A hard ceiling (about 100 MB) keeps one click from freezing the tab;
     past it the viewer says so and gives the path.
   - A picture over 10 MB: **Show it anyway**, with its size, under the same ceiling.
   - Not text and not a picture: what it is (its size), and the path to copy. No hex view.
   - Outside the sandbox's folder: why, and no way through. The agent chooses the paths, so the folder is what stops a page from
     showing the user's files from anywhere else (`~/.ssh`); that is what makes paths safe to be buttons at all.
3. **What's said of a path is asked again at the end of each agent turn**, for those that weren't files (or were): a file the agent
   named before writing it becomes a button once it is there. One ask for all of them, of those still plain; nothing is drawn again
   that hasn't changed.

## How

- `/api/workspace-files` answers `{files: [...], why: {path: {kind, message, size}}}`: kinds `tooBig`, `notText`, `outside`.
  `outside` for any path that leaves the folder (whole, by `..`, by `~` or by a link), whether or not anything is there: checking
  existence outside is itself a look outside, so it is never checked, and never said.
- `/api/workspace-file` takes `part=head|tail|all`; head and tail are the first or last 1 MB, cut at a line (and at a whole UTF-8
  character); all is up to the ceiling. The viewer says which part it shows ("the last 1 MB of 7.3 MB").
- Page: candidates keep their path; muted ones are buttons with `aria-description` for the why; the recheck runs on the turn's end.

## Tests

Go: each kind and message; head/tail cut at lines and characters; the ceiling; outside never says whether a file exists.
jsdom: muted buttons and their why; each viewer button; the recheck turns a plain path into a button, and leaves the rest alone.
