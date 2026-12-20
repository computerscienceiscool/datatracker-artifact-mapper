# User guide

## Current presentation-artifact planner

Workslides generates slides, artifacts, and AI metadata. This mapper consumes
those outputs and maps them to Datatracker, including slides. Build with
`make build`, then run:

```sh
./bin/dtmap plan --manifest /path/to/presentation.json --kind slides \
  --meeting mcp-503-cswg-workshop-status --session 36233 \
  --output-dir /tmp/new-presentation-plan
```

Planning writes JSON and Markdown review plans and makes no network request.
After review, the separate `dtmap upload` command can submit a pending slide
proposal with explicit confirmation and a private authenticated cookie jar. The output directory must be new and outside
the input directory. Full input metadata remains in the report; the slide form
mapping contains only supported title/file/target information. Unreviewed AI
summaries remain blockers. See [the README](../README.md) for the complete
implemented CLI, file formats, flags, status meanings, and exit codes.
The uploader verifies the pending proposal and staged bytes; it does not approve
or publish slides, update abstracts, or implement the future Minutes adapter.

## Safe boundary

Give `dtmap` an explicit MCP root. It reads the archive but never changes it.
Put catalogs, mappings, conversions, plans, and reports in another directory.

## Planned MCP minutes workflow — not implemented yet

1. Build an inventory catalog from the MCP archive.
2. Review source evidence such as title, session date/time, and participants.
3. Supply a target mapping from each canonical `source_name` to an existing
   CSWG group, meeting, and session.
4. Choose one or more requested Minutes derivatives.
5. Review the generated plan before any upload capability is enabled.

```sh
dtmap minutes plan \
  --mcp-root /archive/MCP \
  --catalog /work/mcp-catalog.jsonl \
  --mapping /work/mcp-targets.jsonl \
  --minutes-format markdown \
  --minutes-format pdf \
  --output-dir /work/meeting-plan
```

The planned formats are `pdf`, `markdown`, `html`, and `text`. A DOCX is
never edited. A converter failure blocks that artifact and is reported.

## What appears on the meeting page

There is one Minutes material for a session. Select one reviewed derivative
for any future publication. The meeting page shows a Minutes link; Markdown
opens as rendered HTML after following that link. Other local derivatives are
not separate meeting-page formats.

## Collaborative editing

Markdown can be imported into a generic collaboration editor, edited by people,
and snapshotted after review. Publish the immutable snapshot, not a mutable
live document. MCP identity and target mapping remain mapper data, never
collaboration-editor metadata.
