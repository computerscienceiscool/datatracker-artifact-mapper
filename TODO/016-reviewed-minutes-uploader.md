# TODO 016 - Implement a separately reviewed Minutes uploader

**Status:** Open — workflow inspection verified; uploader not implemented.

The completed local TODO 015 prepares/imports editor drafts and receives an
explicit immutable snapshot. It does not upload Minutes to Datatracker.
This task keeps that existing gap visible rather than implying a complete
publication pipeline when the editor adapter is checked off.

- [x] Inspect the installed Datatracker's actual Minutes upload/revision workflow
  and permissions before choosing an adapter. Record evidence, not assumed routes.
- [ ] Define a reviewable plan for one existing group/meeting/session and an
  explicitly selected prepared derivative or received-snapshot artifact.
- [ ] Require exactly one `--publish-minutes-format`; never choose by file order,
  availability or live-editor state. Bind its source/provenance and byte hashes.
- [ ] Separate planning from authenticated, explicitly confirmed submission.
  Reuse existing account/access rules and preserve actual-operation attribution.
- [ ] Preserve the one-material Minutes model, existing URLs and revision history;
  verify behavior with fictional local materials rather than real meetings.
- [ ] Record before/after evidence, stale-input checks and uncertain POST recovery.
- [ ] Keep team approval policy, MCP numbering, migration/adoption and deployment
  outside this software adapter. It must not silently approve the content.

These are implementation goals, not newly delivered commands or permission to
publish actual MCP material. Five disposable workflow tests passed against
Datatracker `c621538`; only fictional records changed. No shared server or real
meeting was modified. See [findings and proof](../docs/minutes-upload-workflow.md).

**Next implementation slice:** read-only upload planning. Bind one explicitly
selected artifact to verified target/current revision and linked sessions. The
first executor should refuse shared/replacement scope and transformed formats
until separately qualified. Never automatically retry an uncertain Minutes POST:
the tested server created another revision for an identical retry.

[Derivative selection contract](../docs/minutes-derivatives.md) ·
[Received snapshot contract](../docs/editor-snapshot-receive.md).
