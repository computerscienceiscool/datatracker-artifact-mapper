# TODO 008 — Explicit pending-slide approval/publication adapter

**Status:** Done for the bounded new-deck, single-session adapter. Source,
platform, deterministic tests, and real CLI/HTTP integration are verified.
No real MCP summary approval or shared publication is claimed.

- [x] Inspect the installed local approval view, form, template, naming, links,
  and proposal resolution. Separate publication from summary approval.
- [x] Write a bounded implementation contract:
  [approval adapter specification](../docs/approval-adapter-spec.md).
- [x] Verify platform permissions, CSRF, two independent publications, repeat
  behavior, title collision, stale pending revision, and historical downloads.
- [x] Implement GET-only `dtmap approval-plan` for one pending new deck.
- [x] Implement `dtmap approve --confirm-publication` against a reviewed plan.
- [x] Refuse revisions/collisions/expanded scope in the initial adapter; preserve
  uncertain outcomes, verify public bytes, and avoid automatic retries.
- [x] Run deterministic tests and the real approval CLI against a disposable
  Datatracker. Preserve control minutes/other deck and verify cleanup.
- [x] Link results and mark only the verified implementation scope complete.

The commands are implemented with separate explicit confirmation. This task
does not approve the actual MCP 503 summaries or authorize live publication. Existing
`dtmap upload` continues to submit pending proposals only. Active file-revision
support remains outside the initial new-deck approval adapter.


[Verified platform findings and evidence](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-slide-publication-findings.md).
The platform test used enforced-CSRF Django requests, not a mapper approval CLI.
A submitter's POST returns 200 status-only without approval; the unrelated user
is denied with 403. Same-title collisions can revise an existing deck, and
approving an older pending revision can supersede a newer file. These outcomes
justify the initial adapter's explicit new-deck-only scope and refusal rules.


[Actual adapter implementation proof](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-artifact-approval-proof.md).
All 33 top-level tests/203 cases, corrected mock-server race checks, vet/build,
and two real CLI publications over HTTP passed. Participant plan/approval
attempts were refused, a known collision stayed pending, repeats were blocked,
private receipts were checked, and database/listener/artifact/cookie cleanup
was verified. The first race check caught mock-state synchronization and its
failure is retained; it was corrected before the final passing checks.
