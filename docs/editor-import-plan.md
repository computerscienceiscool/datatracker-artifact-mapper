# Offline editor-import plans

Mapper local TODO 015, slice A · implemented December 30, 2026.

`dtmap editor plan` checks one saved Minutes bundle and prepares an exact
generic Grid Editor create request for later review. It makes no HTTP/DNS
request, reads no account credentials and runs no converter or browser.
[Confirmed import and association storage](editor-import.md) are now implemented
separately. [Read-only snapshot intake](editor-snapshot-receive.md) is also implemented.

## Command

```sh
./bin/dtmap editor plan \
  --minutes-plan /work/prepared-minutes/minutes-plan.json \
  --editor-url "$GRID_EDITOR_URL" \
  --title 'Meeting notes for editing' \
  --output-dir /work/new-editor-plan
```

Set `GRID_EDITOR_URL` to the actual intended local editor origin before using
this example. The command requires `--editor-url` explicitly; it does not read
that environment variable itself or choose a default port. Only loopback
HTTP(S) origins using localhost, 127.0.0.1 or ::1 are supported. No path, query,
fragment, embedded credentials, empty port or non-loopback host is allowed.
Accepted host case and decimal ports are normalized without DNS lookup.

The Minutes-plan path, origin, title and new output directory are required.
Titles must be valid UTF-8 with 1–160 characters, no surrounding whitespace
and no controls. The only configurable generic metadata in this slice is the
title; description, tags and collections stay empty.

## Input validation

The reusable `minutes.ReadPrepared` loader reads bounded, strict schema-1 JSON,
rejecting unknown and duplicate keys. It reuses the existing Minutes builder to
check the selected DOCX against catalog evidence and the supplied target map.
The complete catalog/map hashes, source fields, sidecar bytes/hash, target and
inventory warnings must still match. The original Minutes upload flags stay
false; source hashes are evidence bindings, not proof of authorship or review.

Prepared derivative declarations must have supported unique formats, consistent
status and converter evidence. All declared files in prepared derivatives are
checked for their recorded size and SHA-256, with the existing 64 MiB per-format
limit. Traversal, child symlinks, duplicate file paths and a missing main file
are refused. The planner does not require converter executables to be installed
and does not rerun them. It does not prove conversion fidelity or discover every
unlisted file in the bundle.

Exactly one prepared Markdown derivative must exist. Its unchanged bytes must
be nonempty UTF-8 and at most 512 KiB. A missing/blocked Markdown artifact never
falls back to another format. The selected Markdown is retained in memory for
request construction, so a second file read cannot silently change the payload.

## Markdown and asset limits

The parser is pinned to
[Goldmark v1.8.7](https://github.com/yuin/goldmark/releases/tag/v1.8.7), using its
GFM AST without rendering, fetching URLs or reading referenced files.
Inline/reference images, unresolved relative/file links and raw HTML become
explicit content issues. All image references, including remote images, are
blocked in this initial text-only slice. Extracted files in the Markdown
derivative manifest are separately flagged because no media upload is provided.

Absolute HTTP(S) links without embedded credentials, mailto links and local
heading fragments are retained. Protocol-relative URLs and other schemes are
not treated as portable. Raw HTML is conservatively flagged even when it does
not contain an image. Fenced and inline code examples are not interpreted as
images or HTML. The source Markdown is never rewritten to clear a blocker.
This check is not a browser-rendering, confidentiality or fidelity review.

## Output and review flags

The new output directory must be outside both the MCP archive and the prepared
Minutes bundle, with an existing parent. The CLI returns one stdout JSON object
with `plan_json`, `plan_markdown` and `request_json`. Diagnostics go to stderr.
The directory is 0700 and each of these three files is 0600 on the qualified
Linux host:

| File | Contents |
|---|---|
| `editor-plan.json` | Source/Minutes/catalog/map/evidence bindings, private target context, editor origin, content issues, blockers, exact request hash/size and opaque retry key. |
| `editor-plan.md` | Readable intended operation, hashes, target context, readiness and review issues. |
| `editor-request.json` | Exact generic create body: title, Markdown format, unchanged content and empty generic metadata. |

The proposed endpoint is `POST /api/documents`, but no request is sent.
MCP identity, source paths, target IDs and the retry key are not added to the
generic body. These remain private mapper context. The Markdown itself is
copied as supplied and may contain private names, links or meeting text.

`inputs_ready_for_editor_import` means this slice's mechanical checks found no
content/asset issue. It does not mean someone reviewed the plan.
`eligible_for_editor_import`, `eligible_for_upload` and
`editor_verified_online` remain false. New plans record
`editor_import_implemented: true`, which describes available capability rather
than a request or human approval. Every plan retains the human review/confirmation
blocker. Content issues add another blocker; source review flags remain visible.
Old slice-A plans retain their historical false capability flag and missing-importer
blocker; the confirmed importer recognizes that exact older profile without
rewriting its intent or retry key.

Each newly generated plan gets a random opaque `idempotency_key`, saved with
the exact request hash. Reuse that saved plan for a later confirmed import;
generating another plan creates a different import intent. No stable repeat
bytes are promised across newly generated intents. Fixed-key unit fixtures
verify deterministic serialization. The key protects future retries and is
not an authorization capability.

Exit 0 means the bundle was written, **including when content issues block
readiness**. Inspect `issues`, `blockers` and readiness fields. Exit 2 means
invalid/stale inputs or options; exit 3 means output/finalization failure.
Existing output is never overwritten. Each file is finalized atomically; wait
for CLI success before consuming the bundle. Failure removes only the new
owned output directory. Inputs are not modified.

## Verification

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o /work/dtmap ./cmd/dtmap
python3 scripts/check-editor-plan.py \
  --binary /work/dtmap --output /work/editor-plan-proof.json
```

Use Go 1.26 or newer. The CLI checker creates fictional DOCX/catalog/map inputs
through the actual inventory and Minutes commands, then supplies clearly
fictional prepared Markdown evidence. It does not qualify a converter or import
a real meeting. A local HTTP observer must receive zero requests, an unavailable
origin must still plan successfully, and PATH contains no converter/browser.
The checks cover exact content, private context, retry intent, bounds, stale
inputs, Markdown issues, no overwrite and preservation of the source files.

[Current 57-check regression](evidence/editor-import-plan-regression.json) ·
[Current source/check record](evidence/editor-import-verification.json) ·
[Completed local TODO 015](../TODO/015-editor-import-and-reviewed-snapshot.md).
The [original slice-A proof](evidence/editor-plan-cli.json) and
[source hashes](evidence/editor-plan-verification.json) remain historical evidence
for `3e8dabf`, when import was not yet implemented.

The checks were run by the assistant with disposable fictional inputs. They do
not claim personal execution, review or understanding by JJ. No shared editor,
Datatracker service, account, document, official Minutes or publication changed.
