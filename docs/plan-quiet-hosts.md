# Hosts never told of, in any sandbox (building on feat/page-polish)

Asked 2026-12-10. Every new sandbox tells of the same blocked hosts (`http-intake.logs.us5.datadoghq.com:443`, Claude Code's
telemetry; `_http._tcp.gateway.docker.internal`; others), and each has to be dismissed again: Dismiss is kept in the browser's storage
for that sandbox's page alone (`vibe-companion-blocked-dismissed`, per origin). The user wants to say once "never tell me about this",
for every sandbox. No built-in list of hosts (decided: the user would rather choose them than have vibe ship rules for some).

## What it does

- The blocked-hosts notice on the Conversation tab keeps **Dismiss** (this sandbox, as now), with a ▾ beside it opening a menu:
  **Never tell me about these, in any sandbox**.
- Those hosts are kept by vibe on the host, in one file in vibe's home (`~/.vibe/quiet-hosts.yaml`), not per profile: a new sandbox is
  often a new profile. Every sandbox's page reads it.
- A host on the list is never news: no notice, no dot on the Network log tab. It is still listed in the Network log, still blocked,
  and can still be allowed there; its row says it is not told of, with **Tell me again**, which takes it off the list.
- Nothing is changed in sbx: this is only about being told.

## How

- `internal/quiethosts`: Load, Add, Remove on the file; writes under a lock (`internal/filelock`), as several vibes' pages can write.
- Companion: the state carries `quietHosts`; `POST /api/quiet-hosts` with `{add: [...]}` or `{remove: [...]}`. The file is read
  at most every couple of seconds, not on each page's poll.
- Page: `noteBlocked` leaves out quiet hosts as it does dismissed ones; the menu; the Network log row's mark and button.

## Tests

- Go: the file (add, remove, kept across loads, unknown file is empty, a broken one says where), the API (token, bad bodies).
- jsdom: the menu adds the notice's hosts and the notice goes; a quiet host blocked again is no news; the row's mark and Tell me
  again; Dismiss still this sandbox only.
