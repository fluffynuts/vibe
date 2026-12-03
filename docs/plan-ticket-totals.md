# Running totals per ticket on the Activity tab (idea, not specced)

Asked for 2026-12-01. Recorded so it isn't forgotten; to be specced, with the user's answers to the questions below, before it is
built, on a branch of its own.

## The ask

- **A running total of hours per ticket.** Any branch the user has given a ticket link (the row's (i) balloon, kept in
  `~/.vibe/activity/tickets.json`) gets its time added to that ticket's total.
- **Kept past the log's window.** The Activity tab's log is pruned after fourteen days and the Week view shows seven, but a ticket's
  total keeps counting what came before, after the marks and git history it came from have gone.
- **A ticket can be marked complete**, so it stops showing (its total no longer tied to any window, it would otherwise stay forever).
- **A third view beside Day and Week: "Tickets"**, listing the open tickets with their totals.

## What exists to build on

See `docs/adr/2026-11-26-activity.md`. Time per repository and branch is measured by vibe (marks) and estimated from git, rounded
and shared out per day. Ticket links are kept by repository and branch, with a copy button that puts the link first.

## Questions to settle when it's specced

1. **What is added up:** the time the Day view shows each day (after rounding and sharing out), or the raw measured and estimated
   time? The Day view's figure is what was logged on timesheets, so totals would match what was billed.
2. **When a day counts:** as the day passes, from the log, before pruning takes it? That needs a record of which days are already
   counted, so a day is never added twice (two vibes, a restart, a day recomputed after a late git push).
3. **Where totals are kept:** a new file under `~/.vibe/activity/` (per ticket link: total, the days counted, complete or not)?
   Several vibes share that folder, and the summaries' lock shows how they've been kept from colliding.
4. **A ticket on several branches or repositories** (the same link given to each): one total, added from all of them? Probably.
5. **A branch whose ticket link changes, or is taken away:** do days already counted move with it, stay with the old ticket, or go?
6. **Correcting a total:** an edit by hand (the user knows better), or only what was measured?
7. **Complete:** hidden from the Tickets view and no longer added to; shown again if more time is recorded on it? A list of completed
   tickets to reopen one?
8. **What the Tickets view shows per ticket:** the total, the time this week, the branches and repositories, when it was last worked
   on, the copy button; sorted by most recent work?
9. **Before it is built:** time logged before the feature existed can only be counted from what the log still has (fourteen days).
   Say so in the view, rather than show a total that looks complete.
