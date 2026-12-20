# Collab-editor requirements: scriptable document import and export

This is a requirements handoff for the collab-editor project. It describes
generic editor capabilities needed by any automated client. It does not
prescribe MCP, Datatracker, meeting, user, or any other client-specific data
model.

## Why this change is needed

The inspected editor has browser UI file import/export, but its file import
replaces the document currently open in that browser. It does not offer a
supported script/CLI/API operation that creates a new persistent editable
document from a file and returns its identity.

An automated client needs this generic lifecycle:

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

## Proposed commands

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
