# MCP context and reviewed target resolution

**Current status: proposal, not an implemented command or plan option.**
The current planner still requires explicit `--meeting` and `--session`.
A matching MCP reference does not replace those arguments, and context alone
is not checked against a reviewed target map.

## Verified baseline — December 23, 2026

A repeatable coordinating check passed 18 assertions with three anonymous
local target GETs, two actual manifests, the embedded MCP Name, and temporary
fictional offline plans. It found:

- Workslides supports optional `meeting_context` with `source_type: mcp` and
  a canonical `source_name`; the current mapper retains it unchanged.
- Both real MCP 503 presentation manifests currently omit this context.
- The source's canonical name is `mcp-503-cswg-workshop-status`. The checked
  existing target is group `cswg`, meeting `mcp-503-cswg-workshop-status`,
  session `36233`.
- A fixture carrying a different MCP source name still produces a file/review
  eligible plan against that explicitly supplied target. This establishes
  missing source-to-target consistency checking, not a server validation claim.
- Source files, review state, and shared server records were unchanged.

Evidence is recorded at
`/home/jj/lab/26-09/reports/research/datatracker-mcp-context-target-check.md`.
The observed mapping example is not a claim that JJ approved a configuration.

## Proposed data boundary

Workslides emits only the portable source reference:

```json
{"meeting_context":{"source_type":"mcp","source_name":"mcp-503-cswg-workshop-status"}}
```

A separately reviewed mapper JSONL record can hold target identifiers:

```json
{"source_name":"mcp-503-cswg-workshop-status","target":{"base_url":"http://127.0.0.1:8000","group":"cswg","meeting":"mcp-503-cswg-workshop-status","session":"36233"}}
```

The origin field is proposed to bind target IDs to one installation. It is not
source metadata. This single example does not establish that a source name is
always the same as a meeting slug.

## Required implementation behavior

1. Match the exact canonical source identity. Do not use titles, dates, ordinal
   MCP numbers, fuzzy name matching, or a guessed hierarchy to choose a target.
2. Refuse missing/ambiguous mappings, duplicate JSON keys or source records,
   invalid targets, and conflicting explicit arguments. Do not create targets.
3. Bind generated plans to the mapping file's selected record and input digest;
   changed mapping/source inputs require fresh planning/review before mutation.
4. Preserve ordinary explicit-target planning for decks with no MCP association.
   Keep offline planning offline and online target validation clearly separate.
5. Verify instance origin, group, meeting, and session relationships through
   read-only target resources before relying on a mapped target for an upload.
   A local map is not evidence of target existence, permission, or publication.
6. Keep two decks from the same MCP as separate artifacts/documents/receipts.
   Context resolution must not merge or overwrite presentation identities.
7. Keep existing human-review and explicit-write boundaries. Do not edit real
   sources or regenerate manifests with changed review states as a side effect
   of inspecting a proposed map.

The already planned Minutes examples using `--mapping` remain unimplemented.
This proposal must not make those examples look like working commands. No new
Workslides field or Datatracker model has been established as necessary for the
portable-reference/resolution boundary.

Implementation tracking: [TODO 014](../TODO/014-mcp-context-target-resolution.md),
a bounded part of [TODO 002](../TODO/002-cli-contract-tests.md).
