# Going back to an earlier conversation

Asked for 2026-12-02, from a user: ask an unrelated question in a new conversation, then go back to the one before. Specced with
the user 2026-12-10; numbers and wording are starting points, to be tuned by play-testing.

## What the user sees

"New conversation" becomes a split button, like GitHub's merge button: the button still starts a new one; its arrow opens a list
of the sandbox's earlier conversations, newest first, one line each:

```
2026-11-01 (feat/review-enhancements): added new widget, fixed issue where a comment disappeared
```

- The date is when the conversation was last used; the branch is the one it was on then.
- The line is a summary, a brief one, made by an agent (as the Activity tab makes its summaries): a first prompt can be long, or
  says nothing ("carry on"). Until a summary is made, the line shows the first prompt, cut short.
- Some way to see a little more of a conversation before going back to it (a longer summary, or the first prompt in full, on hover
  or a ▸): to be settled by play-testing.
- Going back to one puts its events back on the page and resumes the agent in that session. The conversation being left joins the
  list, so the user can go back and forth between two.
- A conversation whose transcript is gone (from the sandbox, by a rebuild or Claude Code's 30-day clean-up, and from the host) is
  shown greyed out, saying so, not hidden.

## What there is now

- `<name>.conversation.json` is the page's record (what the Conversation tab draws: the last 2000 events, at most 32 MB) and the
  session id. New conversation (`conversation.afresh`, `internal/companion/conversation.go`) clears both.
- Claude Code keeps every session's transcript in the sandbox's `~/.claude/projects/<folder>/<session>.jsonl`, which
  `--resume <session>` reads, until the sandbox is rebuilt, or for 30 days (`cleanupPeriodDays`, its default). Each line carries
  `gitBranch`, `timestamp`, `cwd`; the first user line has the first prompt. Sizes vary widely: 2 KB to 134 MB (68 MB gzipped)
  in this repo's sandbox on 2026-12-10, 450 MB for 12 sessions.
- `<name>.transcript.tgz` on the host is a copy of the current session's transcript, made after each answer and put back into a
  sandbox that lacks it (`keepingTranscript`, `src/vibe/conversation.go`). Only the current one.
- The Activity log (14 days) has no session ids and not enough to restore a conversation: no help here.

## What it takes

1. **Keep the one being left.** On New conversation and on going back, keep the conversation being left instead of clearing it:
   its page record and its transcript copy, by session id, with what the list shows (last used, branch, first prompt, summary).
2. **Limits, per sandbox.** The last 10 conversations are listed. Host transcript copies are kept within 500 MB, the oldest
   dropped first; page records are kept for all 10. No time limit, no setting for now.
3. **Summaries.** Made when a conversation is left (and, for those from before this, when first listed): a one-shot Haiku call in
   the sandbox, as `src/vibe/activity.go` does, from a condensed transcript (the user's prompts and the agent's closing words,
   bounded in size). Kept on the host by session id, so each is made once. A failed summary leaves the first prompt showing and
   is retried later, not silently forever.
4. **The split button and its list**, redrawn only when what it shows has changed (no rewrite on each poll).
5. **Going back**: as New conversation, but to that session: its events put back on the page, the agent resumed with `--resume`,
   its transcript put back into the sandbox first if it was rebuilt since (as is done for the current one now).
6. **Background work**: as with New conversation, an agent with background work belongs to the conversation being left: going
   back asks first, and ends it.

## Conversations from before this is built

Wanted (the user: "immediate value"), cost to be looked into first. Their page records are gone, but their transcripts are in the
sandbox until it is rebuilt.

- **Listing them** needs one `sbx exec` that reads each session file's head (first prompt, branch, times) in the workspace's
  project folder: one batched call, never one per session (sbx can be slow). Subagent transcripts (in sub-folders) are left out.
  Sessions started in a terminal in that folder show up too: they can be resumed all the same.
- **Drawing them** means making page events from the transcript: its `user` and `assistant` lines carry the same API messages as
  the `stream-json` lines the page draws now, so most map across (a user line with a string prompt → a user event; assistant and
  tool-result lines → agent events; a turn's end → done). What vibe added itself (notes, errors, denied, review events) can't be
  rebuilt.
- **Only the last 10 turns are drawn** (agreed 2026-12-10). The sandbox sends only the file's tail (`tail -c`, a few MB, not
  134 MB), and the host keeps the last 10 turns from it, or fewer when the tail holds fewer. A turn starts at a user line whose
  content is a prompt, not a tool result. A single turn can be huge, so the tail's bytes bound it too: a turn cut by the bound
  is drawn from where the tail starts, and says so. The page prefaces it: "This was a long conversation; its last 10 turns are
  shown. The agent remembers all of it." (`--resume` reads the whole transcript in the sandbox: only the page shows less.)
- **The summary** of such a conversation is made from all its prompts (small even in a long one) and the agent's last few
  answers, so it says what the conversation was about, not only how it ended. They are gathered in the sandbox, in the same
  exec as the summary is made: the whole file never leaves it.
- Conversations kept by vibe from now on don't need any of this: their page record comes back as it was.
- **Risk:** the transcript's format is Claude Code's own and not documented; only `type`, `message`, `timestamp`, `gitBranch` and
  `isSidechain` are relied on, and a line not understood is skipped and counted, not fatal.

First step on the branch: a spike that turns one real transcript's last 10 turns into page events (checking where turns start,
including in a compacted conversation) and times sending a tail through `sbx exec`, before building the rest on it.

## Still open, for play-testing

1. How brief the summary is, and whether the date and branch say enough without it.
2. How the "a little more" view works.
3. Whether 10 and 500 MB are right.
