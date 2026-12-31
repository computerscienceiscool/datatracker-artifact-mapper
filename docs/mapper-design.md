# Datatracker artifact mapper design

## Scope

This project maps slides, generated artifacts, and metadata to an existing
Datatracker, and prepares immutable MCP meeting-note documents. MCP files are read-only input: the mapper must never rename,
modify, delete, or write inside an MCP root. The installed Datatracker source
is read-only reference material; this project never changes it.

`workslides` creates slides, artifacts, and AI-generated metadata from the
team's current presentation format. This mapper consumes those outputs and
owns their mapping to Datatracker, including slides. It is a separate project,
not a Workslides subcommand. No separate slide adapter project is required.

This boundary was clarified by JJ on December 19. It supersedes the earlier
minutes-only exclusion. Read-only source handling, explicit targets, review,
and separate opt-in publication still apply.

## Slides and generated artifacts

The first implemented milestone is offline `dtmap plan` for an explicit
`presentation.json`, artifact root, kind, existing meeting, and session.
It writes JSON and Markdown plans without contacting Datatracker. Slides map
file, title, and target to the installed slide-form contract. Summaries and
other metadata remain visible in the plan with their supported or deferred
mapping; they are not silently discarded or invented as upload-form fields.

Summary approval comes from the source manifest. Plans retain its status and
block eligibility unless it is exactly `human-approved`; planning does not
approve a summary.
The reviewed `dtmap upload` adapter now submits pending slide proposals through
the authenticated local form. It checks target identity and CSRF, verifies the
new pending proposal and file bytes, and records a private receipt. It does not
approve/publish a deck, update abstracts, or create an active revision.
MCP inventory is implemented as the separate offline `dtmap inventory`
command; [its contract and limits](mcp-inventory.md) distinguish evidence from
reviewed target mappings. Minutes preparation/conversion and the separate reviewed planning, preflight,
confirmed unshared-Markdown upload and GET-only recovery are implemented.
[Publication boundary and proof](minutes-upload.md).

## Mapper data

The mapper writes all generated data outside the MCP root:

```text
MCP DOCX archive -> generated catalog -> reviewed target mapping -> plan
```

The catalog contains facts extracted from an MCP: canonical `source_name`,
path, source SHA-256, filename, embedded title, date/time evidence, and
source-provided participant names/roles. Extracted values are evidence only;
the mapper must retain ambiguity and never invent values.

The reviewed mapping uses `source_name` as its only identity key:

```json
{
  "source_name": "mcp-502-example",
  "target": {
    "base_url": "http://127.0.0.1:8000",
    "group": "cswg",
    "meeting": "mcp-example",
    "session": "123"
  },
  "material_kind": "minutes"
}
```

Maps must identify existing target groups, meetings, and sessions; offline
parsing does not establish their existence. A missing, unresolved, or ambiguous
mapping blocks the plan. The mapper never creates groups,
meetings, sessions, people, or participant records.

## Implemented mapping-only Minutes planning

`dtmap minutes plan` requires an explicit root, catalog, Minutes map,
`--source-name`, and new output directory. It resolves one exact source/target
and revalidates source evidence, but does not verify the target online or
convert/upload material. The three private outputs keep source participant
context outside the target plan fields. [Current contract](minutes-plan.md).
The map above uses illustrative valid identifiers, not verified real targets.

## Implemented Minutes derivatives; future upload

MCPs are normally meeting notes and are mapped to `minutes`, not slides. The
archive uses DOCX; the target Minutes workflow accepts PDF, Markdown, HTML, or
text. The original DOCX remains immutable while derived files are written only
under the explicit output directory.

```sh
dtmap minutes plan \
  --mcp-root /archive/MCP \
  --catalog /work/mcp-catalog.jsonl \
  --mapping /work/mcp-targets.jsonl \
  --source-name mcp-example \
  --minutes-format pdf \
  --minutes-format markdown \
  --output-dir /work/dtmap-plan
```

The implemented `--minutes-format` interface is repeatable and accepts `pdf`, `markdown`, `html`, and
`text`. Each derivative records its path, converter, size, and SHA-256. A
missing/failed converter is a blocker; no format is silently substituted.

The target has one Minutes material per session. Uploading another format is a
new revision, not another meeting-page link. Any future upload chooses one
planned format explicitly:

```sh
dtmap minutes upload-plan --minutes-plan /work/dtmap-plan/minutes-plan.json \
  --publish-minutes-format markdown --output-dir /work/proposed
dtmap minutes preflight --plan /work/proposed/minutes-upload-plan.json \
  --output-dir /work/checked
dtmap minutes upload --preflight /work/checked/minutes-preflight.json --confirm-upload
```

The meeting page shows a Minutes link. Opening a published Markdown Minutes
artifact renders readable HTML in a browser; the text is not inline on the
meeting page. Other derivatives remain in the local output bundle.

Mapping-only planning and local derivative preparation are implemented.
[The derivative contract](minutes-derivatives.md) records tools, hashes,
blockers, review limits, and tested versions. The confirmed upload commands
above require one explicitly chosen planned Markdown artifact, never inferred
from ordering or availability. Upload is a separate reviewed
action and never a side effect of inventory, conversion, or planning.

## Presentation context

`workslides` may connect a `presentation.json` to an MCP by emitting
only this optional portable source reference:

```json
"meeting_context": {
  "source_type": "mcp",
  "source_name": "mcp-502-cswg-workshop-lightning-talks-video-demo-jev-3d-printing-genetics-nix"
}
```

`source_name` is the MCP canonical embedded `Name:` value or filename stem,
without `.docx`. It is not a target ID. Target IDs, URLs, credentials, and
publication state stay out of `presentation.json` and in mapper-owned data.
Meetings without slides need no presentation manifest.

## Optional generic collaboration editor

The mapper may send derived Markdown to a generic collaborative editor for
human editing, then later consume a reviewed immutable editor snapshot. The
editor must remain generic: it receives no MCP, Datatracker, meeting, target,
or publication fields. Confirmed loopback import stores source-to-editor
associations privately in the mapper. Read-only selected snapshot intake now
completes that source/document/snapshot chain.

The maintained handoff is
[collab-editor-requirements.md](collab-editor-requirements.md). It distinguishes
the editor's implemented lifecycle at `e4acdc4` from mapper-owned source,
association and snapshot provenance. The editor accepts Markdown/text up
to 512 KiB; local extracted image files are not transferred with content.
HTML snapshot export displays escaped source rather than rendered Markdown.

[Mapper local TODO 015](../TODO/015-editor-import-and-reviewed-snapshot.md)
tracks separate implementation slices. [Offline import planning](editor-import-plan.md)
is implemented; it checks source/derivative bindings and writes a generic
request without contacting either service. [Confirmed loopback import](editor-import.md)
now adds the retry checkpoint and private association without changing the
source or Datatracker. [Read-only snapshot intake](editor-snapshot-receive.md)
verifies the explicitly selected frozen artifact. Confirmed Minutes publication
is now the separate [local TODO 016 adapter](minutes-upload.md). The handoff-maintenance checkpoint itself remains documentation work.


## Explicit existing-slide abstract adapter (TODO 007)

`dtmap abstract-plan` consumes a reviewed unchanged submission plan plus an
explicit existing slide document name. It makes authenticated GET requests and
writes a private before/after plan. `dtmap abstract-update --confirm-abstract`
revalidates that source and target snapshot, submits only abstract/CSRF through
the existing Django material-edit form, and verifies saved text and unchanged
observed revision/file bytes. It reuses the uploader's loopback transport and
private cookie parser. Receipts checkpoint POST uncertainty and prevent silent
retry in the same plan directory.

Legacy document API identity is corroborated with `/doc/<name>/doc.json`;
current abstract and CSRF come from the authenticated form. Session association
and served artifact bytes must match the reviewed input. This initial adapter
requires owner/session group equality. It never treats a pending proposal as a
published document or approves one. Metadata changes are not file revisions.

The form has no transactional compare-and-swap: coordinating simultaneous
editors remains necessary. Ordinary offline planning remains offline. See the
README for exact commands, review gates, and scope.


## Explicit new-deck publication (TODO 008)

`dtmap approval-plan` checks an unchanged eligible source plan and successful
pending-upload receipt against authenticated GET resources, manager form, staged
bytes, and a missing candidate Document. The private snapshot records proposal,
server-derived canonical name, group/session, and one requested label. The
initial adapter refuses revisions/collisions, session choosers, and expanded
requested scope. It does not invent missing proposal API relations.

`dtmap approve --confirm-publication` repeats preflight and submits only title,
CSRF, and the Approve action. It verifies the resolved approval page, active new
revision-00 Document, exact single session, and cookie-free file bytes. Private
checkpoint/final receipts classify uncertainty and prevent repeated use of the
same plan directory. HTTP helpers are shared with abstract editing; `upload`
remains proposal-only. The server's concurrency and side-effect limits are in
[the implemented contract](approval-adapter-spec.md).


## Explicit file revisions (TODO 009)

The independent revision adapter consumes an eligible replacement-artifact plan
and exact existing Document name. It uses current list reads and document JSON,
records all same-meeting associations/statuses and old bytes, and produces a
GET-only before/after plan. The named manager form must have no extra session
choices. Explicit execution freezes replacement bytes and posts unchanged
title, file, CSRF, and approved=on once. Verification requires the same document
and link identities/orders, unchanged title/abstract/owner, expected next
revision, new public bytes, and preserved old bytes. Private checkpoint/result
handling preserves uncertainty and refuses repeat use. See the
[revision contract](revision-adapter.md) for bounds and server concurrency limits.

## Reviewed content attribution (TODO 011)

[The attribution adapter](attribution-adapter.md) adds reviewed existing-person
author credit while preserving the authenticated operation actor. Its default
and explicit on-behalf-of mode operate separately from upload and publication.
No Datatracker permissions or source manifests are changed.

## Read-only presentation-date comparison (TODO 012)

`dtmap date-check --plan SUBMISSION-PLAN` resolves the official agenda, including
base-schedule entries, and compares the source date in the meeting timezone.
It revalidates input hashes, uses anonymous loopback GETs, verifies target and
schedule identities, and reports explicit mismatch/unknown/error states.
Offline planning and existing upload commands remain unchanged. See
[presentation-date-check.md](presentation-date-check.md) for exit codes and limits.

## Reviewed related-link resources (TODO 013)

`links-plan` reads the source links and installed resource editor; `links-update`
submits its reviewed, confirmed resource collection. Existing resources are
retained, generic links are added without inferring their purpose, and actor,
source, authors, session associations, and slide bytes are verified. Receipts
preserve uncertainty and prohibit blind repeats. The display change is in the
Datatracker fork, not Workslides. See [related-links-adapter.md](related-links-adapter.md).

## Reviewed MCP source-context resolution (TODO 014)

Presentation planning accepts a reviewed `--target-map` JSONL file, resolves
one exact MCP source name, and binds the plan to the file's path/hash and target
record. Ordinary explicit-target planning remains available. `target-check`
verifies existing session/meeting/group records with anonymous GETs and leaves
plan flags untouched; mapped mutations repeat their own validation and group
checks. [Command contract and evidence](mcp-context-target-resolution.md).
This does not implement the planned Minutes mapping/conversion commands.
