# Read-only MCP DOCX inventory

Mapper local TODO 001 · implemented December 30, 2026

## Command

```sh
./bin/dtmap inventory \
  --mcp-root /archive/MCP \
  --output-dir /work/new-mcp-catalog
```

The paths above are illustrative explicit inputs, not configured defaults.
Build the CLI with the project's Go 1.26-or-newer toolchain. The input root and source paths must use valid UTF-8. The root
must exist; the output parent must exist and the output directory must be new
and outside the source tree after parent symlinks are resolved.

The command recursively reads regular `.docx` files, case-insensitively by
extension, only beneath that explicit root. It creates no meetings, sessions,
documents, people, or roles and performs no HTTP/DNS request. It does not use
saved login sessions, call an AI service, convert documents, or upload anything.

## Outputs and process contract

- `catalog.jsonl`: one schema-version-1 record per regular DOCX file, sorted by
  relative path. An empty archive produces an empty JSONL file.
- `inventory-report.md`: readable identity/review flags, skipped symlink or
  nonregular entries, and extraction limits.
- stdout: one JSON object with `catalog_jsonl`, `report_markdown`, `records`,
  `review_required`, and `skipped_entries`. It is a result summary, not a stream
  of the catalog records. Help and diagnostics go to stderr.

The directory is created with mode 0700 and files with mode 0600. Files are
individually finalized atomically; this is not a two-file transaction. Consumers
must wait for successful command completion. Failed output creation removes
only the newly reserved output directory; existing output directories are
refused and left unchanged. Outputs inside the archive, including through a
symlinked parent, are refused.

Catalogs can contain private names, dates, and source paths. Keep actual MCP
catalogs and archives outside committed implementation files. Checked-in
verification data uses fictional documents only.

| Exit | Meaning |
|---:|---|
| 0 | Catalog/report written. Individual records may still require review. |
| 2 | Invalid invocation, missing/unreadable root, oversized source, or a detected source change; no output bundle created. |
| 3 | Output refused, could not be finalized, or result could not be emitted. A stdout failure can occur after the files are already finalized. |

## Record fields

| Field | Meaning |
|---|---|
| `schema_version` | Integer `1`. |
| `source_name` | Exact supported embedded `Name:` identity, or filename stem when no nonempty Name evidence exists. Empty when unresolved. |
| `source_name_origin` | `embedded-name`, `filename-stem`, or `unresolved`. |
| `source_path` | Absolute source path under the resolved root. |
| `relative_path`, `filename` | Root-relative path with `/` separators, and the original basename. |
| `sha256`, `bytes` | Hash and length of the original DOCX bytes, not a conversion. |
| `name_evidence` | Literal embedded Name values with labels and one-based paragraph positions. |
| `title_evidence` | Explicit Title values or text using Word's `Title` paragraph style. |
| `date_time_evidence` | Source date/time strings; no parsed date, timezone, or meeting schedule is invented. |
| `participant_evidence` | Source-provided participant/role text; not resolved people, attendance, or verified identity. |
| `warnings`, `review_required` | Reasons for review and whether any are present. These are not publication permission or upload eligibility. |

Each evidence item contains `value`, `label`, and `paragraph`. Formatting runs
and hyperlink text within a paragraph are joined; explicit tabs and line breaks
are preserved. Source values are trimmed at their outside boundary, not
slugified or rewritten into target identifiers.

## Supported extraction and ambiguity

The bounded parser reads `word/document.xml` using Go's ZIP/XML libraries. It
accepts the transitional and strict WordprocessingML namespaces and validates
the document/body shape. There are no new third-party dependencies.

Supported case-insensitive labels are:

- identity/title: `Name`, `Title`;
- dates/times: `Date`, `Dates`, `Time`, `When`, `Meeting date`, `Start time`,
  `End time`;
- people/roles: `Participants`, `Attendees`, `Present`, `Chair`, `Chairs`,
  `Scribe`, `Recorder`, `Facilitator`.

These are literal label-based candidates, not semantic verification that a
paragraph describes the meeting. Review source positions when a document
contains examples or quoted metadata.

A label and its value must be in the same paragraph, separated by a colon.
Metadata in a table works when that paragraph itself contains the label/value.
Separate table cells/paragraphs are not guessed into pairs. Unlabeled headings,
headers/footers, images, comments, ZIP properties, and earlier editor history
are not interpreted as meeting metadata. Unsupported layouts remain missing
evidence and require review.

Repeated identical Name values are retained as evidence but select one name.
Conflicting Name values leave `source_name` empty. Invalid embedded identities
are not silently replaced with the filename. Filename fallback is flagged for
review; an explicit embedded name differing from the filename is also flagged.
Identities use the existing mapper context constraints: nonempty UTF-8, at most
1024 bytes, no control characters or outside whitespace, and no `.docx` suffix.

Duplicate source names across files remain separate records and all duplicates
are flagged. The catalog does not choose a winning file or create a reviewed
target mapping. Distinct title values and repeated differently valued date/time
labels are flagged. Separate Date and Time fields are complementary evidence,
not a conflict. Several date values can be legitimate; a flag requests review
rather than declaring them wrong.

Missing title/date/participant evidence is flagged. Tracked changes are flagged;
the parser does not approve or reconcile them. Invalid ZIP/XML or duplicate
main-document parts retain file/hash evidence, leave the identity unresolved,
and flag extraction failure rather than guessing from partial content.

Sources are limited to 64 MiB each; the main XML part is limited to 16 MiB.
Uncompressed XML bounds are checked before/while reading. Unreadable or
oversized sources and detected size/mtime/file-identity changes fail the scan
before output creation. This is not a filesystem snapshot or lock against
concurrent archive changes. Child symlinks and nonregular files are skipped
and listed; they are not followed into other archives.

## Verification and reproduction

With the matching installed Go 1.26.9 toolchain:

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o bin/dtmap ./cmd/dtmap
python3 scripts/check-inventory.py --binary ./bin/dtmap
```

The Go suite, race check, vet, and build passed. The real CLI proof passed
27 checks, including deterministic repeated JSONL, source preservation,
participant evidence, conflicting identities, corrupt DOCX handling, private
permissions, source/output separation, symlink refusal, help, and failure exit
contracts. [Saved CLI results](evidence/inventory-cli.json) and
[Go-check results with candidate source hashes](evidence/inventory-verification.json).

The first baseline invocation inherited Go 1.24's GOROOT while invoking the
Go 1.26 binary and failed before tests. Selecting the matching GOROOT/PATH
resolved the environment issue; the unchanged baseline then passed. No module
version or dependencies were changed to make this work.

Tests use only disposable fictional documents. No actual MCP archive,
Datatracker instance, saved cookies, or account was used. The proof script
removes its own temporary directory. Assistant test execution is not JJ's
personal review or execution.

## Remaining work

This completes the bounded DOCX inventory task. Mapper TODOs 002–004 remain
separate: reviewed Minutes target mapping/planning, derivatives, and the generic
editor handoff. The proposed `dtmap minutes plan/upload` commands are still
unimplemented. Inventory does not begin a mass migration or select an approval
or publication policy.
