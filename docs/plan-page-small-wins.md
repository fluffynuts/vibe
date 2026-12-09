# Small wins on the page (next branch, agreed 2026-12-09)

Three small changes the user wants in the next branch, beside the Review tab's large diffs (`docs/plan-review-tab-enhancements.md`) and image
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

## 3. The Review tab's comments pane closes on a click outside it

The speech-bubble button slides a pane of every comment in over the diff; today it stays until that button is pressed again. The user wants
it to close when they click anywhere outside it (asked 2026-12-09, beside the large-diffs work on the same tab).

- A click outside the pane closes it; one inside it (a card, its filters, its order) doesn't. Clicking a card goes to that comment as it does
  now.
- The button that opens it still toggles it: a click on the button isn't taken as a click outside, which would close it and open it again.
- Escape closes it too, if it doesn't already, so it works from the keyboard; focus goes back to the button.
- A drag that starts inside and ends outside (selecting a card's text) doesn't close it.
- Tests (jsdom): outside closes, inside doesn't, the button toggles once, Escape closes and returns focus.

