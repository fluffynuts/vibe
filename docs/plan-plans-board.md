# A Plans tab: the workspace's plans as a board (planned, not built)

Raised 2026-11-23 by the user: "I often ask you what plans are outstanding, when I could consult the board." It grows out of
`docs/plan-plans-view.md` (a list of the workspace's plan files, idea only); its decisions there still hold (only files in the
workspace; the viewer stays read-only; nothing run on the host to open a file), and that plan folds into this one when it's built.

## Decided (2026-11-23, with the user)

1. **A board on a Plans tab**, a card per plan or ADR file, in six columns (names open to suggestion):
   - **Ice box**: future plans, not started.
   - **On hold**: started, then set aside for something else (a change of tack to fix something; the Cursor and Codex branches).
   - **In progress** (WIP): what is being worked on now. A card names its branch.
   - **In review**: functionally complete, a review raised.
   - **Ready to merge**: the review is finished and the code is as wanted; waiting on CI and the merge.
   - **Shipped**: the ADR is written and the feature is merged into the main branch (master/main); nothing gets here before it is
     actually merged. Only the last 5 show, with "Show all" at the foot of the column.
2. **All plan and ADR files show**: the board is a view of the files in the workspace, tracked or not.
3. **The branch decides what is in progress.** When the checked-out branch changes, the cards in progress move to On hold, unless
   the work is being folded into the current branch (as this branch took in read-only tokens), when they stay. Several cards can be
   in progress on one branch; plans merged into one file become one card. Before a new card is pulled into In progress, the user is
   nudged to deal with what is on hold. Moving a card from On hold back to the Ice box sets it aside for good: no more nudges.
   Work is folded into the current branch when the user moves a card into In progress while another is there, or says to merge
   branch X into the current one (as has been done before).
4. **The board's state is kept by vibe**, not in the files: which column, order within it, branch, comments. The plan's text stays
   in the file. A JSON file to start with (as the review's store is), per folder; SQLite if it is ever needed.
5. **Comments on cards**, from the user and the agent, live, like a Review comment's thread, with **reactions**: GitHub's eight
   (👍 👎 😄 🎉 😕 ❤️ 🚀 👀), for familiarity. The agent can 👍 a comment it has taken in and reply only when it has a question.
6. **Who moves what** (a first cut, to be play-tested):
   - The user: out of In progress to On hold or the Ice box, to change tack; In progress to In review, which starts a review against
     the main branch; into In progress, which tells the agent the plan is starting (or folds it in, decided 3); and **abandons** a
     card, for a plan superseded or no longer wanted.
   - vibe, by itself: what it can see happen (In progress to In review when a review is raised; Ready to merge to Shipped once the
     main branch has the ADR; In progress to On hold when the branch changes).
   - The agent: asks for a move with a command like `vibe-review`'s (`vibe-plans move <plan> <column>`, `comment`, `reply`,
     `react`); writing the ADR from the plan and deleting the plan is its job, when the work is ready to merge.

## Proposed

- **Keyed by folder, not profile.** A profile can serve several sandboxes and folders, each with its own plans: the board's state
  belongs with the sandbox's own records in `~/.vibe` (as a review's does), one board per folder.
- **Files and the board kept in step.** A card is keyed by its file's path. A plan deleted when its ADR appears follows to the ADR:
  this repository's ADRs say where they came from (`- **Came from:** docs/plan-….md`). A file that appears gets a card in the Ice
  box (a plan) or Shipped (an ADR on the main branch); a file gone without an ADR leaves its card marked "file gone" until the user
  abandons it.

## Left for when it is built

The edges of who may move what (decided 6 is a first cut): to be found by play-testing, as the user said: "I don't have all the
answers right now".

## Not decided, not designed

Editing a plan's text on the board (the viewer stays read-only; see `docs/plan-plans-view.md`); creating a plan from the board;
notifications when the agent moves a card; reactions on Review comments (the same code could serve both).
