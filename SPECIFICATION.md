# Datatracker Artifact Mapper — implementation specification

**Current scope:** The [capability matrix](docs/artifact-capabilities.md) lists
delivered commands and their qualification limits. Local TODO 016 delivered
the confirmed Linux, single-session Markdown Minutes adapter, including
creation and revision of unshared Markdown, authenticated GET-only preflight,
and GET-only reconciliation. The generic `plan --kind minutes` remains an
offline description. Use `minutes upload-plan` with one explicit
`--publish-minutes-format markdown|pdf|text|html|htm` for the separate
reviewed submission chains.

PDF, Markdown, HTML and text derivatives can be prepared offline. Initial
native PDF creation is qualified on two pinned disposable Datatracker
revisions, with revision `00`, one session association, actor evidence and
byte-identical download. Local TODO 024 qualified the Go adapter for one
existing empty session and a hash-bound prepared PDF on Linux and loopback.
TODO 025 adds verified unshared same-format PDF revisions and single-session
TXT creation/revision. Authenticated preflight and submission recheck the
target, actor, form and existing association state, and use the durable
attempt guard and GET-only recovery. Snapshot intake remains Markdown-only.
TODO 030 qualifies guarded HTML/HTM creation and same-extension revision on
the native Datatracker v1 interface. A separate confirmed preview binds both
source and normalized bytes before a confirmed conditional POST. The guarded
attempt uses the same local journal and reconciles through authenticated
state and exact revision GETs. TODO 031 adds the explicit native v2 TXT-to-PDF
revision path for one existing unshared scheduled session. It verifies the
previous TXT and both revisioned and unversioned PDF routes using GETs.
Native v3 adds a same-group, same-meeting shared PDF revision covering the
exact existing link set. It binds complete effects and schedule evidence,
requires dedicated confirmation, and verifies all links and material routes
through GET-only reconciliation. TODO 034 implements the v4 mapper path for a
bounded PDF split with one peer in the same group and meeting. It preserves
the owner document and both association IDs, allocates a separate peer
document with copy provenance, and verifies both documents and five bound
PDF URLs with authenticated GETs. The replacement PDF must differ in bytes
from the shared PDF. TODO 034 independently qualified the compiled mapper
on native `d400ab0c1`. Additional peers, cross-group scope
and other format changes require separate decisions. See
[the proof](docs/coordination-26-09-status.md)
and [proposed broader guards](docs/minutes-broader-write-contract.md).

**Historical implementation context:** The initial offline presentation planner is
implemented, and the reviewed explicit local slide-proposal uploader is now
implemented. The separate existing-slide abstract planner/updater is also
implemented. Separate confirmed publication of one pending new deck is
implemented. Explicit existing-file revisions are implemented for the bounded
same-meeting scope. Read-only DOCX inventory is implemented as `dtmap inventory`;
its bounded contract is documented in [the inventory guide](docs/mcp-inventory.md).
Mapping-only Minutes target planning is implemented as `dtmap minutes plan`;
[its contract](docs/minutes-plan.md) keeps participant evidence in a private
sidecar and leaves upload eligibility false. Optional PDF/Markdown/HTML/text
conversion is implemented with local tools and per-file hashes;
[its contract](docs/minutes-derivatives.md) preserves blockers and explicit
publication selection.
Offline `dtmap editor plan` is implemented with source/derivative revalidation,
a hash-bound generic request, private target context and a saved retry key;
[its contract](docs/editor-import-plan.md) keeps execution ineligible. Confirmed
loopback editor import and private association/attempt receipts are implemented
through `dtmap editor import --confirm-import`; [its recovery contract](docs/editor-import.md)
keeps the original request/key across retries. Read-only selected snapshot intake
is implemented as `dtmap editor receive`; [its contract](docs/editor-snapshot-receive.md)
checks identity, bytes and hashes without approval or publication. The original
editor round trip preceded the separate confirmed Minutes adapter in TODO 016.
JJ confirmed that this mapper includes slides/artifacts/metadata mapping and
Workslides generates those inputs. See README.md for the implemented command
surface and explicit unsupported operations.

This project is a standalone adapter. It must
not modify, embed, or become a subcommand of `workslides`.

## Purpose

Build a deterministic CLI that reads a `workslides` `presentation.json` and
its artifact directory, then produces a reviewable Datatracker submission plan.
It replaces LLM interpretation of presentation metadata with explicit mapping
rules.

The tool must state exactly which fields can be submitted, which remain in
CSWG-controlled metadata, which are unsupported, and what upload it would
perform. It must not silently discard metadata, invent target fields, create a
meeting/session, or upload by default.

## Project boundary

Recommended project name: `datatracker-artifact-mapper`.

Recommended command name: `dtmap`.

`workslides` remains responsible for generating presentation artifacts and
`presentation.json`. This project consumes those files. Reuse of source code,
packages, commands, or build changes from `workslides` is out of scope.

## Installed Datatracker facts to respect

The following were verified in JJ's installed local Datatracker source on
2026-12-12. Revalidate against the target installation; fail clearly if its
behavior differs.

| Material kind | Accepted local extensions | Known target fields |
|---|---|---|
| Slides | `.doc`, `.docx`, `.pdf`, `.ppt`, `.pptx`, `.txt` | session, title, uploaded file, approval-related form data |
| Minutes | `.txt`, `.html`, `.htm`, `.md`, `.pdf` | separate minutes workflow; do not assume it is the slide form |

- HTML is not accepted for slides; it is accepted for minutes.
- The purpose-built Datatracker API has no verified slide-upload endpoint.
- Local slide upload uses the authenticated Django form route:
  `POST /meeting/<meeting-number>/session/<session-id>/slides`.
- Slide documents are associated with sessions through `SessionPresentation`.
- Do not use generic Tastypie write methods as a supported upload API without
  new source-backed proof.

## Input contract

The CLI accepts an explicit `presentation.json` path. It must not search a
home directory or infer the presentation from the current directory.

Known manifest shape:

```json
{
  "title": "Example presentation",
  "presenters": ["Example Presenter"],
  "date": "2026-12-11",
  "summary": "Human-readable summary.",
  "summary_status": "generated-unreviewed",
  "artifacts": {
    "html": "index.html",
    "pdf": "presentation.pdf",
    "notes_pdf": "presentation-notes.pdf"
  },
  "artifact_sha256": { "pdf": "..." },
  "links": ["https://example.invalid/"],
  "source": "README.md",
  "tool_version": "development"
}
```

Optional fields may be omitted. Reject malformed JSON, missing/empty title,
missing selected artifact, unreadable artifact, and a mismatch for any declared
artifact hash. Resolve artifact paths relative to the manifest directory unless
`--artifact-dir` is explicit. Reject paths escaping that directory.

## CLI contract

```sh
# Default, safe operation: no network or server-side change.
dtmap plan \
  --manifest /path/to/presentation.json \
  --kind slides \
  --meeting 990 \
  --session 36229 \
  --datatracker-url http://127.0.0.1:8000 \
  --output-dir /tmp/dtmap-plan

# Phase-2 explicit local upload only, after plan review.
dtmap upload \
  --plan /tmp/dtmap-plan/submission-plan.json \
  --cookie-jar /path/to/local-auth.cookies \
  --confirm-upload
```

- `plan` is the default if no subcommand is given.
- `plan` makes no network request and writes only to `--output-dir`.
- Version 1 requires `--kind slides|minutes`; do not guess from a filename.
- `--meeting` and `--session` are required. Never create either.
- Default base URL is only `http://127.0.0.1:8000`.
- Reject a non-loopback target. A later non-local mode requires separate review.
- `upload` requires a tool-generated plan, cookie-jar path, and
  `--confirm-upload` in the same invocation. Never accept a password on the
  command line.

## Mapping rules

### Slides

| Input | Destination | Rule |
|---|---|---|
| `title` | slide-form title | required; preserve after validation |
| selected `artifacts.pdf` or explicit artifact | slide-form file | required; validate extension |
| `--meeting`, `--session` | target form route and scope | required CLI inputs; never infer |
| `summary_status` | upload gate | `generated-unreviewed` blocks upload by default |
| presenters, date, summary, links, source, tool version | sidecar plan/report | preserve; do not invent target fields |
| artifact hashes | integrity check and sidecar report | verify; do not claim Datatracker stores them |
| HTML and notes PDF | sidecar report | do not upload automatically |

Default slide selection is `artifacts.pdf`. An explicit `--artifact <key>` can
choose another accepted slide artifact.

### Minutes

Version 1 supports minutes validation and planning only. It must identify the
needed target workflow as unknown until a distinct source-backed minutes adapter
is designed and tested. Never send minutes to the slides form.

## Plan outputs

`dtmap plan` creates both files in the explicit output directory:

1. `submission-plan.json` — schema-versioned machine-readable plan.
2. `submission-plan.md` — human-readable review report.

The report includes manifest/artifact locations, selected artifact, byte size,
calculated SHA-256, requested target, derived route, mapping table, sidecar-only
fields, blockers/warnings, upload eligibility, and an exact next command only
when no blocker remains. Do not include passwords, cookies, authorization
headers, CSRF tokens, or environment dumps.

Example:

```json
{
  "schema_version": 1,
  "operation": "slides-upload",
  "eligible_for_upload": false,
  "blockers": ["summary_status is generated-unreviewed"],
  "target": {
    "base_url": "http://127.0.0.1:8000",
    "meeting": "990",
    "session": "36229",
    "form_route": "/meeting/990/session/36229/slides"
  }
}
```

## Upload adapter — reviewed phase 2

JJ reviewed the plans and requested this implementation. The current uploader
submits pending proposals only; see README.md for tested compatibility and
remaining limits. It does not treat plan review as summary approval.

The upload adapter must:

1. use a pre-existing authenticated local cookie jar, not stored credentials;
2. GET the planned form and verify target meeting/session identity;
3. obtain the form's CSRF token;
4. POST multipart data only to the recorded form route;
5. save redacted server results and resulting material URL/revision in
   `upload-result.json` and `upload-result.md`; and
6. fail closed on login redirects, CSRF failures, target mismatch, unsupported
   form shape, or non-loopback target.

Do not create meetings, sessions, agendas, groups, users, roles, credentials,
or approval policy. Do not enable auto-approval without an explicit reviewed
option and source-backed form-field evidence.

## Security and privacy

- Version 1 is loopback-only; reject Vesta, Internet, shared-test, and
  production targets.
- Never put credentials in manifests, plans, reports, Git, shell history,
  fixtures, logs, or normal output.
- Redact cookies and CSRF values in every output.
- Do not upload speaker notes by default.
- Do not expose or publish JJ's production-derived local IETF database.
- A local upload is a test artifact, not a CSWG publication.

## Tests

Create deterministic offline tests for:

- complete PDF-slide manifest with valid hash;
- generated-unreviewed summary blocks upload;
- reviewed summary permits plan eligibility;
- missing title, unknown artifact key, unsupported extension, hash mismatch,
  and attempted path traversal;
- missing meeting/session and non-loopback target rejection; and
- minutes reporting an unknown/unsupported upload path.

If phase 2 is implemented, use a local HTTP test server for CSRF GET then
multipart POST, missing `--confirm-upload`, login redirects, target mismatch,
and output redaction. An integration test against JJ's local Datatracker is
separate, opt-in, and requires JJ review first.

## Acceptance criteria

Milestone 1 is complete only when JJ can run `dtmap plan` against a real local
artifact directory and understand every supported, retained, and blocked field
without an LLM.

Milestone 2 is complete only after JJ reviews and runs one explicit local upload
and verifies its title, downloadable artifact, session association, and revision
in the Datatracker UI.

## Non-goals

- Changing `workslides`.
- Deploying/configuring Datatracker or Vesta.
- Public exposure, meeting/session creation, or MCP migration.
- Automatic approval of AI-generated summaries.
- Claiming any CSWG policy is decided.


## Implemented separate slide-abstract operation

The explicit existing-slide adapter is `dtmap abstract-plan` followed by
`dtmap abstract-update --confirm-abstract`. It maps reviewed `summary` to the
material-edit form's `abstract`, using a separate before/after plan. It does
not add a summary field to slide upload and cannot target a pending proposal.
See README and TODO 007 for the exact reviewed contract and concurrency limit.


## Separate pending-proposal publication

`dtmap approval-plan` consumes an unchanged eligible submission plan and its
verified pending-upload receipt, then creates a GET-only review plan.
`dtmap approve --confirm-publication` rechecks that plan and publishes only a
new deck in its owning session. It refuses known revision/collision/scope cases,
verifies signed-out file bytes, and preserves uncertain POST outcomes without
automatic retries. The server's lack of atomic preconditions remains a disclosed
limit. See docs/approval-adapter-spec.md for the full implemented contract.


## Explicit existing-slide file revisions

`dtmap revision-plan` takes an eligible replacement-artifact plan and exact
existing slide document. `dtmap revise --confirm-revision` publishes only after
current-file, revision, identity, permission/form, and full same-meeting link
checks match the reviewed snapshot. It verifies unchanged metadata and link
identities/orders, expected next revision, new public bytes, and historical
bytes. See docs/revision-adapter.md for the implemented contract and limits.
