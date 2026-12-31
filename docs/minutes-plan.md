# Offline Minutes target planning

Mapper local TODO 002 · implemented December 30, 2026.

This page describes the converter-free invocation below. Local TODO 003 adds
[optional requested derivatives](minutes-derivatives.md) to this same command;
its flags and output entries do not change the mapping validation rules.

## Current command — one selected MCP, mapping only

```sh
./bin/dtmap minutes plan \
  --mcp-root /archive/MCP \
  --catalog /work/inventory/catalog.jsonl \
  --mapping /work/reviewed-minutes-targets.jsonl \
  --source-name mcp-example \
  --output-dir /work/new-minutes-plan
```

These paths and identifiers illustrate the interface; they are not defaults or
claims that an example session exists. The root, catalog, map, exact source
name, and new output directory are all required. The planner operates on one
source, not a batch selected from filenames, dates, or titles.

This command does not contact Datatracker, use saved cookies, create records,
convert DOCX, call an editor or AI service, or upload Minutes. It is separate
from the existing slide-oriented `dtmap plan` command.

## Minutes map profile

Each nonblank JSONL row has exactly `source_name`, `target`, and
`material_kind`. All target fields are required:

```json
{"source_name":"mcp-example","target":{"base_url":"http://127.0.0.1:8000","group":"cswg","meeting":"mcp-example","session":"123"},"material_kind":"minutes"}
```

Supply a map reviewed by the appropriate people against actual existing
targets. Parsing the file does not verify who reviewed it or that its target
exists. The plan records `target_verified_online: false`.

The initial profile requires `material_kind: minutes` on every row. It rejects
a slide map or an omitted material kind instead of silently changing intent.
The presentation resolver's separate two-field map format is unchanged.

Source names match exactly and case-sensitively. Duplicate source rows, missing
matches, unknown fields, duplicate JSON keys, invalid/empty identifiers, or
unresolved session placeholders are rejected. Session IDs must be positive
canonical decimal strings. Group and meeting identifiers follow the existing
mapper's bounded lowercase slug rules.

Origins must be explicitly supplied loopback HTTP(S) origins; credentials,
paths beyond `/`, queries, fragments, non-loopback hosts, and invalid ports
are refused. Validation uses the same helper as the existing presentation
resolver. No DNS or existence lookup occurs. Invalid unselected map rows are
also rejected rather than ignored.

## Catalog and source validation

Use the schema-version-1 JSONL from [dtmap inventory](mcp-inventory.md).
Exactly one record must match the requested source name. Unresolved names,
duplicate paths, duplicate matching identities, invalid schemas/fields, and
paths inconsistent with the explicit source root are refused.

The selected DOCX is re-read through the inventory extractor. Its bytes,
hash, name origin, metadata evidence, and flags must match the selected catalog
record. Editing the catalog to clear warnings or replace participant evidence
does not change the source: a mismatching record is refused. Changed source
bytes require a regenerated catalog. Selected paths may not traverse child
symlinks or escape the archive.

Other catalog records receive structural validation, but their DOCX files are
not re-read. This does not establish freshness or completeness of the whole
archive, discover newly added files, or detect files omitted from a catalog.
Regenerate inventory when the archive changes. This is not an archive lock or
atomic filesystem snapshot.

Catalog input is bounded to 16 MiB with rows below the 1 MiB scanner limit.
Mapping input is bounded to 4 MiB with rows below the 64 KiB scanner limit.
Inputs and paths must be valid UTF-8 and existing regular files. A detected
input-file change during reading is refused. Evidence is never silently
truncated to fit a limit.

## Three-file private output bundle

| File | Contents |
|---|---|
| `minutes-plan.json` | Source identity/path/hash, whole-file catalog/map bindings, explicit target, implementation flags, blockers, and sidecar reference/hash. |
| `minutes-plan.md` | Readable source/target summary, warnings, missing capabilities, and review boundaries. |
| `source-evidence.json` | Original selected catalog record, including title/date/participant evidence, retained only as local context. |

No participant, attendance, author, or person-account fields are mapped to
Datatracker. Titles/dates/roles are not invented as upload fields. Only the
minimal source identity and file binding enter the machine plan; the evidence
sidecar stays separate and its exact bytes are hashed in the plan.

The output directory must be new, outside the archive, and have an existing
parent. It uses mode 0700; all three files use mode 0600. Existing output
directories and source-tree destinations, including symlinked aliases, are
refused. Each file is finalized atomically, not as a three-file transaction.
Wait for successful command exit; an output failure removes only that new
reserved directory. Treat real source evidence as private material, not a
file to commit with the implementation.

stdout is one JSON object with `plan_json`, `plan_markdown`, and
`source_evidence` paths. Help/diagnostics go to stderr. Exit 0 means a valid
mapping-only plan was written; 2 means invalid invocation/input/mapping; 3
means output could not be created/finalized or the result could not be emitted.
A stdout error can occur after finalized files exist. Invalid input creates
no output bundle.

## Preparation and publication boundaries

Preparation always keeps `eligible_for_upload` and `target_verified_online`
false. Without requested formats, `conversion_implemented` is also false.
Fresh records now report `upload_implemented: true` for the separate adapter;
that capability flag never authorizes or performs publication.

Without derivatives, blockers name missing derivatives, the required separate
upload plan, and the unverified target. With derivatives, review and explicit
format-selection blockers remain as applicable. These are software/content
boundaries, not new team-policy decisions assigned to JJ.

`--minutes-format` is implemented by the separate derivative milestone. The
[confirmed uploader](minutes-upload.md) verifies target/permissions, requires
one explicit selected Markdown artifact and preflight, and revalidates source,
catalog, map and sidecar bindings. It uses the real Minutes form rather than a
slide-upload route or generic database write.

## Verification

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o bin/dtmap ./cmd/dtmap
python3 scripts/check-minutes-plan.py --binary ./bin/dtmap
```

Using matching installed Go 1.26.9 settings, the full Go suite, race check,
vet, and build passed. Existing presentation mapping tests also passed after
sharing the target validator. The real CLI proof passed 35 checks against
fictional DOCX/catalog/map inputs, including private outputs, determinism,
evidence binding, refusal paths, and unchanged inputs. All fixture resources
were removed. [CLI evidence](evidence/minutes-plan-cli.json) and
[Go verification with tested-source hashes](evidence/minutes-plan-verification.json).

No real MCP archive or Datatracker was used. Tests were assistant-run; no JJ
execution/review, online target verification, conversion, publication, or wider
migration is inferred.

## Separate upload capability

Fresh preparation records now report `upload_implemented: true` because the
[separate confirmed adapter](minutes-upload.md) exists. Preparation still makes
no requests and keeps eligibility/online verification false. Its upload blocker
is `minutes_upload_requires_separate_plan`. Known historical preparation records
retain their older capability flags and remain subject to full revalidation.
