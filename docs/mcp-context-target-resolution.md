# MCP context and reviewed target resolution

**Implemented:** presentation planning accepts `--target-map`, and
`target-check` verifies existing session/meeting/group relationships with
anonymous GET requests. Ordinary explicit-target planning is preserved.

```sh
./bin/dtmap plan --manifest /path/to/presentation.json --kind slides \
  --target-map /work/mcp-targets.jsonl --output-dir /work/new-deck-plan
./bin/dtmap target-check --plan /work/new-deck-plan/submission-plan.json
```

Mapped planning requires the portable MCP context in the source manifest and
one exact record in the supplied JSONL file. It makes no network requests and
leaves `verified_online` false. It does not infer context for a real deck that
omits it. The later real-source updates now provide it in both local MCP 503
decks: Datatracker source commit `4b32f99` and trip-report commit `739b08a`.
The trip-report update is published on its author's fork as
[draft PR #1](https://github.com/ciwg/workshop-2026-12-03-ietf-trip-report-stevegt/pull/1),
not merged upstream. These source updates preserved existing summaries and
review states.

The generator support is now committed in
[Workslides `8d6f399`](https://github.com/computerscienceiscool/workslides/commit/8d6f399)
on `jj/reusable-slides-tool-direction`. A clean checkout passed 29 reproduction
checks, including exact temporary metadata refreshes of both real decks and
offline mapped planning. Workslides remains separate from the mapper.

## Earlier verified baseline — December 23, 2026

Before implementation, a repeatable coordinating check passed 18 assertions with three anonymous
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

## Implemented data boundary

Workslides emits only the portable source reference:

```json
{"meeting_context":{"source_type":"mcp","source_name":"mcp-503-cswg-workshop-status"}}
```

A separately reviewed mapper JSONL record can hold target identifiers:

```json
{"source_name":"mcp-503-cswg-workshop-status","target":{"base_url":"http://127.0.0.1:8000","group":"cswg","meeting":"mcp-503-cswg-workshop-status","session":"36233"}}
```

The required origin field binds target IDs to one installation. It is not
source metadata. This single example does not establish that a source name is
always the same as a meeting slug.

## Resolution and revalidation behavior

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

The implemented presentation input has exactly `source_name` and `target`,
with required `base_url`, `group`, `meeting`, and positive string `session`
inside target. Unknown fields, duplicate JSON keys, and duplicate source rows
are refused. Files are bounded to 4 MiB, lines to 64 KiB. Nonselected records
must also be valid. Matching is case-sensitive and does not rewrite names.
The map origin must be loopback. Matching explicit meeting/session/origin
arguments are accepted; conflicting arguments are refused.

The plan's optional `target_map` records the absolute file path, whole-file
SHA-256, and selected record with canonical origin. Even a whitespace-only map
change requires a new plan. Existing plans without this field remain valid.
All mutation adapters already revalidate source plans; they now also revalidate
this mapping binding. Mapped writes additionally check the live owning group
through the common material preflight or the proposal uploader's preflight.

The target map is a caller-selected configuration input, not proof of who
reviewed it. Neither planning nor target-check grants permissions or approves
publication. Checks are preflight observations rather than an atomic lock on
configuration and server records; concurrent target moves can still race.

## Target-check contract

`target-check --plan PATH` requires an eligible unchanged source plan. It makes
three anonymous loopback GET list requests for exact session, meeting, and group
IDs. Each list must contain exactly one matching record and be complete. For
mapped plans the actual group must equal the mapped group. For explicit-target
plans it reports the actual owner without asserting an MCP mapping.

Success emits one JSON result and exits 0. Invalid plans, changed map/source,
missing or mismatching targets, permission errors, redirects, or incompatible
responses emit an error on stderr and exit 4 without result JSON. It does not
use saved credentials, change the plan, or install a persistent verification
gate. Each later mapped write repeats its own authenticated preflight.

## Verification

The full Go test suite, race checks, vet, and build passed. Resolver tests cover
exact names, missing/invalid context, malformed and duplicate records/keys,
explicit conflicts, unsupported origins, changed map content/bindings, and two
distinct decks sharing one session. Target tests cover actual group/meeting
checks, missing/ambiguous records, redirects/errors, and refusal before writes.
A mocked metadata-update test verifies both a successful mapped operation and
refusal after a mapping change or group move.

The real CLI proof passed 22 checks against existing local MCP 503 target records
using fictional source-context manifests. It verified separate deck identities,
offline flags, map hashes, target ownership, explicit conflicts, duplicate and
changed maps, and unchanged real manifests. Only plan/target-check commands
were invoked against real records; no shared record was created or changed.
Evidence is linked from personal TODOs 122 and 157 in the coordinating repo.

The already planned Minutes examples using `--mapping` remain unimplemented.
This feature implements presentation `--target-map`, not Minutes conversion or
upload. One MCP resolves to one authoritative target; recipient-group sharing
and discovery are separate mechanisms. No new Workslides schema field or
Datatracker model was required.

Completed presentation-resolver tracking: [TODO 014](../TODO/014-mcp-context-target-resolution.md),
a bounded part of [TODO 002](../TODO/002-cli-contract-tests.md).
