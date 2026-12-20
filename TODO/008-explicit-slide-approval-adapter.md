# TODO 008 — Explicit pending-slide approval/publication adapter

**Status:** Open for implementation. Source inspection and disposable
platform verification passed; the proposed mapper commands are not implemented.

- [x] Inspect the installed local approval view, form, template, naming, links,
  and proposal resolution. Separate publication from summary approval.
- [x] Write a bounded implementation contract:
  [approval adapter specification](../docs/approval-adapter-spec.md).
- [x] Verify platform permissions, CSRF, two independent publications, repeat
  behavior, title collision, stale pending revision, and historical downloads.
- [ ] Implement GET-only `dtmap approval-plan` for one pending new deck.
- [ ] Implement `dtmap approve --confirm-publication` against a reviewed plan.
- [ ] Refuse revisions/collisions/expanded scope in the initial adapter; preserve
  uncertain outcomes, verify public bytes, and avoid automatic retries.
- [ ] Run deterministic tests and the real approval CLI against a disposable
  Datatracker. Preserve control minutes/other deck and verify cleanup.
- [ ] Link results and mark only the verified implementation scope complete.

The commands named here are proposed, not implemented. This task does not
approve the actual MCP 503 summaries or authorize live publication. Existing
`dtmap upload` continues to submit pending proposals only. Active file-revision
support remains outside the initial new-deck approval adapter.


[Verified platform findings and evidence](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-slide-publication-findings.md).
The platform test used enforced-CSRF Django requests, not a mapper approval CLI.
A submitter's POST returns 200 status-only without approval; the unrelated user
is denied with 403. Same-title collisions can revise an existing deck, and
approving an older pending revision can supersede a newer file. These outcomes
justify the initial adapter's explicit new-deck-only scope and refusal rules.
