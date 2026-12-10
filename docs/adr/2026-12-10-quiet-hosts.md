# Blocked hosts the user is never told of, in any sandbox

- **Status:** accepted, built 2026-12-10 on `feat/page-polish` (PR #47). Tried by hand by the user: the datadog host chosen in one new
  sandbox, no notice in the next new sandbox, the request still in its Network log.
- **Decided:** with the user, 2026-12-10.
- **Came from:** `docs/plan-quiet-hosts.md` (`git show 47e9784:docs/plan-quiet-hosts.md`).

## Context

Every new sandbox tells of the same blocked hosts (Claude Code's telemetry to `http-intake.logs.us5.datadoghq.com:443`, and others), and
each had to be dismissed again: Dismiss is kept in the browser's storage for that sandbox's page alone. The user wanted to say once
"never tell me about this" ("I'll never want to submit telemetry to datadog").

## Decision

- **Dismiss stays as it was**, for this sandbox; a ▾ beside it opens **Never tell me about these, in any sandbox**.
- **The list is vibe's, on the host**, in `~/.vibe/quiet-hosts.yaml` (`internal/quiethosts`), not per profile: a new sandbox is often a
  new profile. Changed under a lock (`quiet-hosts.yaml.lock`, `filelock.Lock`), as several vibes' pages can write it; read on each of the
  page's state polls (a small file). `POST /api/quiet-hosts` takes `{add}` or `{remove}`.
- **A listed host is never news** (no notice, no dot on the Network log tab), but it is still blocked, still listed in the Network log,
  and can still be allowed there. Its row says it is not told of, with **Tell me again**, which takes it off the list.
- **No hosts are listed by vibe itself**: the user would rather choose them than have vibe ship rules for some ("I'd leave out specific
  fixes").
- Nothing changes in sbx: this is only about being told.

## Consequences

- A file that can't be read is said on the page (`quietHostsError`), and its hosts are told of all the same.
- There is no page for the list as a whole: a host comes off it from a Network log row, so one never blocked again stays listed until
  the file is edited.
