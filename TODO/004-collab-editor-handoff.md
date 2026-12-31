# TODO 004 - Maintain the generic collaboration-editor handoff only

**Status:** Complete for the December 30, 2026 documentation checkpoint.

- [x] Keep the editor contract generic, without MCP, target or Datatracker behavior.
- [x] Specify source-to-editor associations as mapper-owned data; no association
  adapter or persisted schema is claimed implemented.
- [x] Refresh `docs/collab-editor-requirements.md` against the qualified editor
  revision `e4acdc4`, retaining the original requirements as a historical baseline.
- [x] Leave all other repositories and running services unchanged.

Corrected the stale claim that scripted create/import is absent. Documented
actual import/discovery/snapshot/export commands, routes, 512 KiB content limit,
idempotency, remote authorization and exact source-byte export. HTML is escaped
source in a `<pre>` wrapper, not Markdown rendering. Local image bundles are
not uploaded by the text-only create request.

Mapper-to-editor import, private association storage, reviewed snapshot intake
and Minutes upload remain future implementation work. This task closes only
the handoff-maintenance checkpoint. It does not create an online workflow or
assign JJ another editor qualification run.

Verification was read-only source and existing-test inspection plus local
link/format checks. No new Go suite, browser test, server request, actual MCP,
credentials or personal review/execution by JJ is claimed.

[Current handoff](../docs/collab-editor-requirements.md) ·
[Version-bound review evidence](../docs/evidence/editor-handoff-review.json).
