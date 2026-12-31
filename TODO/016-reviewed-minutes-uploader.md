# TODO 016 - Implement a separately reviewed Minutes uploader

**Status:** Complete for the initial Linux/unshared-Markdown adapter.
Creation, revision, actual-actor evidence and GET-only uncertain-outcome recovery
are implemented and qualified. Shared/replacement execution, other upload
formats and real archive adoption remain outside this completed scope.

The completed local TODO 015 prepares/imports editor drafts and receives an
explicit immutable snapshot. It does not upload Minutes to Datatracker.
That editor round trip remains separate from the confirmed publication adapter
completed here; editor completion alone never authorizes publication.

- [x] Inspect the installed Datatracker's actual Minutes upload/revision workflow
  and permissions before choosing an adapter. Record evidence, not assumed routes.
- [x] Define a reviewable plan for one existing group/meeting/session and an
  explicitly selected prepared derivative or received-snapshot artifact.
- [x] Require exactly one `--publish-minutes-format`; never choose by file order,
  availability or live-editor state. Bind its source/provenance and byte hashes.
  Delivered for the initial Markdown path; other publication formats are refused.
- [x] Separate planning from authenticated, explicitly confirmed submission.
  Reuse existing account/access rules and preserve actual-operation attribution.
  - [x] GET-only planning records permissions/actor as unchecked and uses no saved login.
  - [x] Implement GET-only authenticated form/actor checks with fixture coverage.
  - [x] Qualify preflight against the actual disposable Datatracker profile/API/form.
    Passed 34 checks using 154 GETs and zero mapper POSTs; initial mismatch and fix recorded.
  - [x] Add separately confirmed submission and actual-operation attribution.
- [x] Preserve the one-material Minutes model, existing URLs and revision history;
  verify behavior with fictional local materials rather than real meetings.
- [x] Record before/after evidence, stale-input checks and uncertain POST recovery.
- [x] Keep team approval policy, MCP numbering, migration/adoption and deployment
  outside this software adapter. It must not silently approve the content.

Completion describes software behavior, not approval to publish actual MCP
material or a claim that JJ personally reproduced the tests. Five disposable
workflow tests passed against
Datatracker `c621538`; only fictional records changed. No shared server or real
meeting was modified. See [findings and proof](../docs/minutes-upload-workflow.md).

**Delivered planning slice:** `dtmap minutes upload-plan` accepts one prepared
Markdown derivative or a revalidated immutable snapshot receipt. It binds input
hashes to observed target/current Minutes/linked sessions using GET only. The
42 CLI fixture checks and nine actual-Datatracker compatibility checks passed.
See [command, limits and proof](../docs/minutes-upload-plan.md).

**Preflight qualification complete:** [commands, identity contract and proof](../docs/minutes-preflight.md).
The installed binary is the tested candidate. The previous unit-only checkpoint
is retained as historical evidence.

**Confirmed upload and recovery delivered:** [commands, boundaries and proof](../docs/minutes-upload.md).
The actual Datatracker run passed 52 checks with three fictional mapper POSTs:
creation, revision and recovery after a post-commit response failure. Existing
URLs/document identity, old file bytes, actual uploader, scope and private
receipts were checked. Same-intent retries are blocked; reconciliation sends
GET only. Full Go/race/vet/build and CLI regressions passed. The local binary
is the tested candidate. No real meeting or shared instance was changed.

Optional future scope remains explicit: additional upload formats and shared/
replacement execution need separate qualification. No team policy, MCP numbering,
real archive migration or deployment is added to JJ's personal completion gates.

[Derivative selection contract](../docs/minutes-derivatives.md) ·
[Received snapshot contract](../docs/editor-snapshot-receive.md).
