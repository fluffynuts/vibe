# Going back to an earlier conversation (idea, not specced)

Asked for 2026-12-02, from a user: ask an unrelated question in a new conversation, then go back to the one before. To be specced
before it is built, on a branch of its own.

## The idea

"New conversation" becomes a split button, like GitHub's merge button: the button still starts a new one; its arrow opens a list
of the sandbox's last few conversations (five, say), each by its first prompt, its date and the branch, to go back to.

## What there is now

- `<name>.conversation.json` is the page's record (what the Conversation tab draws, the last 2000 events) and the session id. New
  conversation (`conversation.afresh`, `internal/companion/conversation.go`) clears both: nothing of the old one is kept.
- The agent's own transcript of every session stays in the sandbox's `~/.claude/projects/…`, which `--resume <session>` reads, until
  the sandbox is rebuilt.
- `<name>.transcript.tgz` on the host is a copy of the current session's transcript, made after each answer and put back into a
  sandbox that lacks it (`keepingTranscript`, `src/vibe/conversation.go`), so a rebuild doesn't lose it. Only the current one.

## What it would take

1. On New conversation, keep the one being left instead of clearing it: its events and its transcript copy, by session id, the last
   few per sandbox (bounded on disk), with what the list shows (first prompt, when, branch).
2. The split button and its list.
3. Going back: as New conversation, but to that session: its events put back on the page, the agent resumed with `--resume`, its
   transcript put back into the sandbox first if it was rebuilt since (as is done for the current one now).
4. As with New conversation, an agent with background work belongs to the conversation being left: going back asks first, and ends
   it.

## Questions for when it's specced

1. How many to keep, and for how long?
2. What a conversation is called in the list: its first prompt, or a summary (as the Activity tab makes)?
3. Is the one left by going back kept too, so that the user can go back and forth between two?
4. Conversations from before this is built can't be offered: their page record is already gone.
