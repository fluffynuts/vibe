# The Review tab: enhancements (planned, not built)

What is left of the Review tab after `docs/adr/2026-10-15-review-tab.md`: the loose ends
of the first build. None is urgent. `docs/plan-review-reopen-and-ranges.md` is a separate plan for the same tab, and
`docs/adr/2026-10-29-stop-ends-review.md` for stopping the agent while it writes a review (built).

## Loose ends of the first build

- **Tabs open on the same review don't sync.** Each has its own drafts, open composer and edit in progress, and only sees another's changes on its
  next poll. Ideally they would sync (the user, 2026-10-16). Meanwhile, edit and delete find a comment by when it was said, not its place, so a tab
  behind the times can't change the wrong one.
- **Large diffs (next branch, agreed 2026-12-09):** switching to or from the tab with a 735-file diff stalled for seconds (reported
  2026-12-07). Measured in Firefox: 735 files x 40 lines = 204,490 elements, to Review ~890 ms, to Conversation ~95 ms; with bodies stripped
  from all but 20 cards (23,795 elements), ~105 ms. So the cost scales with elements (style and layout on show). Tried and rejected:
  `content-visibility: auto` on `.review-file` (worse, ~1.2 s); keeping the hidden panel laid out with `content-visibility: hidden` (split
  ~480 ms each way, same total).
  - Plan: each file's card and header always; its diff body built when near the viewport (the page already observes cards for colouring) or
    when gone to (the tree, a comment, goTo).
  - The browser's Ctrl+F then can't find undrawn text, so the tab gets the page's own search over the diff data (like the conversation's),
    which draws the matching file and scrolls to it (the user's idea).
  - Moving between comments was painfully slow too, on a 700+ file review (the user, 2026-12-09): measure going to the next and previous
    comment (the bar's arrows, the comments pane's cards), not only the switch to and from the tab, and make it the first thing the change
    is judged on.
  - Measure before and after with the scratch test (kept at `/tmp/vibe-scratch/` on the dev machine: a `zz_` Go test and a `zz-` uitest,
    run with `VIBE_SCRATCH=1 VIBE_SCRATCH_FILES=n`); keep tests for going to a comment in an undrawn file. Expect several test rounds.
  - Still open from the first build: a very large tracked diff has no cap, and meets the helper's time and memory limits ("reading the
    repository took too long"); only an untracked file too large to show is marked.
- **A Windows host** has never been seen: is the review folder's path the same inside the sandbox, and does the host have what it needs? The tab
  is meant to say so if not.
- The user's global instructions name diffity for reviews, which is gone: theirs to change.
- Never asked for since the first build, so only listed: submitting to a GitHub pull request, reverting hunks, guided tours beyond the reading
  order.

Built 2026-11-25 on `feat/review-tab-pr-link`, and moved to `docs/adr/2026-11-25-review-to-pr.md`: going to the next unresolved comment,
Submit saying why it can't, and the branch's pull request in the top bar (`git show 0bf625a:docs/plan-review-tab-enhancements.md` for
the plan as it was).
