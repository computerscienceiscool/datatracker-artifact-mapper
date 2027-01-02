# TODO 024 – Initial PDF Minutes adapter

JJ assigned MAP-06 after the native proof in TODO 022 and the current-fork
rerun in TODO 023. Use the existing Linux loopback Minutes adapter and
private receipts. Limit PDF writes to creation at revision `00` in one
existing session that has no Minutes.

Decision: a PDF must come from the existing hash-bound preparation bundle.
The review command requires explicit `--publish-minutes-format pdf` and
must agree with any format selection recorded by preparation. Reuse the
4 MiB submission limit and require a PDF signature. Native Datatracker
validates the file. A signature check alone does not validate PDF semantics.
Use the existing schema and bind format through the upload plan, preflight
binding and attempt record. The Markdown path and received editor snapshots
retain their current behavior. Each retained plan directory has one guarded
attempt. Cross-client races remain a server limitation.

- [x] Extend plan, preflight, confirmed POST, and GET-only reconciliation.
- [x] Exercise unchanged Markdown, stale artifacts, occupied sessions,
  concurrent repeated submissions and lost responses.
- [x] Qualify the compiled adapter on the pinned disposable Datatracker.
- [x] Record the proof and update the capability matrix.

MAP-07–10 remain deferred. The
[coordination report](../docs/coordination-26-09-status.md) records
qualification and delivery.
