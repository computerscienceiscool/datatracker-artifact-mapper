# TODO 025 – Minutes formats and scope

JJ assigned the phased MAP-07/08 work. Qualify native effects on the pinned
Datatracker before exposing an operation. Reuse the existing plan,
authentication, explicit confirmation, attempt and reconciliation chain.

- [x] Qualify and implement same-document PDF revision with exact old and new bytes.
- [x] Qualify native TXT creation and same-format revision, then implement
  the single-session adapter path.
- [x] Verify native HTML/HTM source-to-stored transformations and record the
  interface needed to verify normalized output before enabling writes.
- [x] Qualify native shared revisions, replacements, and format transitions.
  Specify the reviewed identities and effects needed for any broader write.

Decision boundary: Linux and supported loopback targets only. Same-format
updates must preserve document and prior revision history and the one existing
session link. TXT must be a single prepared standalone UTF-8 file. Snapshot
intake stays Markdown. Reviewed historical plans stay unchanged. Shared,
replacement, cross-format and normalized writes require separate verified
contract decisions. Real archives and hosting are outside this task.
See the [coordination report](../docs/coordination-26-09-status.md) and
[broader write proposal](../docs/minutes-broader-write-contract.md).
