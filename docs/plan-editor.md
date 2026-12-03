# A file browser and editor on the page (planned, not built)

Asked for 2026-12-01: view and edit the repository's files from the companion page, so that nobody needs an IDE open beside vibe
to look at or change a file. Not Monaco, and no plugins: a file tree, tabs, syntax highlighting, a split view, and a vim mode that can
be turned on and off. On a branch of its own, after PR #44.

## Decided with the user

- **The workspace first, handled directly.** vibe on the host reads and writes the workspace folder itself: fast, and no `sbx`
  involved. That is the first pass, and is useful on its own.
- **Outside the workspace later, through `sbx exec`, and slower is fine.** Folders start collapsed; opening one is one `sbx exec`,
  and so is viewing a file; editing writes a temporary file and copies it into place. Not the main use, but it answers "what did the
  agent put in `/tmp`?", which comes up often.
- **CodeMirror 6, as a committed bundle.** Fetching, bundling and testing an update is done by a program, not an agent: the same
  inputs always make the same bundle, and an update is a command whose result is tested before it's committed.
- **Not wanted:** Monaco, plugins, language servers, completion.

## The shape

A **Files** tab beside Review:

- A tree of the workspace, folders collapsed until opened, read a folder at a time. Double-click (or Enter) opens a file in a tab.
- Tabs along the top of each pane; a dot on one with unsaved changes; middle-click or its ✕ closes it (asking first if unsaved).
- The view can be split into two panes side by side, each with its own tabs; a tab can be dragged from one to the other.
- Syntax highlighting, in the page's light and dark themes.
- A vim mode toggle, remembered in the user's preferences (`user-preferences.yaml`, as the theme is), off by default.
- Ctrl+S saves. Leaving the page with unsaved changes asks first.

## Phases (each usable without the next)

1. **Browse and view the workspace.** The tree (one request per folder opened, listing names, kinds and sizes), files opened read-only
   in tabs with highlighting. Reads use the rules `openWorkspaceFile` (`internal/companion/viewfile.go`) already enforces: nothing
   outside the workspace, whether by `..` or by a link, and only plain files; binary files and files over a size limit say so rather
   than open.
2. **Edit and save.** See "Saving" below.
3. **Split view.** Two panes, tabs movable between them; the split remembered for the session.
4. **Vim mode.** `@replit/codemirror-vim`, toggled from the Files tab's bar, kept in the preferences.
5. **Outside the workspace (later).** See "Outside the workspace" below.

## Saving

The agent edits the same files, so a save must never silently overwrite work it doesn't know about:

- A file is opened with a fingerprint of what was read (its content's hash). A save sends that fingerprint back; the host writes only if
  the file on disk still matches it. If not, the save is refused, and the page offers: reload theirs (losing mine), keep mine
  (overwrite), or compare the two.
- Writes are atomic: a temporary file in the same folder, then a rename, keeping the file's mode. Line endings (LF or CRLF), a byte
  order mark and whether the file ends with a newline are kept as they were found.
- A tab with no unsaved changes whose file changes on disk (the agent edited it) reloads on its own, saying so; one with unsaved
  changes is marked as changed underneath, and the conflict is dealt with when it is saved.
- Writing follows the same rules as reading: inside the workspace, never through a link, plain files only. A new file in a folder
  could come later; deleting and renaming are not in the plan.

## Outside the workspace

- The tree has a second root, the sandbox's `/`, with shortcuts to `/tmp` and the agent's home, all collapsed.
- Opening a folder is one `sbx exec` listing that folder alone (name, kind, size); a file is read with one `sbx exec`, capped in size.
  Listings are kept until the folder is opened again or refreshed, and the page never waits on one to do anything else (the lesson
  "minimise sbx calls": sbx can be very slow).
- A save writes to a temporary file in the sandbox and moves it into place, as the agent's user, as `sandboxFileWrite`
  (`src/vibe/instructions.go`) already does for the agent's instructions. The fingerprint check is done in the same exec, before the
  move.
- Only while the sandbox is running; otherwise that root says so.

## The editor bundle

- `tools/editor-bundle/`: a `package.json` and lock file pinning CodeMirror 6's packages (`@codemirror/state`, `view`, `commands`,
  `language`, `search`, the `lang-*` packages for the languages vibe's users write, `legacy-modes` for the rest such as shell and C#),
  `@replit/codemirror-vim`, and esbuild; and an entry file exporting what the page uses.
- `make editor-bundle` runs `npm ci` and esbuild into `internal/companion/ui/editor.js`, minified, with no timestamps or absolute paths,
  so the same lock file always makes the same bytes. The packages' licences (all MIT) go in a file beside it.
- `make editor-bundle-check` rebuilds it and fails if the result differs from what is committed. CI runs it, so the committed bundle is
  always the lock file's.
- Updating is a program, not an agent: `make editor-bundle-update` updates the lock file, rebuilds, and runs the editor's Firefox
  tests, reporting what changed (versions and the bundle's size). It is committed only if those pass. Dependabot can propose the
  version bumps (folded into the next feature, as with the other bumps).
- The page loads the bundle only when the Files tab is first opened, so the rest of the page loads no slower. The Go binary embeds it,
  as it does the page's other files.

## Tests

- **Go:** listing, reading and writing inside the workspace; refusing `..`, links out, binary files and oversized files; a save
  refused when the fingerprint is stale; line endings, BOM and final newline kept; writes are atomic.
- **jsdom:** the tree, tabs, the unsaved mark and the split's layout, with the editor stood in for.
- **Firefox:** typing, saving, a conflict offered, vim mode on and off, highlighting present, the split. These are the only tests that
  drive the real editor.
- **The bundle:** `make editor-bundle-check` in CI.

## Questions for later

- Should the tree show `.git`, `node_modules` and ignored files? Probably shown but dimmed, with `.git` hidden.
- Should the agent be told when the user saves a file (a line in the conversation), so it doesn't work from a stale read?
- Find in files (on the host, over the workspace) would be a natural next step; it isn't in this plan.
