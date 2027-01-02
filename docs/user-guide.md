# User guide

## Exact-ID recording corrections

Plan with `recording correction-plan`, review the exact Document ID and old/new
values, then use `recording correct --plan PATH --confirm-correction`. Recover
uncertain responses using GET-only `recording correction-reconcile --plan PATH`.
Original values stay in history; foreign/shared records are unsupported.
See [the command contract](recording-corrections.md).

## Confirmed recording references

Review a fresh preflight, then use `dtmap recording create --preflight PATH
--confirm-create`. If uncertain, use `dtmap recording reconcile --plan PATH`
with the original offline plan; recovery never posts. This stores a reviewed
link, not media bytes. See [the creation/recovery contract](recording-create.md)
for one-attempt limits, receipts and current-outcome verification.

## Recording account preflight

Use `dtmap recording preflight --plan PATH --output-dir NEW-DIRECTORY` to
observe the signed-in Person and native recording add-form access with GETs
only. The origin-specific saved session is used unless a private `--cookie-jar`
is supplied. No recording is created. See [the contract](recording-preflight.md)
for identity, lifecycle, privacy and remaining creation boundaries.

## Recording target observation

Use `dtmap recording target-check --plan PATH --output-dir NEW-DIRECTORY`
for anonymous GET verification of an unchanged offline recording plan. It lists
recording IDs/associations and foreign ownership without requesting media or
creating anything. The [contract](recording-target-check.md) explains the
private, non-atomic receipt and the flags that remain unverified.

## Offline recording references

Use `dtmap recording plan --input PATH --output-dir NEW-DIRECTORY` for a
standalone explicit title/URL/target intent. It contacts no server, loads no
login and creates no recording. Read the [input/output contract](recording-plan.md)
for required fields, private output and unverified readiness. This is separate
from slide proposals and Minutes submission.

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
proposal with explicit confirmation and the session saved by `dtmap login`.
An explicit private `--cookie-jar` remains optional. The output directory must
be new and outside the input directory. Full input metadata remains in the report; the slide form
mapping contains only supported title/file/target information. Unreviewed AI
summaries remain blockers. See [the README](../README.md) for the complete
implemented CLI, file formats, flags, status meanings, and exit codes.
The uploader verifies the pending proposal and staged bytes; it does not approve
or publish slides, update abstracts, or implement the future Minutes adapter.

## Sign in

Run `./bin/dtmap login` in your terminal, enter your existing account/email and
hidden password, then check `./bin/dtmap auth-status`. Later commands select the
saved session for the submission plan's exact local origin. The password is not
saved; the private cookie file is a credential and must not be shared.
Use `--datatracker-url` on login/status for a nondefault local origin. Signing
in does not grant upload/management permissions. See [authentication](authentication.md).

## Safe boundary

Give `dtmap` an explicit MCP root. It reads the archive but never changes it.
Put catalogs, mappings, conversions, plans, and reports in another directory.

## Implemented offline MCP inventory

```sh
./bin/dtmap inventory --mcp-root /archive/MCP --output-dir /work/new-mcp-catalog
```

The new private output directory receives `catalog.jsonl` and
`inventory-report.md`. Missing/ambiguous source metadata is flagged for review;
participant text is evidence, not verified people or attendance. No source file
is modified, and no server is contacted. Read the [limits and exit contract](mcp-inventory.md).

## Implemented mapping-only Minutes plan

```sh
./bin/dtmap minutes plan --mcp-root /archive/MCP \
  --catalog /work/inventory/catalog.jsonl --mapping /work/minutes-targets.jsonl \
  --source-name mcp-example --output-dir /work/new-minutes-plan
```

This prepares one private plan/report/evidence bundle and rechecks the selected
source. It keeps eligibility/conversion/online-verification false; the upload capability
flag now identifies the separately implemented adapter.
[Map format, refusals, and evidence boundaries](minutes-plan.md).

## Implemented local MCP derivatives; publication is separate

1. Use the implemented inventory above and review its evidence flags.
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
  --source-name mcp-example \
  --minutes-format markdown \
  --minutes-format pdf \
  --output-dir /work/meeting-plan
```

The repeatable format flags are implemented for `pdf`, `markdown`, `html`, and
`text`. PDF requires LibreOffice; the other formats require Pandoc on PATH.
The mapper does not install them. A DOCX is never edited; failed/missing tools
produce blocked entries, not silent substitution. Exit 0 can include blocked
formats: inspect `derivatives` and `blockers` before using any output.

Optionally record `--publish-minutes-format markdown` (or another requested
format) during preparation. There is no automatic selection, and Minutes
upload is still refused. Review the artifacts before any later publication.
[Dependencies, exact outputs, limits, and reproducible checks](minutes-derivatives.md).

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

Grid Editor's generic import/snapshot/export interface is implemented, but this
mapper now supports offline planning and confirmed import, with immutable
read-only selected snapshot intake now available. [`dtmap editor plan`](editor-import-plan.md)
prepares an offline review bundle for one existing Markdown derivative; it does
not send it. [`dtmap editor import --confirm-import`](editor-import.md) sends the
saved exact request, records a private association, and supports same-key retry.
Then [`dtmap editor receive`](editor-snapshot-receive.md) retrieves one explicitly
selected frozen snapshot with identity/hash checks and a new private receipt.
It does not freeze live text or publish Minutes. Import content is
limited to 512 KiB, and extracted local images are not sent automatically.
[Current interface, exact export semantics and remaining adapter work](collab-editor-requirements.md).


## Put a reviewed summary in an existing slide abstract

Use `dtmap abstract-plan` with the submission plan, existing canonical slides
name, saved login (or an explicit private cookie jar), and a new output
directory. Read the resulting `abstract-plan.md`; it shows exact current and proposed abstracts. Then use
`dtmap abstract-update --plan .../abstract-plan.json
--confirm-abstract`. Full commands and limits are in the README.

This is separate from `dtmap upload`. A pending proposal cannot be used as an
existing document. The updater requires a human-approved source summary,
matching source file and target, and permission to edit the material abstract.
It writes private before/after receipts, blocks stale inputs and repeat
attempts, and never approves a proposal or changes minutes. Coordinate with
other editors because the server form has no atomic stale-edit protection.


## Publish a pending new deck

After a successful `dtmap upload`, run `dtmap approval-plan` with the original
submission plan, upload result, saved manager login, and a new output
directory. It makes GET requests only and writes `approval-plan.json`/`.md`.
Review the proposal, staged file, title, meeting/session/group, candidate new
document name, revision 00, and hash. Then run `dtmap approve --plan ...
--confirm-publication`.

See README for complete commands. The initial adapter refuses existing decks,
revision warnings, extra session choices, and changed inputs. Success is
`published` only after approved-state, exact association, revision/title/group,
and signed-out bytes match. A durable private receipt precedes POST. Inspect
uncertain outcomes without automatic retries. Coordinate with other editors;
the server does not provide transactional create-if-absent protection.

Publication does not install the reviewed summary as an abstract. Use the
separate abstract commands afterward if that change is also intended.


## Replace the file of an existing deck

Prepare an ordinary eligible submission plan for the replacement file and its
existing owner meeting/session. Run `dtmap revision-plan --plan SOURCE-PLAN
--document CANONICAL-SLIDES-NAME --output-dir
NEW-DIR`. Review old/new hashes, expected revision, and all affected sessions.
Then use `dtmap revise --plan NEW-DIR/revision-plan.json --confirm-revision`.

This immediately publishes the file replacement, preserving document identity,
title, abstract, owner, and existing link identities/orders. It verifies new and
old public bytes. The initial adapter refuses cross-meeting/deleted links,
extra session choices, incomplete lists, and stale snapshots. Inspect uncertain
POSTs without retrying automatically. Coordinate edits because the server lacks
an atomic expected-revision check. See [the full contract](revision-adapter.md).

## Confirmed Minutes publication and recovery

After reviewing an upload plan and authenticated preflight, use
`dtmap minutes upload --preflight PATH --confirm-upload` for unshared Markdown.
Use `dtmap minutes reconcile --plan ORIGINAL-UPLOAD-PLAN` after uncertainty;
it makes GET requests only and cannot repeat a POST. Preserve the private attempt
journal and original inputs. [Complete scope and receipt guide](minutes-upload.md).

## Guarded Minutes commands

Use these commands on Linux with an authenticated loopback Datatracker
instance that implements the guarded Minutes v1 interface and serves
materials locally. The native qualification covers one empty scheduled
session or one unshared document at the same extension. The tested native
commit is `608c56add9b5da0a8a46f854f9bc5b0eac61baab`.
[Native qualification and limits](coordination-26-09-status.md).

Prepare the HTML derivative with `minutes plan --minutes-format html`. For
publication planning, select `html` to submit as `minutes.html` or `htm` to
submit the same prepared bytes as `minutes.htm`. The selected extension is
part of the reviewed intent and must also match any existing revision.
Choose new private directories outside the source archive and input bundles.

```sh
dtmap minutes upload-plan --minutes-plan /work/prepared/minutes-plan.json \
  --publish-minutes-format html --output-dir /work/upload-plan
dtmap minutes preflight --plan /work/upload-plan/minutes-upload-plan.json \
  --output-dir /work/preflight
dtmap minutes guarded-preview --preflight /work/preflight/minutes-preflight.json \
  --output-dir /work/preview --confirm-preview
```

Preview sends the original file to Datatracker for validation. Review
`minutes-guarded-preview.json`, including `review.source`, `review.normalized`,
and the actor, revision and links in `review.state`. The source and normalized
hashes can differ. To confirm one publication, run

```sh
dtmap minutes guarded-upload --preview /work/preview/minutes-guarded-preview.json \
  --confirm-upload
```

The upload renews preview before attempting publication. If the command
reports uncertainty, keep the original bundles and run

```sh
dtmap minutes guarded-reconcile --plan /work/upload-plan/minutes-upload-plan.json
```

Reconciliation checks the native state and revision downloads using GETs. Each
authenticated command can use `--cookie-jar PRIVATE-FILE` in place of the saved
loopback login. The JSON result reports `attempt_json`, `state` and `verified`.
The attempt journal blocks a second submission from the same upload plan.
[Draft native integration and verification contract](minutes-guarded-client-draft.md).

## Guarded TXT-to-PDF revision

For one scheduled session with an active unshared TXT Minutes revision at
`00`–`98`, use a standalone prepared PDF. Datatracker must provide the
explicit v2 transition preview and submission routes. The native v1
same-extension workflow retains its existing commands.

```sh
dtmap minutes upload-plan --minutes-plan /work/prepared-pdf/minutes-plan.json \
  --publish-minutes-format pdf --output-dir /work/transition-plan
dtmap minutes preflight --plan /work/transition-plan/minutes-upload-plan.json \
  --format-transition txt-to-pdf --output-dir /work/transition-preflight
dtmap minutes guarded-preview --preflight /work/transition-preflight/minutes-preflight.json \
  --output-dir /work/transition-preview --confirm-preview
```

Review `review` and `effects` in `minutes-guarded-preview.json`. These show
the retained document and link, exact prior TXT URL, next PDF revision and
current material URL. Confirm both upload and the format transition.

```sh
dtmap minutes guarded-upload --preview /work/transition-preview/minutes-guarded-preview.json \
  --confirm-upload --confirm-format-transition
dtmap minutes guarded-reconcile --plan /work/transition-plan/minutes-upload-plan.json
```

Use `guarded-reconcile` after uncertainty. It reads authenticated native
state and verifies both explicit revision downloads and the unversioned PDF
URL. The original attempt and source bundles are required for recovery.

## Guarded shared PDF revision

Use a prepared PDF and a compatible native shared-revision v3 server. The
review covers one active shared PDF at revision `00`–`98`, with its complete
existing association set within one meeting and owning group. Datatracker
checks every linked session's material permission and eligibility. The tested
native commit is `7ef65eb385d896a3f5a39a875a772364bbcf07d5`.
[Native qualification](coordination-26-09-status.md#todo-033-native-shared-pdf-mapper-proof).

```sh
dtmap minutes upload-plan --minutes-plan /work/prepared-pdf/minutes-plan.json \
  --publish-minutes-format pdf --output-dir /work/shared-plan
dtmap minutes preflight --plan /work/shared-plan/minutes-upload-plan.json \
  --shared-revision --output-dir /work/shared-preflight
dtmap minutes guarded-preview --preflight /work/shared-preflight/minutes-preflight.json \
  --output-dir /work/shared-preview --confirm-preview
```

Review `shared_effects` in the preview receipt, including all prior and next
links, the schedule fingerprint, revision and exact material routes.

```sh
dtmap minutes guarded-upload --preview /work/shared-preview/minutes-guarded-preview.json \
  --confirm-upload --confirm-shared-revision
```

After an uncertain response, use `guarded-reconcile --plan
/work/shared-plan/minutes-upload-plan.json` with the retained plan and preview.
Recovery checks the full association set, actual revision actor, prior and
new revisioned PDFs, and current PDF with authenticated GETs.

## Bounded one-peer PDF replacement

Use a prepared PDF mapped to the initiating session and a native v4
replacement server on the supported local material-serving profile.
The qualified native commit is `d400ab0c18133398da704616c1792933ab2a2e9b`.
[Exact-source acceptance](coordination-26-09-status.md#todo-034-exact-native-one-peer-replacement-proof).
The initiating session and the selected peer must be separately scheduled,
under one meeting and group, with one Minutes link each to the same PDF.
The actor needs existing permission on both. The peer's canonical copy
destination must be unused. Supply a PDF with different bytes from the
current shared PDF. An identical PDF returns `409 unsupported_scope`
at preview and leaves the shared document intact.

```sh
dtmap minutes upload-plan --minutes-plan /work/prepared-pdf/minutes-plan.json \
  --publish-minutes-format pdf --output-dir /work/split-plan
dtmap minutes preflight --plan /work/split-plan/minutes-upload-plan.json \
  --replace-peer 12345 --output-dir /work/split-preflight
dtmap minutes guarded-preview --preflight /work/split-preflight/minutes-preflight.json \
  --output-dir /work/split-preview --confirm-preview
```

Review `replacement_effects`, the prior owner and peer states, both link
IDs, the next owner revision, the new peer name, and the five PDF routes.
Keep the source bundle, plan, preflight, preview and attempt journal
available for verification.

```sh
dtmap minutes guarded-upload --preview /work/split-preview/minutes-guarded-preview.json \
  --confirm-upload --confirm-replacement
dtmap minutes guarded-reconcile --plan /work/split-plan/minutes-upload-plan.json
```

Use reconciliation after an uncertain response. It checks the same reviewed
actor, the owner's retained identity and historical PDF, and the peer's new
document identity, initial PDF and copy provenance. The two original
association IDs remain. After a verified split, use a fresh standalone
same-format workflow to edit either document independently. See
[the scope and storage contract](minutes-one-peer-replacement.md).
