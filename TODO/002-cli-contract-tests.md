# TODO 002 - Validate MCP-to-target mappings and generate offline Minutes plans

**Status:** Complete for one-source, mapping-only offline plans, December 30, 2026.

- [x] Resolve one canonical source name to one caller-supplied existing-target
  reference; existence/reviewer identity is not established by offline parsing.
- [x] Reject missing, ambiguous, or unresolved target mappings.
- [x] Retain participant/source metadata as sidecar report context only.
- [x] Keep stdout machine-readable, diagnostics on stderr, and outputs atomic.

The bounded presentation-context resolver is tracked in
[TODO 014](014-mcp-context-target-resolution.md). Its presentation scope is complete and remains distinct from the Minutes
implementation recorded below.

Implemented `dtmap minutes plan` with explicit `--source-name`, inventory,
Minutes map, root, and new output directory. Re-extracted source evidence must
match the catalog; no target is guessed from dates/titles. Participant evidence
stays in the private source sidecar, not Datatracker person/author fields.

Existing targets are caller-supplied intent, not an online verification claim.
Every plan remains ineligible for upload and explicitly records missing
conversion, Minutes upload, and online target verification. Those limits do not
reopen this mapping-only task. Derivatives remain local TODO 003.

Full Go tests, race, vet, and build passed, along with 35 real CLI checks using
fictional sources/targets. No actual archive, account, server, conversion,
publication, or personal test execution/review by JJ is claimed.

[Contract and reproduction](../docs/minutes-plan.md) ·
[CLI proof](../docs/evidence/minutes-plan-cli.json).
