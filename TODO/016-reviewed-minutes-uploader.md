# TODO 016 - Implement a separately reviewed Minutes uploader

**Status:** Open — GET-only upload planning implemented; submission not implemented.

The completed local TODO 015 prepares/imports editor drafts and receives an
explicit immutable snapshot. It does not upload Minutes to Datatracker.
This task keeps that existing gap visible rather than implying a complete
publication pipeline when the editor adapter is checked off.

- [x] Inspect the installed Datatracker's actual Minutes upload/revision workflow
  and permissions before choosing an adapter. Record evidence, not assumed routes.
- [x] Define a reviewable plan for one existing group/meeting/session and an
  explicitly selected prepared derivative or received-snapshot artifact.
- [x] Require exactly one `--publish-minutes-format`; never choose by file order,
  availability or live-editor state. Bind its source/provenance and byte hashes.
  Delivered for the initial Markdown path; other publication formats are refused.
- [ ] Separate planning from authenticated, explicitly confirmed submission.
  Reuse existing account/access rules and preserve actual-operation attribution.
  - [x] GET-only planning records permissions/actor as unchecked and uses no saved login.
  - [ ] Add authenticated form/actor checks and separately confirmed submission.
- [ ] Preserve the one-material Minutes model, existing URLs and revision history;
  verify behavior with fictional local materials rather than real meetings.
- [ ] Record before/after evidence, stale-input checks and uncertain POST recovery.
- [ ] Keep team approval policy, MCP numbering, migration/adoption and deployment
  outside this software adapter. It must not silently approve the content.

Unchecked items remain implementation goals, not permission to publish actual
MCP material. Five disposable workflow tests passed against
Datatracker `c621538`; only fictional records changed. No shared server or real
meeting was modified. See [findings and proof](../docs/minutes-upload-workflow.md).

**Delivered planning slice:** `dtmap minutes upload-plan` accepts one prepared
Markdown derivative or a revalidated immutable snapshot receipt. It binds input
hashes to observed target/current Minutes/linked sessions using GET only. The
42 CLI fixture checks and nine actual-Datatracker compatibility checks passed.
See [command, limits and proof](../docs/minutes-upload-plan.md).

**Next implementation slice:** authenticated form/actor checks, then explicit
confirmed submission with before/after evidence and reconciliation. The first
executor should refuse shared/replacement scope and transformed formats until
separately qualified. Never automatically retry an uncertain Minutes POST: the
tested server created another revision for an identical retry.

[Derivative selection contract](../docs/minutes-derivatives.md) ·
[Received snapshot contract](../docs/editor-snapshot-receive.md).
