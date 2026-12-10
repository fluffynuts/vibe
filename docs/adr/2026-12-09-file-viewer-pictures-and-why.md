# The file viewer shows pictures; every file the agent names says what it is, and offers what it can

- **Status:** accepted, built 2026-12-09/10 on `feat/page-polish` (PR #47). Tried by hand by the user: png, jpg, webp, gif and SVG
  (picture and source); a text file named `.png` shown as text; a 9.6 MB picture; muted buttons and their tooltips (too big, not text,
  outside the folder); the first, last and all of a 5.6 MB log; Show it anyway for a 38.7 MB picture; a 111.5 MB log offering only its
  first or last 1 MB and its path, the path copied being the one on the host (on Linux, and on a Windows VM, where Explorer opened
  the copied path); the last 1 MB numbered as the file's lines; a path named
  before its file existed becoming a button when the background work that made it ended.
- **Decided:** with the user, 2026-12-09 (pictures) and 2026-12-10 (the rest, asked for after trying the pictures).
- **Came from:** `docs/plan-media-previews.md` §1 (`git show eefbf10:docs/plan-media-previews.md`; its §2, video and audio, stays a
  plan) and `docs/plan-file-refs.md` (`git show 4971dbc:docs/plan-file-refs.md`).

## Context

A file the agent names in code is a button showing it once vibe has said it is one. Before this, only text up to 1 MB was: a picture was
plain code, as was a text file named `.png`, a log over 1 MB and anything outside the folder, with nothing saying why. The user: "the
user should never wonder why", and "the user should be in control, not us", with vibe guiding them to the safe choice.

## Decision

- **Pictures are shown** (png, jpg, gif, webp) when their first bytes are the picture their name says (`http.DetectContentType`); a file
  named as one that isn't is any other file, so text is shown as text. They are sent as a data: URL in the JSON: the page's CSP allows
  `img-src data:` only. **An SVG is drawn** through an `<img>` data: URL, never put in the page as markup, so its scripts don't run, with a
  Picture/Source switch; named at a line, it opens at that line of its source. Pictures are shown up to 10 MB at first (a screenshot is
  easily past 1 MB), text up to 1 MB.
- **Every file that is there is a button.** `/api/workspace-files` says, of each path it is asked about, whether it is shown whole, or
  why not (`tooBig`, `pastCeiling`, `notText`, `outside`); those not shown whole are muted, the tooltip and `aria-description` saying why.
  A path with nothing behind it stays plain code: most such aren't paths at all (`safe.directory`). Only code ending in an extension is
  asked about.
- **The viewer offers what it can.** Text over 1 MB: the first 1 MB, the last 1 MB (cut at a line; the end of a log is usually what is
  read), or all of it, saying the tab may be slow. A picture over 10 MB: Show it anyway. Never more than 100 MB (`maxEverShown`), which
  could freeze the tab: past it, a text file offers only its first or last 1 MB, a picture nothing. Where nothing of a file is shown, it
  offers **Copy the path**: for a file in the folder, its path on the host, worked out by vibe where it runs (so a Windows path on Windows);
  for one outside, the path as the agent wrote it.
- **The last 1 MB is numbered as the file's lines are**, the line ends before it counted, up to 100 MB; past that it isn't numbered, and
  says counting would mean reading all of it.
- **Outside the folder is never shown, nor looked at**, whether or not anything is there: any path that leaves it (whole, by `..`, by `~`
  or by a link). The agent chooses these paths, so the folder is what keeps a page from showing anything else on the user's machine; the
  viewer says so.
- **Paths still plain are asked about again** when the agent's turn, or its background work, ends: one ask for all of them. An agent
  often names a file before writing it. Once asked with the agent idle (nothing running, nothing in the background), a path still plain
  isn't asked about again, so the asking doesn't grow with the conversation; a page reload asks about everything once more.

## Consequences

- What a button says is decided when it is drawn and not stored; a page reload asks again.
- The check reads only a file's first 8 KB: a file that turns out not to be text when read whole is refused then.
