# Windows follow-ups (planned, not built)

Found 2026-11-26 in a Windows 11 VM while hand-testing PR #42 (hidden console windows, the folder's path in the sandbox). To be done
on a branch of their own after `feat/activity`, tried in the VM.

## 1. The Sign-in card says "Signed in" when sbx's key is refused

**Done:** built and merged in PR #45 (2026-12-09), with what testing it in the VM turned up. A start tries the agent with a tiny
prompt and the card says Refused / Check failed / Needs a rebuild; a refused turn stops at the first refused retry; a sign-in that
doesn't take leads to a rebuild. The notes below are kept as the history of what was found.

- **2026-11-30:** an expired OAuth login is handled already: in two sandboxes the turn failed at once with "The agent isn't signed in" and
  Open Sign-in, and signing in worked. Two sandboxes that already existed each needed their own sign-in while a fresh one came up signed
  in: suspected that a sandbox keeps the login it had, not the global one (to test with a logout in the VM). Still to try: a rubbish API
  key (`"sk-ant-api03-not-a-real-key" | sbx secret set anthropic`, then a fresh sandbox), capturing the card, the turn and the
  conversation file.

- **Seen:** the VM had an Anthropic API key left in sbx's secrets from an earlier test, and it was invalid. Claude's `claude auth status`
  reported logged in (a key is configured; sbx injects the real one on the way out), so the Admin tab's card said "Signed in". A turn
  then looked hung: Claude retried the 401 ten times (`401 invalid x-api-key · retrying in 3s · attempt 5/10`).
- **Found 2026-12-01 (VM, rubbish key):** the terminal shows `401 invalid x-api-key · retrying in 15s · attempt 6/10`; the page showed
  only dots. Claude does report each retry on the stream the page reads, at once: `{"type":"system","subtype":"api_retry","attempt":3,
  "max_retries":10,"retry_delay_ms":2323,"error_status":401,"error":"authentication_failed",…}` (attempts 1-2 not reported; attempt 10
  came three times). vibe kept them (conversation file shows them once the turn ended, after Stop); the page has no drawing for
  `api_retry`. The stopped turn's result: `error_during_execution`, `terminal_reason: aborted_streaming`, errors listing 502s (likely
  remote-settings fetches). The Admin card said "claude: Signed in" throughout. Open question for the user: offer Stop on a 401, or
  stop the turn automatically.
- **To do:**
  - The card says what it can know: "an API key, kept by sbx" (when `SBX_CRED_ANTHROPIC_MODE` says so), not "Signed in".
  - A turn whose agent reports `invalid x-api-key` (or another auth failure) fails at once with "the API key was refused: set a new one
    (Admin → Sign-in) or remove it (`sbx secret rm anthropic -f`) and sign in", rather than waiting out the retries.
  - Find what the agent's stream says while it retries (its lines on the page's conversation stream), to match on.

The git pager (item 2 here, not Windows-specific) was built and merged in PR #44 (2026-12-01): the base `git-pager` step.

## Not vibe's

- `shim-start.lock` in the workspace after a sandbox stops: sbx's (since 0.54.0; its tracker's issue 913), fixed in sbx's nightlies.
