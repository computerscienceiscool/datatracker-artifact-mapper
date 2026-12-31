# Receive a selected immutable snapshot

Mapper local TODO 015, slice C · implemented December 30, 2026.

The receiver downloads one explicitly chosen frozen snapshot as exact Markdown
and saves its provenance privately. It does not choose the latest live text,
create a snapshot, change the editor or publish Minutes to Datatracker.

## Command

After people edit and freeze a document using Grid Editor's existing UI or
snapshot command, select its snapshot ID explicitly:

```sh
./bin/dtmap editor receive \
  --association /work/editor-plan/editor-association.json \
  --snapshot SNAPSHOT_ID \
  --output-dir /work/new-received-snapshot
```

Use the actual returned snapshot ID, not the document ID, a URL or a word such
as “latest.” The command requires a verified [import association](editor-import.md),
the selected ID and a new output directory. It uses the association's saved
loopback editor origin; there is no alternate-server flag or URL redirect.

No additional confirmation flag is needed for this GET-only operation. Choosing
a snapshot does not prove that the team approved it or that JJ reviewed it.
Labels and timestamps are retained as editor-provided evidence only.

## Validation and requests

Before contacting the editor, the receiver checks the private association
against its verified import checkpoint and saved plan. Source DOCX, catalog,
map, private evidence, original Markdown and exact import request must still
match their bindings. Keep those original inputs available and unchanged;
editing the live editor document is separate from changing those files.

The association is derived using the same code as import finalization rather
than a second definition of the source-to-document mapping. A mismatching or
unverified association is refused before a GET. Existing source review flags
remain source evidence rather than automatic approval.

The receiver makes only these requests to the saved origin:

```text
GET /api/snapshots/{selected_id}
GET /api/snapshots/{selected_id}/export?format=markdown
```

Metadata must name the exact selected snapshot and associated document. The
declared size must be positive and at most 4 MiB; its content hash must be a
lowercase SHA-256. The response also needs the expected label, RFC 3339 timestamp
and bounded opaque text/replica CID values. CID identifiers are preserved as
evidence; the adapter does not interpret their protocol semantics.

The Markdown must be nonempty UTF-8 with exactly the declared byte count and
SHA-256. No content is reformatted, rendered, normalized or taken from the live
document as a fallback. Snapshot metadata is bounded to 64 KiB and uses strict
JSON decoding; unknown fields, duplicate keys and malformed data are refused.

The existing bounded loopback client disables proxies, cookies, redirects and
DNS resolution of localhost. Each request has a 10-second limit. No browser
is launched, and no bearer capability or Datatracker credential is used. Only
the qualified local automation scope is supported here.

## Private output

The output directory must be new, its parent must exist, and it must be outside
the original MCP archive, prepared Minutes bundle and editor-plan directory.
Symlink aliases into those inputs are refused. Existing output is not overwritten
and is rejected before a GET. Linux qualification verified directory mode 0700
and file mode 0600.

| File | Contents |
|---|---|
| `received-snapshot.md` | Exact selected snapshot Markdown bytes. The filename is not a claim of human review. |
| `snapshot-metadata.json` | Exact successful metadata response, bound by SHA-256 in the receipt. |
| `snapshot-receipt.json` | Source/import/association/snapshot chain, private target context, content hashes, byte count and receipt time. |
| `snapshot-receipt.md` | Readable snapshot identity, evidence label/time, hashes and workflow limits. |

The receipt connects original DOCX → prepared Markdown → associated editor
document → selected snapshot → received bytes. The original association and
derivative remain unchanged. An edited snapshot can legitimately differ from
the initially imported Markdown; both hashes remain recorded.

`server_mutation_attempted`, `team_approval_verified` and `eligible_for_upload`
are all false. The received bundle contains Markdown and provenance, not image
hosting or automatically accepted official Minutes. The generic editor's text
export preserves source bytes; its HTML export wraps escaped source in `<pre>`.
This operation requests neither alternative.

Output files are finalized atomically; wait for CLI success before using the
bundle. Any validation, network, hash or write failure removes only the newly
reserved output directory. It leaves the source, import association and any
earlier received bundles intact. No failed intake writes back to the server.

## Results and exit codes

Success prints one stdout JSON object with `receipt_json`, `receipt_markdown`,
`markdown` and `metadata_json`. Diagnostics use stderr.

- Exit 0: the selected snapshot and private receipt were saved.
- Exit 2: invalid options, ID or local provenance.
- Exit 3: output reservation, finalization or result-output failure.
- Exit 4: failed metadata/export request or response validation.

A fresh output directory is required for another receipt, including another
copy of the same snapshot. Previously received bytes and receipts stay intact
while the live document continues to evolve.

## Verification

Full mapper Go/race/vet/build checks passed. Deterministic HTTP tests cover
wrong documents/IDs/hashes, invalid bytes and metadata, size limits, redirects,
timeouts, input aliases, existing output and preservation of original files.

The 51-check real-editor round trip uses qualified editor `e4acdc4` and its real
Node/Automerge initializer. It includes the earlier import crash/retry sequence,
real accepted Automerge edits before a fixture-created freeze, later live edits
and an editor restart. Three mapper receives used six GETs total; each retrieved
the same frozen content. The earlier receipt, association and original inputs
stayed unchanged. Fixture setup edits/freezes are distinct from the receiver,
which performed no server mutations. Prepared Markdown was a fictional,
converter-independent input; conversion has separate local TODO 003 evidence.

The first extended proof stopped during fixture setup: its simulated edit used
`*` where this API requires an empty broadcast recipient. The fixture alone was
corrected. No snapshot had been frozen or received in that attempt. The corrected
run passed all 51 checks; the receiver's product behavior was unchanged.

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o /work/dtmap ./cmd/dtmap
python3 scripts/check-editor-import.py \
  --binary /work/dtmap \
  --editor-root /path/to/grid-examples/ex3.5-grid-editor-dtls \
  --go /path/to/go/bin/go \
  --with-snapshot-intake --output /work/editor-roundtrip-proof.json
```

[51-check real-editor proof](evidence/editor-receive-cli.json) ·
[Current offline regression](evidence/editor-receive-plan-regression.json) ·
[Toolchain, source hashes and setup correction](evidence/editor-receive-verification.json).
The assistant ran fictional tests in private runtimes. No actual MCP archive,
account, shared service, Datatracker material, team decision or publication changed.
