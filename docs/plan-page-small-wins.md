# Small wins on the page (next branch, agreed 2026-12-09)

Two small changes the user wants in the next branch, beside the Review tab's large diffs (`docs/plan-review-tab-enhancements.md`) and image
and SVG previews (`docs/plan-media-previews.md`).

## 1. Try again, when sbx fails to make a sandbox twice

PR #45 made a create that fails say so in plain words, and try once more when sbx left nothing behind (`src/vibe/createretry.go`). When the
second try fails too, from the page (a rebuild for a sign-in, say), the sandbox is gone and the page only says so.

- Offer **Try again** on the page then, which makes the sandbox again (as `vibe` in its folder would, restoring the agent's memories).
- Check first that the page's rebuild path works for a sandbox that no longer exists (it couldn't be checked without sbx when PR #45 was
  built); if not, the button runs the create path instead.
- Keep it from looping: one click, one try; a third failure says what sbx said and how to look further (`sbx ls`, the kit kept for a look).

## 2. The branch on each Profiles row

The user now uses the `vibe --manage` Profiles page as their launcher instead of going to folders, and wants each sandbox row to show the
branch checked out in its folder, beside its path.

- Read host-side with the go-git helper (never the git CLI in sandbox folders), with no sbx call (sbx can be slow).
- A folder that isn't a repository, or is on a detached HEAD, says so (or shows nothing, if that reads better); a folder that's gone already
  says so on the row.
- Cheap enough for many rows: read once per page load, and again on the page's refresh, not per poll.
