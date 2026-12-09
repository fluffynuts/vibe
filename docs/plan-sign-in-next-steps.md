# Signing in: what is left

What was built first is in `docs/adr/2026-10-29-signing-in.md`. Since then (PR #45, merged 2026-12-09) the Sign-in card tries the agent at
each start and says Refused / Check failed / Needs a rebuild; a refused turn stops at the first refused retry; a sign-in that doesn't take
leads to a rebuild (a key stored on the card, to a restart); sbx's own sign-in is offered, and signed out and in again where it doesn't take;
a terminal session's agent is ended and attached again around a restart or rebuild. The PR's description lists it all.

## Built since this plan was written

- **An API key from the page:** the card's "Use an API key instead" runs `sbx secret set anthropic` with the key on stdin (never on a
  command line, in a log, or kept). Built before PR #45.

## Left

### The keyring stall

- `sbx secret ls` and `sbx ls` stalled on a host whose KWallet waited for a password; sbx uses the system keyring. **Unverified** suggestion:
  point `DBUS_SESSION_BUS_ADDRESS` at a bus that doesn't exist, `sbx daemon restart`, and sbx says "No keychain detected". If it works it must be
  the user's choice, said plainly (a file in place of the keyring is a weaker store). Same family as the shelved keyring-hang notes.
- Open: does sbx honour it, and what does it print?

### Left from the signed-out start

- Letting the terminal flow finish for the page: signed out on a terminal, `sbx exec`'s own flow starts the sandbox once confirmed; the page has no
  terminal, so it cannot.
- A language-neutral signal for `sbx ls` failing (`signin.Docker` matches "not signed in"; vibe matches sbx's English in several places).

### Other agents

- Cursor, and other agents, the same way once their sign-in can be read; build alongside Claude's with the same structure so the next agent can
  generalise. Parked: no tester for another agent.

### Seen in the VM, not yet settled (2026-12-09)

- **An "unknown" conversation after a rebuild:** once, the page's conversation couldn't be resumed after a rebuild whose earlier turns had
  failed with "couldn't verify your sign-in" (Claude Code exiting before answering). Guess: a failed turn left the page pointing at a session
  id with no transcript (vibe keeps a copy only after an answer). Not seen again; next time, keep `~/.vibe/companion/<name>.conversation.json`
  before starting a new conversation.
  - Ruled out (checked 2026-12-09): a sandbox trashed and made again. The page's conversation and vibe's copy of the transcript live on the
    host (`state.ConversationPath`, `state.TranscriptPath`), are removed together and only by a delete (`state.Remove`: `--delete`, the
    Profiles page), and the copy is put back into a sandbox that lacks it before the agent resumes (`keepingTranscript`).
  - A guard, if it's the failed turns: take a new session id only once a turn has answered, or, when a resume says no such conversation, fall
    back to the last session vibe holds a transcript of (saying so on the page).
- **A sign-in sbx says worked but that doesn't take** (sbx v0.55 on Windows: "You are signed in", then `sbx ls` "not signed in"): vibe now
  offers to sign out and in again, which mended it by hand. Its code path is tested with a stand-in sbx only; not yet seen offered for real.
- **A secret set for one sandbox:** `sbx secret ls` is assumed to show it under the sandbox's name in its SCOPE column (Needs a rebuild reads
  it). Never seen; check if one is ever set.

## Settled (kept for the reasoning)

- A restart never brought a sign-in to a sandbox in the VM (four runs with mode `none`, besides those with `apikey`); a rebuild always did.
  So a sign-in leads straight to a rebuild. Should a case turn up where a restart is enough, the card's "after the restart" path is still
  there for a key.
- A sandbox made while sbx held a sign-in reads `SBX_CRED_ANTHROPIC_MODE=none`, not `oauth`.
