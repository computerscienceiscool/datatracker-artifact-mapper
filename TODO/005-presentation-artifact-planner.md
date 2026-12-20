# TODO 005 - Map presentation artifacts and metadata to Datatracker

JJ clarified the project boundary on December 19: Workslides generates the
slides/artifacts/AI metadata; this mapper maps them to Datatracker.

- [x] Implement offline `dtmap plan` for explicit manifest, kind, artifact root,
  existing meeting/session, and output directory.
- [x] Verify artifact paths/hashes and retain optional/unknown metadata.
- [x] Map supported slide fields and show sidecar/deferred metadata clearly.
- [x] Block upload eligibility for unreviewed or unknown summary status.
- [x] Test validation, deterministic plans, output collisions, and no network.
- [x] Run separate plans for both actual MCP 503 decks without modifying inputs.
- [x] Present the plans for review before implementing publication adapters.
  JJ confirmed review and requested the uploader.

Existing TODOs 001-004 remain separate; this task does not convert the MCP
archive, change Workslides, create Datatracker records, or publish materials.


Implemented in `cmd/dtmap` and `internal/planner`. Thirteen top-level tests
(seventy-two cases including subtests) passed; vet and build passed. Both real
MCP 503 decks produced separate offline JSON/Markdown plans and retained their
unreviewed summary status. Target existence is not claimed by offline planning.
JJ confirmed plan review. The subsequent proposal uploader is tracked in
TODO 006; this completion does not approve either real AI summary or claim JJ
performed a CLI rerun.
