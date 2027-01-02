# 034 - Implement bounded one-peer PDF replacement

- [x] Inspect the native ordinary replacement, shared writer and storage
  paths at `7ef65eb38` and record the exact effects and limits.
- [x] Prepare a one-owner, one-peer decision with both-session authority,
  destination absence, exclusive writes, rollback and GET-only recovery.
- [x] Record JJ's separate-document requirement and add acceptance for
  independent later owner and peer revisions and retained copy provenance.
- [x] Obtain JJ's authorization for the bounded split and assign work to
  the native and mapper owners. Document limitations in each project's README.
- [x] Implement the mapper v4 paths with independently confirmed preview
  and submit, durable attempt protection, and joint GET-only reconciliation.
- [x] Qualify the compiled CLI against the exact native source, including
  committed-response loss, history, and later edit isolation in both directions.
- [x] Verify native v4 refuses byte-identical PDF replacement and preserves
  the shared document, both associations, history and bytes. Record this
  limitation in the root README.

[Decision and acceptance criteria](../docs/minutes-one-peer-replacement.md).
[Exact-source acceptance](../docs/coordination-26-09-status.md#todo-034-exact-native-one-peer-replacement-proof).
