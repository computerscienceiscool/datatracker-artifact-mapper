# TODO 015 - Import prepared Markdown into Grid Editor and receive a reviewed snapshot

**Status:** Complete for the bounded Markdown/local-editor round trip, December 30, 2026.

Slice A passed the full Go/race/vet/build checks and 57 real CLI assertions,
including zero observed HTTP requests. [Command, limits and proof](../docs/editor-import-plan.md).
Slice B passed full Go/race/vet/build checks and 33 real-editor CLI checks.
The importer was killed after acceptance, the disposable editor restarted, and
exact-key retry returned the same document. One fictional document was retained;
no snapshot was received by that import proof. [Import and recovery proof](../docs/editor-import.md).

Slice C passed full Go/race/vet/build checks and the extended 51-check real-editor
proof. Three receives used only six GETs and retained the selected frozen bytes
after later live edits and restart. [Snapshot intake and proof](../docs/editor-snapshot-receive.md).
The first extended run stopped in fixture setup on the wrong broadcast-recipient
value; the corrected fixture passed without receiver product changes.

**Owner repository:** `datatracker-artifact-mapper`. This is mapper local 015,
not a task number from Grid Editor or the central tracker.

## Outcome

Given one prepared Minutes bundle, make an offline editor-import plan, create
one ordinary editable Grid Editor document only after explicit confirmation,
keep its association privately in the mapper, and receive an explicitly chosen
immutable snapshot after people have reviewed it.

Use the existing generic lifecycle at editor revision `e4acdc4`. No change to
Grid Editor, Datatracker, transports, deployed services or identity providers is
needed for this bounded adapter. The first supported content is Markdown and
the first connection scope is an explicitly supplied loopback editor origin.
Remote automation and media hosting are deferred rather than implicit.

The existing `dtmap minutes plan` remains local and never creates an editor
document. Its `eligible_for_upload: false` and publication blockers remain
intact: importing a draft is a different operation from publishing Minutes.

## A. First implementation slice — offline import plan

- [x] Add the separate implemented editor-planning command, `dtmap editor plan`.
  Confirmed import and read-only snapshot intake are also implemented.
- [x] Require the prepared `minutes-plan.json`, an explicit editor origin,
  a generic document title and a new private output directory. No defaults
  derived from Datatracker's hostname, an editor example URL or MCP metadata.
- [x] Load strict, bounded JSON; reject unknown/duplicate fields as appropriate
  to the supported plan version, malformed paths and unsupported plan versions.
- [x] Revalidate the selected source through its catalog evidence, and rehash
  the catalog, target map and private evidence sidecar. Retain the exact target
  as mapper context; do not make a Datatracker request or infer target existence.
- [x] Require one prepared Markdown derivative and verify every file against
  the recorded size and SHA-256. Refuse a missing, changed or blocked derivative.
  Do not select PDF/HTML/text as a substitute or reconvert behind the user's back.
- [x] Check nonempty UTF-8 content and the editor's 512 KiB content limit.
  Fail with an actionable blocker rather than truncate or split a document.
- [x] Inspect local asset references. At minimum, any extracted media in the
  derivative manifest blocks this first text-only import. References in the
  Markdown must also be checked; absence of manifest assets alone does not prove
  the document has no unresolved local images. Keep source text unchanged and
  explain each unresolved reference. Do not claim that images were transferred.
- [x] Accept only a canonical explicit loopback HTTP(S) origin without embedded
  credentials, path, query or fragment. Reuse existing URL rules where suitable;
  do not reuse Datatracker cookies for an editor request.
- [x] Build the exact generic create payload: title, `format: markdown`, exact
  content and only explicitly supplied generic metadata. Never add source path,
  MCP/meeting/session IDs, approval status or publication destinations to it.
- [x] Generate one opaque idempotency key for the proposed import and persist
  it with the exact request binding before any online call. The same saved plan
  must yield the same request/key on retry; content changes require a new plan.
- [x] Write private JSON and a readable review report outside the source tree,
  showing source/Markdown hashes, target context, intended editor origin,
  generic title, content length, unresolved issues and proposed operation.
  Return machine-readable paths on stdout, diagnostics on stderr.
- [x] Give editor-import readiness its own field and blockers. Do not turn on
  Datatracker upload eligibility or treat parsing as proof of human review.
- [x] Prove this entire command makes zero HTTP requests and leaves inputs
  unchanged, including when the editor is unavailable.

**Slice A verified:** unchanged fictional prepared bundles yield private,
reviewable plans. Stale/oversized inputs and invalid origins are refused;
unresolved content/assets produce a visibly blocked review bundle with
`inputs_ready_for_editor_import: false`. No request or mutation occurs.
No running editor or converter is required for the unit/CLI planning fixtures.
The real CLI proof passed 57 checks; unit tests also cover source/output aliases,
asset tampering, schema/path checks and Markdown reference interpretation.

## B. Confirmed import and durable association

- [x] Add the distinct execution command, `dtmap editor import`, requiring
  the saved plan and explicit import confirmation. Revalidate all bound inputs
  and the exact payload before contacting the editor.
- [x] Implement a bounded HTTP client for the configured loopback origin and
  generic `POST /api/documents`. Deny cross-origin redirects; never forward
  Datatracker credentials or silently move to another server.
- [x] Durably checkpoint the attempt/key before POST. Preserve an uncertain
  outcome after a lost response. Retry only the exact saved payload and key;
  do not generate a fresh key and risk making a duplicate document.
- [x] Accept the documented 201 new-create or 200 identical-retry result.
  Validate document ID, origin-bound editor URL, byte count, format where
  available and content SHA-256 against the request. A malformed response or
  conflict must not become a successful association.
- [x] Save a private, atomic association/receipt with source identity and hash,
  prepared-plan and derivative hashes, intended Datatracker target, editor
  origin, returned document ID/URL, request binding and opaque idempotency key.
  Do not invent a persisted schema before implementing and testing it.
- [x] Keep bearer values and browser-handoff values out of plans, receipts,
  URLs and diagnostics. No broad credential or new authentication scheme is
  part of the initial loopback slice.
- [x] Never launch a browser automatically. If opening is later offered, keep
  it a separate explicit action using the configured editor access workflow.
- [x] Use fictional content against a disposable compatible Grid Editor for
  one real CLI proof after deterministic HTTP-fixture tests pass. Record the
  exact tested revision and leave shared services untouched.

**Slice B verified:** the real editor accepted one fictional document. The
importer was killed before receiving the response, then both the editor and
importing process restarted. The exact same request/key returned the original
document, with matching saved text and a recoverable private association.
All 33 CLI checks passed; known-success recovery made no additional request.
No Datatracker material, approval state or source file changed.

## C. Explicit immutable snapshot intake

People review/edit and freeze the document using the editor's existing UI or
`grid-editor document snapshot create`. This adapter does not infer review,
choose a newest live version or automatically freeze/publish a document.

- [x] Add the explicit snapshot-intake operation, `dtmap editor receive`,
  requiring the saved association, selected snapshot ID and new output directory.
- [x] GET that snapshot's metadata from the association's editor origin and
  require its `document_id` to match the associated document. Never follow a
  caller-supplied snapshot URL to an unrelated origin.
- [x] Export that exact snapshot as Markdown through the existing API. Verify
  nonempty UTF-8, bounded bytes, `content_sha256` and `bytes` against snapshot
  metadata before atomically committing output.
- [x] Save the Markdown and private provenance linking original source,
  imported derivative, associated document, chosen snapshot ID/hash and received
  content hash. Store editor label/time as editor evidence, not proof of team
  approval or personal review by JJ.
- [x] Retain the original derivative and association without overwriting them.
  Later live edits must not alter the received artifact or its recorded hash.
- [x] Keep snapshot intake read-only on the server. It must not approve meeting
  minutes, allocate an MCP number, publish a document or upload to Datatracker.
- [x] State HTML/text semantics accurately: editor text export preserves source
  bytes and HTML wraps escaped source in `<pre>`. Neither is needed as an
  alternative to the initial exact Markdown intake.

**Slice C verified:** the selected snapshot's exact Markdown and its
source/import/document provenance were saved privately. Later accepted live
edits and an editor restart left the frozen content and earlier receipt unchanged.
Existing/unsafe output and snapshot URLs were refused before any GET.

## Proposed implementation locations

- `cmd/dtmap/editor.go`: command parsing, explicit confirmation and JSON output.
- `internal/minutes/`: a reusable loader/revalidator for existing prepared bundles;
  do not create a second divergent definition of source validation.
- `internal/editor/`: offline plan, bounded client, attempt/association receipts
  and immutable snapshot intake. Keep its dependency on Minutes data one-way.
- `scripts/`: fictional real-CLI proof and its checked-in result.
- `docs/`: actual implemented interface, privacy/output contract and reproduction.

Slice A now uses `cmd/dtmap/editor.go`, `internal/minutes/prepared.go` and
`internal/editor/` for the offline planner, plus its CLI proof and docs.
Slice B adds the bounded HTTP client, strict saved-plan revalidation, Linux
advisory lock, attempt checkpoints and private association/result receipts in
`internal/editor/`. Slice C adds the read-only receiver with shared association
validation. The real editor proof uses a private source archive; no editor
product code is copied into this mapper.

## Required regression coverage

| Boundary | Evidence required |
|---|---|
| Offline behavior | No request on planning; no source/catalog/map/derivative changes. |
| Input integrity | Changed DOCX/evidence/map/Markdown/asset, malformed or duplicate-key JSON, unsafe paths and unknown schema refused. |
| Content | Exact UTF-8 Markdown, empty/oversized input and local-image cases; no silent fallback or rewriting. |
| Confirmation | Import without confirmation makes zero requests; parsing is not claimed as review. |
| Origin isolation | Invalid origins, redirect to another origin and unrelated snapshot URLs fail. |
| HTTP failure | Timeouts, 4xx/5xx, invalid JSON and mismatching response hashes remain explicit failures. |
| Retry | Lost response after accepted create, process restart and identical retry leave exactly one document. Changed reuse conflicts. |
| Private state | New 0700 directories/0600 files, refusal to overwrite, atomic writes and no leaked credentials. |
| Association | Exact source-to-document linkage remains outside the editor payload. |
| Snapshot | Wrong document/ID/hash/size refused; exact immutable export retained after later live edits. |
| Existing behavior | Existing inventory, mapping-only, derivative and presentation workflows keep their contracts. |

Run focused deterministic tests as slices land, then appropriate full mapper
checks and a fictional disposable CLI proof. Existing editor transport/browser
qualification is evidence to reuse, not a new personal checklist or a reason
to rerun two-host proofs for this adapter.

## Explicitly separate work

Minutes publication is now the separate [reviewed adapter](../docs/minutes-upload.md)
with one explicit `--publish-minutes-format` and its own confirmation/recovery. Remote editor authentication,
embedded asset hosting, Datatracker helper upgrades, team approval policy,
legacy bulk migration and release/deployment are outside this task.

All 28 bounded implementation substeps are verified. This closes the
Markdown/local-editor round trip, not a real archive import, Minutes uploader,
team adoption or release. Separate Minutes publication work stays visible in
[local TODO 016](016-reviewed-minutes-uploader.md).

[Current generic editor handoff](../docs/collab-editor-requirements.md) ·
[Prepared derivative contract](../docs/minutes-derivatives.md) ·
[Existing source/target validation](../docs/minutes-plan.md).
