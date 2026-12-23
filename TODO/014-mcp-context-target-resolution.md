# TODO 014 — Resolve portable MCP context to a reviewed target

**Status:** Open. A coordinating read-only check passed 18 assertions; no
presentation-context resolver or mapping-file option is implemented yet.

- [ ] Accept a reviewed source-to-target JSONL map for presentation planning,
  without requiring MCP context for ordinary explicit-target/non-MCP plans.
- [ ] Match exactly one canonical `source_name`, with source type `mcp`.
  Reject missing, malformed, duplicate, ambiguous, or unresolved entries.
- [ ] Keep instance origin/group/meeting/session in mapper configuration, outside
  Workslides' portable `meeting_context`. Do not derive IDs from titles/dates.
- [ ] Bind resolved plans to mapping inputs and revalidate those inputs before
  later mutations; reject inconsistent explicit overrides and changed maps.
- [ ] Verify the selected session's actual meeting/group through a distinct
  GET-only check before relying on mapped targets for upload. Offline mapping
  alone must not claim server existence or permissions were verified.
- [ ] Test two separate decks sharing one MCP, absent/unknown context, bad maps,
  wrong origins/targets, conflicting explicit arguments, and changed inputs.
- [ ] Preserve read-only source handling and review states; no target creation,
  automatic upload, AI invocation, or implicit MCP/summary approval.
- [ ] Document the implemented command/format and record actual CLI proof before
  calling this complete.

[Current findings and proposed contract](../docs/mcp-context-target-resolution.md).
This is the bounded presentation component of broader TODO 002. It does not
complete MCP inventory, Minutes derivatives, or the unimplemented Minutes CLI.
Personal coordination remains in TODOs 122 and 157 of `/home/jj/lab/26-09`.
