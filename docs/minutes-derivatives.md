# Local Minutes derivatives

Mapper local TODO 003 · implemented December 30, 2026.

`dtmap minutes plan` can prepare PDF, GitHub-flavored Markdown, standalone
HTML with local assets, and UTF-8 plain text from one selected DOCX. It retains
the [source and target validation](minutes-plan.md) from local TODO 002.
Confirmed Markdown upload is a [separate command](minutes-upload.md). Conversion does not approve meeting notes,
resolve team policy, or establish publication permission.

## Prepare requested formats

```sh
./bin/dtmap minutes plan \
  --mcp-root /archive/MCP \
  --catalog /work/inventory/catalog.jsonl \
  --mapping /work/minutes-targets.jsonl \
  --source-name mcp-example \
  --minutes-format pdf \
  --minutes-format markdown \
  --minutes-format html \
  --minutes-format text \
  --publish-minutes-format markdown \
  --output-dir /work/new-minutes-plan
```

Paths and target identifiers above illustrate required inputs; none is a
default. Repeat `--minutes-format` for distinct values from `pdf`, `markdown`,
`html`, and `text`. Unknown values, duplicates, and a publication selection
outside the requested formats are refused before output creation. Omit all
format flags to keep the converter-free mapping-only workflow.

`--publish-minutes-format` records a proposed selection only. It may be omitted
during preparation, in which case the plan carries a selection blocker. It is
never defaulted, even for one derivative. A later uploader must require one
explicit reviewed selection and revalidate the source, mapping, evidence, and
derivative hashes; the current `minutes upload` command is refused entirely.

## Local tool dependencies

| Format | Executable found through PATH | Output |
|---|---|---|
| PDF | `libreoffice` | `derivatives/pdf/minutes.pdf` |
| Markdown | `pandoc` | `derivatives/markdown/minutes.md` and extracted `media/` |
| HTML | `pandoc` | `derivatives/html/minutes.html` and extracted `media/` |
| Text | `pandoc` | `derivatives/text/minutes.txt` |

The mapper does not install tools or download dependencies. Qualification used
Pandoc 3.1.11.1 from an isolated temporary binary and the installed LibreOffice
24.2.7.2 on Linux. The temporary Pandoc was removed after qualification; it was
not installed into JJ's normal PATH. PDF is available with the existing Writer
installation. Markdown/HTML/text require making a supported Pandoc installation
available on PATH. Other versions and operating systems were not qualified.

Pandoc receives explicit DOCX input, writer selection, no line wrapping,
`--sandbox`, and `--track-changes=all`. Markdown/HTML extract media into their
own local bundle. Plain text does not preserve embedded images. See
[Pandoc's option documentation](https://pandoc.org/MANUAL.html).

PDF uses LibreOffice's headless `writer_pdf_Export` filter and a unique
`-env:UserInstallation=file:///...` profile, following the
[LibreOffice command-line interface](https://help.libreoffice.org/latest/en-US/text/shared/guide/start_parameters.html).
It does not connect to or terminate an existing Writer session.

## Evidence and output contract

The result still prints exactly one stdout JSON object containing the paths
`plan_json`, `plan_markdown`, and `source_evidence`. Diagnostics stay on stderr.
The output directory must be new, outside the source tree, with an existing
parent. Files are mode 0600; all bundle directories are mode 0700 on Linux.

The source is copied into owned scratch space only after its hash and byte
count match the validated plan. Converters receive that copy. The original
archive is never used as a converter work directory. Scratch files, copied
DOCX, and private converter profiles are removed before successful return.
Failure to finalize the bundle removes only the newly reserved output directory.

Each requested format gets a `derivatives` entry in `minutes-plan.json`:

- `format` and `status` (`prepared` or `blocked`);
- `issue`, when blocked, such as `converter_missing`, `conversion_failed`,
  `conversion_timeout`, or `conversion_output_invalid`;
- converter executable name, resolved path, and first-line version when known;
- a `files` array binding every main file and extracted asset by bundle-relative
  path, size, and SHA-256.

A missing or failed converter never substitutes another format. Partial output
for that format is removed. Other formats can still prepare successfully.
The plan retains all blockers and is always ineligible for upload.
`conversion_implemented` is true for an invocation requesting derivatives,
including a blocked attempt; it remains false for mapping-only invocations.
It is not a claim that every requested artifact converted successfully.

Exit 0 means the review bundle was written, **including when converters are
missing or blocked**. Read each derivative's status and the plan's blockers.
Exit 2 means invalid inputs/options; exit 3 means output, changed-source-at-copy,
or bundle-finalization failure. No successful plan authorizes publication.

Version queries have a 10-second limit, each conversion a 90-second limit.
On Linux, timeout kills only the converter's owned process group. Other
platforms bound the direct child but were not qualified for descendant cleanup.
Converter logs are bounded and not echoed into reports because they may contain
source text. Individual output files and each format's aggregate are limited
to 64 MiB, with at most 1,000 files; symlinks/nonregular outputs are refused.

## Fidelity and review boundaries

External object/media relationships, embedded objects/macros, and malformed or
oversized relationship parts block conversion before launching a converter.
Normal hyperlinks remain clickable references and are not fetched by the
mapper. Pandoc's reader/writer sandbox is not an OS sandbox for arbitrary
converter executables; use local, trusted documents and tools.

Conversions are review copies, not a lossless archive or an official approved
record. Check tables, lists/checkboxes, pictures, comments, tracked changes,
headers/footers, links, pagination, and confidential content. Pandoc represents
revisions where supported; Writer's PDF presentation may differ. A plain-text
export necessarily loses rich formatting. Keep the original DOCX and its hash.

Sorting and fake-converter tests make planning deterministic for fixed inputs
and converter bytes. Real converters can emit timestamps, PDF identifiers,
layout differences, and version-dependent output. No byte-for-byte
repeatability is promised across real conversions; the plan binds the actual
files produced by that run.

## Reproduce verification

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o /work/dtmap ./cmd/dtmap
python3 scripts/check-minutes-derivatives.py \
  --binary /work/dtmap --pandoc /path/to/pandoc \
  --output /work/minutes-derivatives-proof.json
```

Use Go 1.26 or newer and locally available converter dependencies. The real
CLI proof uses fictional DOCX, Unicode, a table, hyperlink and image; PDF text
is verified with `pdftotext`. It checks converter failures and missing tools,
hashes, privacy, no source modification, no silent selection, and no upload.
Unit tests use deterministic converters and also verify an owned-process
timeout. Prior inventory and mapping-only CLI proofs remain separate.

[Real CLI results](evidence/minutes-derivatives-cli.json) ·
[Toolchain and source hashes](evidence/minutes-derivatives-verification.json).
No real MCP archive, account, server, official Minutes, or personal execution
or review by JJ was used or claimed.
