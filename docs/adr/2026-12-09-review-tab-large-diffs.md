# The Review tab with a large diff: lines drawn near the screen, a card redrawn alone, the tab's own search

- **Status:** accepted, built 2026-12-09/10 on `feat/page-polish` (PR #47). Tried by hand by the user on the 700+ file review that
  prompted it: switching to the tab "nowhere near as bad", scrolling quicker, Ctrl+Enter after a comment goes to the next one
  "practically instantly"; the search and Ctrl+F tried and working.
- **Decided:** with the user, 2026-12-09 (agreed as the next branch's first item); Ctrl+F 2026-12-10.
- **Came from:** `docs/plan-review-tab-enhancements.md`, "Large diffs" (`git show eefbf10:docs/plan-review-tab-enhancements.md`); the
  loose ends left there stay in that plan.

## Context

On a 735-file review, switching to the tab took about a second and going to the next comment spiked past a second. Measured in Firefox
(735 files x 40 lines): 204,490 elements; to Review 1041-1089 ms; with the diff bodies stripped from all but 20 cards, 151-170 ms. The cost
scaled with the number of elements. `content-visibility: auto` on the cards was worse (about 1.2 s); `content-visibility: hidden` on the
hidden panel split the cost each way, the same in total; `contain` on the cards changed nothing.

## Decision

- **A card redraws itself, not the review.** The next-comment spikes were `redrawCard` falling back to a whole `drawReview` for any card
  holding a `textarea`; every commented file has a reply box, and going to a comment loads its file's colours, so each step rebuilt every
  card, twice. Now the card's insides are redrawn in the same element, drafts kept and focus given back; only a card being typed in waits
  for the whole redraw. Long frames on going to a comment went from 700-1600 ms to none.
- **A file's lines are drawn as it comes near the screen** (`watchNear`, observing every card against `#panel-review`, 800 px margin) and
  dropped as it leaves, leaving a placeholder of the height the lines had (`reviewView.bodyHeights`, by path and layout), or the height
  reckoned from the hunks before it was ever drawn (`gapHeight`/`linesHeight`). Commented files, and one with a comment being written,
  are always drawn. Only the placeholder and table are swapped, and the page keeps what is read still itself: a card wholly above it that
  grows or shrinks moves the scroll by as much, with the browser's scroll anchoring turned off on the tab (it let a file whose long lines
  wrapped push a comment jumped to off the screen, in Firefox; Safari has none). Going to a file, a comment or a match is always an instant
  jump: a smooth scroll, aimed where its target was as it set out, fell short by whatever was drawn taller on the way. To Review went from
  about 1000 ms to about 190 ms.
- **The tab has its own search** (`reviewFind`: the magnifier in the bar, F3, and Ctrl+F or Cmd+F on the tab), as the browser's find sees
  only the files drawn. It searches the diff's lines in every file shown (not those the filter hides, nor those ticked Viewed), without
  regard to case, from the file the page is in; going to a match draws its file. Ctrl+F pressed again inside the search is the browser's,
  for what the tab's search doesn't cover (the user: "the browser's ctrl-f won't find stuff").

## Consequences

- Not searched: lines opened from the gaps between hunks, comments (always drawn, so the browser finds them), and paths (the tree's filter
  is for those).
- A placeholder's reckoned height is short by any wrapping of long lines until the file has been drawn once: the scrollbar's thumb
  changes as such a file is drawn, but what is read stays put.
- `bigreview.firefox.test.js` (200 files) keeps going to a comment, the tree and the search working on files not drawn;
  `nearcomment.firefox.test.js` keeps a comment a little way down, past a file whose lines wrap, landing under its file's header.

## Not verified

Safari/WebKit. Long lines that wrap were tried by hand (a throwaway review, 2026-12-10): the first going to a comment fell short, which
led to the jumps and the page's own anchoring above; with them, tried again at full width and at about 80% and 50% of it: each comment
landed under its file's header (the last, at the end of the last file, in full at the bottom), and scrolling through the long lines stayed still.
