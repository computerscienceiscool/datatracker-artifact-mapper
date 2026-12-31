# TODO 014 — Resolve portable MCP context to a reviewed target

**Status:** Completed December 23, 2026. Presentation `--target-map` resolution
and anonymous `target-check` are implemented. Full Go tests/race/vet/build pass;
22 real CLI checks pass without shared-record or real-source changes.

- [x] Accept a reviewed source-to-target JSONL map for presentation planning,
  without requiring MCP context for ordinary explicit-target/non-MCP plans.
- [x] Match exactly one canonical `source_name`, with source type `mcp`.
  Reject missing, malformed, duplicate, ambiguous, or unresolved entries.
- [x] Keep instance origin/group/meeting/session in mapper configuration, outside
  Workslides' portable `meeting_context`. Do not derive IDs from titles/dates.
- [x] Bind resolved plans to mapping inputs and revalidate those inputs before
  later mutations; reject inconsistent explicit overrides and changed maps.
- [x] Verify the selected session's actual meeting/group through a distinct
  GET-only check before relying on mapped targets for upload. Offline mapping
  alone must not claim server existence or permissions were verified.
- [x] Test two separate decks sharing one MCP, absent/unknown context, bad maps,
  wrong origins/targets, conflicting explicit arguments, and changed inputs.
- [x] Preserve read-only source handling and review states; no target creation,
  automatic upload, AI invocation, or implicit MCP/summary approval.
- [x] Document the implemented command/format and record actual CLI proof before
  calling this complete.

[Implemented command contract](../docs/mcp-context-target-resolution.md).
This is the bounded presentation component, independent of the separately
completed inventory (local TODO 001) and mapping-only Minutes planner (local
TODO 002). Minutes derivatives and upload are not established by this
presentation milestone.
Personal coordination remains in TODOs 122 and 157 of `/home/jj/lab/26-09`.
