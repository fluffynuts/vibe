# Small wins: Try again after a failed rebuild, branches on the Profiles rows, the comments pane, stopping asks first, text that stays selectable

- **Status:** accepted, built 2026-12-09/10 on `feat/page-polish` (PR #47). Tried by hand by the user: the Profiles branches, the comments
  pane closing on a click outside, the tab's icon pulsing for background work, `vibe --stop` asking and naming the background task, the
  blocked-hosts notice selectable. Try again has not met a real failing sbx.
- **Decided:** with the user, 2026-12-09 (the plan's three); the rest asked for while trying the branch, 2026-12-09/10.
- **Came from:** `docs/plan-page-small-wins.md` (`git show eefbf10:docs/plan-page-small-wins.md`); the rest had no plan.

## Decision

- **Try again after a rebuild's create fails twice.** PR #45 made a failed create try once more when sbx left nothing behind. When a
  rebuild from the page (a sign-in's, or the Admin tab's) fails both, the sandbox is gone; the page now offers Try again where it says so
  (the Admin tab's Last action card, and under the sign-in card). It rebuilds at once, without asking (nothing is left to lose), and
  restores the agent's memories from their store, as the next `vibe` in the folder would. One try only: a Try again that fails too says
  where to look further (the log, the kit kept for a look, `sbx ls`) rather than offering another. The sandbox is taken as gone only when sbx answered
  and has none: sbx not answering also reads as no sandbox, and then the page says vibe can't tell, offers no Try again, and the
  Admin tab offers it once sbx answers (the sign-in card, which doesn't look again, points there). Rebuild… on the Admin tab, which
  asks first, is there throughout. A status error from before sbx is asked (a profile or kit that won't load) isn't taken for sbx's: the Admin tab shows it as it
  is, and offers no Try again.
- **Each Profiles row shows its folder's branch**, read on the host with go-git (`internal/folderbranch`, no git CLI) and no sbx call, by
  `GET /api/manage/branches` apart from taking stock, and again on coming back to the tab. The user now launches from that page.
- **A click outside the Review tab's comments pane closes it**; one inside doesn't, nor a drag that starts inside (selecting a card's
  text), and the button still toggles it.
- **Stopping asks first when it would end background work.** The guard on `--restart` and on the page's Stop and Restart asked only
  whether the agent was part-way through a turn; it now counts the agent's tasks running in the background too, and says how many would
  end. `vibe --stop` had no guard and now asks as `--restart` does (`askBeforeEnding`); `-f` skips the question.
- **The tab's icon pulses while the agent has work in the background**, not only while it answers; the finished dot waits for that work.
- **The page writes an element's text only when it changes** (`setText`, used for every element's text; `textwrites.test.js` forbids the
  direct write). A poll rewriting the same text made it unselectable (the blocked-hosts notice), for no reason the user could see. The
  user wants this always looked out for.

## Not verified

Try again against a real sbx failure: the path was checked by reading (a rebuild with no sandbox says "nothing to remove" and creates
it), and by tests with sbx faked.
