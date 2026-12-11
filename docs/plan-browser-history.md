# Back and Forward on the companion page

Asked for 2026-12-11, by the user: "I often press back, expecting to go back where I was". It came up while reading a review. The
agent's reply names #74, the user clicks it, reads that comment, and then wants to return to the comment they were answering.
Today Back leaves the page altogether.

This is for a branch of its own. The user expects edge cases nobody has thought of yet: places where history would help, and
places where it would get in the way. So everything below is a starting point, to be settled by play-testing.

## What there is now

- The page is one document with tabs. Moving between tabs, or to a comment, never touches the browser's history: the page has no
  `history.pushState` and no `popstate` handler.
- The token rides in the URL's fragment (`#<64 hex>`). The page also keeps it in localStorage, per origin, so per sandbox
  (`internal/companion/ui/app.js`, `token`). Only a fragment shaped like a token is taken for one.
- Ways the page moves you today, all in `internal/companion/ui/app.js`:
  - `select(tab)` switches tabs and keeps the choice in localStorage.
  - `openThread(id)` follows a `#N` link (`.thread-ref`, `.bare-ref`), from the Conversation tab or from another comment.
    It can switch to the Review tab.
  - `goToThread(id)` goes to a comment. It may clear the tree filter, or refuse with a toast: the file is ticked as viewed, the
    review is closed, or there is no such comment.
  - `goToComment(dir)` handles the ↑/↓ comment arrows.
  - `showReviewMatch()` handles the Review search's matches.
  - Picking a file in the Review tree.
  - The Admin tab's jump links (`admin-packages-all`, `admin-sync-card`, …).

## The approach

Use `history.pushState(state, '', location.href)`: the same URL, so the token stays in the address bar, and a state object saying
where the user was. A `popstate` handler then puts the page back there.

Not chosen: putting the place in the fragment (`#review/74`), with the token kept only in localStorage. That gives shareable,
readable URLs, but:

- In a private window localStorage may not keep anything, so a reload would lose the token.
- Copying the address would no longer carry the token.
- The token check on load would have to tell routes from tokens.

Worth revisiting only if a URL that names a place turns out to matter.

The state is small and plain:

```js
{ vibe: 1, tab: 'review', thread: 74, file: 'src/x.go', scroll: 1234 }
```

- `vibe: 1` tells our entries from anything else.
- `thread` and `file` are optional.
- `scroll` is the panel's scroll position, saved when the user leaves the entry, using `history.replaceState` on the current
  entry just before pushing the next one. Back then returns to where the user was reading, not just to the comment they jumped
  from.

## Which moves make an entry (first cut)

Each of these makes an entry:

1. Switching tabs, by click or keyboard.
2. Following a `#N` link to a comment, in either direction: Conversation → Review, or comment → comment.
3. Going to a file from the Review tree.
4. A Review search match the user moves to, but only the first one of a search. Each Enter does not add an entry; the following
   matches replace the current one. Otherwise Back would step through twenty matches.

These make no entry:

- the ↑/↓ comment arrows, which step through comments rather than jump;
- scrolling;
- opening dialogs or menus;
- toasts.

A `select()` the page makes itself (a tab hidden by a poll, the first open) makes no entry: it replaces the current one instead.

## What Back and Forward do

- They go to the entry's tab, then its comment or file, then its scroll position, without making a new entry while doing it (a
  `restoring` flag, or a `push: false` argument through `select`/`goToThread`).
- The page loads with `replaceState` of where it opens, so the first Back after one move returns there, not off the page.
- When the page's entries run out, Back leaves the page, as browsers do. We can't, and shouldn't, stop that.
- A reload keeps the browser's history and `history.state`. The page should restore the current entry's place on load, in place
  of (or over) the tab kept in localStorage.
- An open dialog (`<dialog>` modal, the glass) or menu: Back closes it rather than moving. Or Back is ignored while the glass is
  up. Play-test both.

## Edge cases to play-test

- The comment is gone by the time you go back to it:
  - resolved and hidden;
  - in a file now ticked as viewed;
  - on a review that has been closed or replaced.

  Do the same toasts as `goToThread` serve, or should Back quietly fall back to the tab?
- The tab is gone: Review hidden because there is no review any more, or Conversation hidden. Fall back to the first tab, as
  `select` does.
- The tree filter or Review search hides the target. `goToThread` clears the filter; should Back restore the filter that was
  set too?
- Scroll positions after content changes: the Log and Conversation grow at the bottom, and a review's diff changes between
  polls. A saved pixel offset may land somewhere else. Anchoring to the nearest comment or event may be needed.
- Switching conversation (going back to an earlier one, New conversation) while history entries point into the old one's
  events.
- Many tabs or windows on the same sandbox: history is per tab, so this should be fine. Check.
- bfcache: Firefox may restore the page from its back-forward cache after the user really left and came back. The polls must
  pick up again. Check `pageshow` with `persisted`.
- Keyboard: Alt+← / Alt+→ and mouse back buttons should just work through `popstate`. Check they don't also reach a focused
  textarea.
- The page's own Escape and arrow handling must not be confused with history moves.
- The Admin tab's in-page jumps: entries, or not?
- The Activity tab's day and week moves: entries, or not? These are the places the user expects to find.

## Open questions

1. Should Review search matches make one entry per search, or none at all?
2. Should Back while a dialog is open close the dialog, or be ignored?
3. When the target comment is gone, should Back show a toast and stay on the tab, or skip to the entry before?
4. Should reload restore the history entry's place over the tab kept in localStorage?
5. Should a tab switch the user makes themselves, by clicking the tab bar, make an entry? It is the most common move. It may
   flood history, or it may be exactly what the user expects from Back.

## Tests

- jsdom (`internal/companion/uitest`): jsdom implements `pushState`/`popstate`. Unit tests for:
  - which moves push and which replace;
  - restore after `popstate`, including a missing comment and a hidden tab;
  - no push while restoring.
- Firefox (`firefox.test.js`): one end-to-end flow. Follow a `#N` link from the Conversation tab to a comment, follow another
  from that comment, then `page.goBack()` twice and `page.goForward()` once. At each step, check the tab, the comment in view
  and the scroll position. Also cover a reload in between.
