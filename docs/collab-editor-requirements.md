# Collab-editor requirements: scriptable document import and export

This is a requirements handoff for the collab-editor project. It describes
generic editor capabilities needed by any automated client. It does not
prescribe MCP, Datatracker, meeting, user, or any other client-specific data
model.

## Current status — December 30, 2026

Mapper local TODO 004's documentation checkpoint is complete. Read-only review
of Grid Editor at `e4acdc4f0e61736079089e79ba36e457ce8cfe05` confirms the
scriptable lifecycle below is implemented. The original claim that the editor
lacks scripted create/import is historical and no longer describes that
revision. This review did not run editor services, tests, or browser automation.

The mapper has local DOCX inventory, target planning and derivative preparation.
It now implements offline editor planning and separately confirmed loopback
import with private source-to-document associations, plus read-only intake of
an explicitly selected immutable editor snapshot. This later implementation is recorded under
local TODO 015, not claimed by the earlier documentation-only TODO 004.

Implementation is now tracked separately in
[mapper local TODO 015](../TODO/015-editor-import-and-reviewed-snapshot.md).
Its [offline import planner](editor-import-plan.md) is implemented and tested.
[Confirmed import and association receipts](editor-import.md) are implemented
and tested separately. [Read-only snapshot intake](editor-snapshot-receive.md)
now completes the bounded mapper round trip.

### Implemented editor interface

| Operation | Implemented interface | Important boundary |
|---|---|---|
| Import/create | `grid-editor document import` / `create`; `POST /api/documents` | UTF-8 `markdown` or `text`, nonempty, at most 512 KiB of content. DOCX, PDF and HTML input are not accepted. |
| Safe create retry | `--idempotency-key`; `Idempotency-Key` header | Same request returns the original document; conflicting reuse fails. The mapper persists and reuses its saved plan key. |
| Discovery | `document show` / `list`; `GET /api/documents` and `GET /api/documents/{id}` | Generic durable metadata and filters; source/target mappings remain outside the editor. |
| Open | `document open --id ... --browser`, or returned `editor_url` | Browser launch is explicit. Remote browser access uses the separate authorized browser-handoff contract. |
| Freeze reviewed state | `document snapshot create`; `POST /api/documents/{id}/snapshots` | An immutable review artifact, not publication or automatic acceptance of meeting minutes. Live editing can continue. |
| Discover snapshots | `document snapshot list`; `GET /api/documents/{id}/snapshots` and `GET /api/snapshots/{id}` | Record the chosen snapshot ID and its content hash; do not export an arbitrary latest live state. |
| Export | `document export --snapshot ... --format markdown\|text\|html --output ...` | Markdown and text return stored source bytes. HTML wraps escaped source in `<pre>`; it is not rendered Markdown. |
| Output discipline | `--json`, atomic file output, or content-only `--output -` | Content-only stdout cannot be combined with `--json`. |
| Authorization | Existing lifecycle session and capability checks | Loopback automation uses the editor's existing local-access rule. Remote operations require a participant-bound capability; the host owns user authorization. |

The CLI takes `--url` or `GRID_EDITOR_URL`; its standalone default is
`http://127.0.0.1:7025`. That default is not a statement about the configured
Datatracker helper's port. Use the actual service configuration. No service,
transport setting, port, credentials or integration pin changed in this review.

### Mapper responsibilities and remaining adapter work

The following describes the mapper ownership boundary. Offline planning,
confirmed loopback import, private associations and selected immutable
snapshot intake are implemented:

1. Select one prepared, reviewed Markdown derivative. Recheck its source,
   target mapping and output hashes before any call. Reject input over the
   editor's 512 KiB limit rather than truncate it.
2. Examine local Markdown asset references before import. The generic create
   request carries text and metadata, not image files. Extracted `media/`
   folders are not transferred automatically; record the unresolved asset
   handling explicitly instead of claiming a complete rendered import.
3. Keep source identity, source/derivative hashes, intended Datatracker target,
   opaque idempotency key, returned editor document ID/URL and later snapshot
   ID/hash in private mapper-owned evidence. Import provenance is implemented
   as `editor-association.json`; snapshot IDs/hashes stay in a separate private
   receipt alongside the received Markdown.
4. Send only generic content and metadata to the editor. Do not encode target
   IDs, approval state, private source paths or MCP mapping semantics in tags
   or descriptions. Source text remains source text; the boundary concerns
   application metadata and behavior.
5. Obtain explicit authorization for online import. A local `dtmap minutes
   plan` must stay local and must not create editor documents as a side effect.
   Never save bearer capabilities or browser-handoff values in a review plan,
   association file, URL log, or publication artifact.
6. After people review the live document, freeze and export an explicitly
   selected immutable snapshot. Verify exported bytes against that snapshot's
   hash, retaining the source-to-snapshot chain privately in the mapper.
7. A review snapshot does not imply team acceptance or authorize publication.
   Minutes upload still needs its own reviewed adapter and explicit format
   selection; the current mapper refuses `dtmap minutes upload` entirely.

The host's browser handoff and the lifecycle import API are separate concerns.
Existing Datatracker integration does not prove a mapper-to-editor pipeline,
change the generic editor's contract, or establish that every helper uses the
same editor revision and transport configuration.

### Evidence and qualification limits

The reviewed editor already contains lifecycle, CLI, HTTP authorization,
immutable export and retry tests. Relevant names and source hashes are listed
in [the read-only review record](evidence/editor-handoff-review.json). The
editor's final coordination entry records its earlier successful qualification;
this documentation review neither reruns those checks nor reopens completed
qualification as a new requirement for JJ.

Read locally:

- [Editor CLI implementation](../../grid-examples/ex3.5-grid-editor-dtls/cmd/grid-editor/document.go)
- [Lifecycle HTTP handlers](../../grid-examples/ex3.5-grid-editor-dtls/service/server.go)
- [Immutable snapshot implementation](../../grid-examples/ex3.5-grid-editor-dtls/service/app.go)
- [Lifecycle records and HTML export](../../grid-examples/ex3.5-grid-editor-dtls/service/document_lifecycle.go)
- [Browser handoff contract](../../grid-examples/ex3.5-grid-editor-dtls/docs/browser-handoff-api.md)
- [Editor qualification report — use the final dated entry](../../grid-examples/ex3.5-grid-editor-dtls/docs/coordination-169/editor-comparison-status.md)

Sibling-checkout links are local convenience links, not portable repository
paths. The review record binds their exact revision and file hashes. Earlier
report entries describe historical failures and are preserved in that repo.

## Original requirements baseline

The remainder preserves the original generic requirements for comparison. Its
command examples describe the editor interface, not `dtmap` commands. Route
examples and illustrative response values are not deployed endpoint settings.
The current implementation and limits above take precedence where the original
proposal was less precise, especially HTML export and authorization.

### Original problem statement — historical

At handoff time the inspected browser import replaced the document open in
that browser, and the requested scriptable new-document lifecycle had not yet
been delivered. That original absence has since been resolved in the reviewed
editor revision. The generic lifecycle requested was:

```text
Markdown file or stdin
  -> create a normal editable collab-editor document
  -> receive stable document ID and URL
  -> people edit the document in collab-editor
  -> create a reviewed immutable snapshot
  -> export exact snapshot Markdown by script
```

The imported document must be an ordinary collab-editor document, not a
special-purpose imported-file type.

## Original proposed commands — now implemented in the editor

```sh
grid-editor document import \
  --input ./notes.md \
  --title "Notes" \
  --json

some-generator | grid-editor document create \
  --title "Generated document" \
  --format markdown \
  --input - \
  --json

grid-editor document open --id DOCUMENT_ID --browser

grid-editor document snapshot create \
  --id DOCUMENT_ID \
  --label "Ready for review" \
  --json

grid-editor document export \
  --snapshot SNAPSHOT_ID_OR_URL \
  --format markdown \
  --output ./reviewed.md \
  --json
```

`import` accepts an existing local file. `.md` selects Markdown automatically;
`--format markdown|text` is required for stdin and extensionless files.

Generic create/import options are:

```text
--title STRING
--input PATH|-
--format markdown|text
--description STRING
--tag STRING                 repeatable generic tag
--collection STRING          repeatable generic collection
--idempotency-key STRING     opaque retry protection
--open                       explicitly launch a browser after creation
--dry-run                    validate without mutation
```

The editor returns a server-allocated document ID, editor URL, byte count, and
content SHA-256. It preserves Markdown source bytes, initializes a valid
collaboration replica, and allows a new browser profile to open the document.

Snapshots are immutable. Markdown export returns exact snapshot bytes; text
and deterministic HTML exports are also supported. `--output -` writes only
content bytes to stdout and cannot be combined with `--json`.

This interface contains no importer-specific identifiers, source paths,
hashes, target IDs, meeting concepts, or publication destinations. Such data
belongs to the client that calls the generic editor.

## Required behavior in detail

### Import/create behavior

- `document import` reads one local UTF-8 file. It must not modify, rename, or
  delete that file.
- A `.md` suffix selects `markdown` automatically. An extensionless file and
  stdin require `--format markdown|text`.
- `document create` has the same behavior but is the preferred command for
  generated content or `--input -` pipelines.
- Markdown source bytes are preserved as the initial document text. The editor
  must not render-and-reparse Markdown, normalize links, or silently convert
  it to HTML.
- The service, not the caller, creates a URI-safe stable document ID.
- The service creates a valid collaborative replica compatible with the
  existing browser and Neovim embodiments.
- The returned document URL must open the document from a fresh browser
  profile. It cannot depend on a browser-local recent-document registry.
- `--open` is opt-in. Scripted imports never launch a browser by default.
- Supported generic metadata is limited to title, description, tags, and
  collections. It is optional and follows the editor's existing metadata
  limits.

### Idempotency

`--idempotency-key` maps to a generic `Idempotency-Key` request header.

- Repeating the same request with the same key returns the original document
  result and makes no second document.
- Reusing a key with different content or request fields fails with a conflict
  and never overwrites the first document.
- The key is opaque retry protection. It is not exposed as document metadata
  and has no domain meaning.
- Requests without an idempotency key create a new document each time.

### Snapshot and export behavior

- `document snapshot create` freezes the selected document state into an
  immutable snapshot with a stable snapshot ID/URL, title/label, time, byte
  count, and content SHA-256.
- Later edits to the live document must never alter an existing snapshot.
- `document export --snapshot` exports exactly that immutable snapshot, never
  the current mutable document.
- `markdown` export returns the exact snapshotted Markdown source bytes.
- `text` export returns exact text bytes. `html` export is a deterministic
  rendering of the snapshot.
- `--output PATH` writes atomically. `--output -` writes only the requested
  content bytes to stdout.
- `--output -` and `--json` are mutually exclusive. In JSON mode, stdout is
  one JSON object; diagnostics and progress stay on stderr.

### Read-only discovery

Provide generic discovery commands:

```sh
grid-editor document show --id DOCUMENT_ID --json
grid-editor document list --query "words" --tag TAG --collection NAME --json
grid-editor document snapshot list --id DOCUMENT_ID --json
```

`show` returns only generic metadata, document ID, and URL. `list` supports
`--include-archived` and bounded `--limit`. Discovery must use durable editor
state rather than browser-local state.

## Required HTTP/API surface

The command names may be implemented by a CLI client, but the editor must
provide equivalent documented programmatic operations:

```text
POST /api/documents
GET  /api/documents/{document_id}
GET  /api/documents
POST /api/documents/{document_id}/snapshots
GET  /api/documents/{document_id}/snapshots
GET  /api/snapshots/{snapshot_id}
GET  /api/snapshots/{snapshot_id}/export?format=markdown|text|html
```

The exact route spelling may follow the editor's existing route conventions,
but the operations, request validation, and response behavior must be stable
and documented.

Create request example:

```json
{
  "title": "A generic document",
  "format": "markdown",
  "content": "# Hello\n",
  "description": "",
  "tags": [],
  "collections": []
}
```

Create result example:

```json
{
  "document_id": "server-generated-id",
  "title": "A generic document",
  "format": "markdown",
  "bytes": 8,
  "content_sha256": "lowercase-sha256",
  "editor_url": "http://editor.example/?document=server-generated-id",
  "created": true
}
```

## Validation and authorization

- Reject empty content, invalid UTF-8, unsupported formats, oversized input,
  malformed JSON, unknown request fields, and duplicate conflicting
  idempotency keys.
- Create/import, metadata changes, and snapshots are mutations and require the
  editor's normal mutation authorization.
- Local loopback automation remains supported where the editor supports it.
- Remote automation uses the editor's short-lived capability/session model; do
  not add password flags or a permanent broad automation secret.
- Export and discovery enforce document access rules.
- Errors must not leak another document's contents, credentials, filesystem
  paths, or authorization values.

## Required acceptance tests

1. Import a `.md` file; verify the source file is unchanged.
2. Create Markdown from stdin and verify stdout JSON purity.
3. Reject empty, invalid UTF-8, oversized, and unsupported-format input.
4. Verify identical idempotent retry returns the same document; verify
   conflicting reuse cannot overwrite it.
5. Open an imported document in a fresh browser profile and a supported second
   embodiment.
6. Edit the imported document collaboratively, create a snapshot, then prove
   later edits do not alter the snapshot.
7. Verify exact Markdown export, deterministic HTML/text export, atomic file
   output, and content-only stdout export.
8. Verify local/remote authorization behavior and that unauthorized calls
   create no document or snapshot.
9. Keep existing browser UI import/export behavior covered by regression tests.
