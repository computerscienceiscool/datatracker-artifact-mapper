# Datatracker Artifact Mapper

`workslides` creates slides, artifacts, and AI-generated metadata from the
team's presentation format. **This separate project maps those outputs to
Datatracker, including slides.** It also implements the separate MCP Minutes preparation and confirmed-upload
workflow. It does not generate slides or modify Workslides.

## Offline recording-reference plans

```sh
./bin/dtmap recording plan --input /private/input/recording.json \
  --output-dir /private/plans/new-recording-plan
```

Plan one explicit recording title/URL and supplied group/meeting/session. The
private JSON/Markdown pair binds the input but verifies no target, account or
media. No network, saved login or recording creation occurs.
[Contract, privacy limits and proof](docs/recording-plan.md).

## GET-only recording target checks

```sh
./bin/dtmap recording target-check --plan /private/offline/recording-plan.json \
  --output-dir /private/checks/new-recording-target
```

Observe exact group/meeting/session agreement and existing recording associations
with anonymous GETs. Save private results; preserve foreign ownership and the
unchanged offline plan. No media, login, creation or write eligibility is inferred.
[Contract and proof](docs/recording-target-check.md).

## Recording account preflight

```sh
./bin/dtmap recording preflight --plan /private/offline/recording-plan.json \
  --output-dir /private/checks/new-recording-preflight
```

Use the origin-specific saved login (or an explicit private `--cookie-jar`) to
observe the actual Person, exact target, current references and native add-form
access. Authenticated GETs only: no creation, media fetch or inferred approval.
[Contract and proof](docs/recording-preflight.md).

## Confirmed recording-reference creation

After reviewing a current recording preflight with its exact proposed title,
URL, target and signed-in account:

```sh
./bin/dtmap recording create --preflight /private/checks/recording-preflight.json \
  --confirm-create
./bin/dtmap recording reconcile --plan /private/offline/recording-plan.json
```

One attempt is saved before POST. Reconciliation makes GETs only; it never
retries an uncertain creation. This stores a link, without uploading media.
[Commands, receipts and proof](docs/recording-create.md).

## Exact-ID recording corrections

Use `dtmap recording correction-plan --input CORRECTION-JSON --output-dir NEW`
to review one explicit Document ID, before/after values and the actual account.
`recording correct --plan PATH --confirm-correction` makes one guarded change;
`recording correction-reconcile --plan PATH` recovers using GETs only.
Foreign/shared records are refused; original IDs/revisions/history are retained.
[Commands, scope and proof](docs/recording-corrections.md).

## Offline MCP inventory

```sh
./bin/dtmap inventory --mcp-root /archive/MCP --output-dir /work/new-mcp-catalog
```

Read regular DOCX files only under the explicit root and write a deterministic
`catalog.jsonl` plus `inventory-report.md` in a new private directory outside
it. Original files are unchanged. The catalog records source hashes and literal
name/title/date/participant evidence, flags missing or ambiguous metadata, and
skips child symlinks. No target lookup, conversion, login, or upload occurs.
See [the command contract and extraction limits](docs/mcp-inventory.md).

## Offline MCP Minutes mapping plans

```sh
./bin/dtmap minutes plan --mcp-root /archive/MCP \
  --catalog /work/inventory/catalog.jsonl --mapping /work/minutes-targets.jsonl \
  --source-name mcp-example --output-dir /work/new-minutes-plan
```

Select exactly one catalog identity and supplied Minutes target. The planner
rechecks the source DOCX against its catalog evidence and writes a private
`minutes-plan.json`, readable report, and separate `source-evidence.json`.
Missing/ambiguous matches and stale/tampered inputs are refused. The target is
not verified online. Add repeatable `--minutes-format pdf|markdown|html|text`
flags to prepare private, hash-bound derivatives with local converters.
`--publish-minutes-format` records an explicit proposed selection; it does not
upload. Missing/failed converters remain visible blockers. See
[the mapping contract](docs/minutes-plan.md) and
[conversion dependencies, review limits, and proof](docs/minutes-derivatives.md).
Confirmed Minutes publication is a separate step. See the
[upload/recovery guide](docs/minutes-upload.md) and the
[verified form behavior](docs/minutes-upload-workflow.md).

For optional human editing, Grid Editor already has a generic document
import/snapshot/export interface. The mapper can now prepare its offline import
plan and perform a separately confirmed import with private association
receipts, then receive an explicitly selected immutable snapshot.
See the [maintained handoff](docs/collab-editor-requirements.md).

## Read-only Minutes upload plans

```sh
./bin/dtmap minutes upload-plan --minutes-plan /work/prepared/minutes-plan.json \
  --publish-minutes-format markdown --output-dir /work/new-upload-plan
```

For PDF or TXT, supply the prepared artifact plan and select
`--publish-minutes-format pdf` or `--publish-minutes-format text`. An editor snapshot receipt can
replace `--minutes-plan` when selecting Markdown. The command revalidates
the exact artifact and provenance and observes the
mapped session, current Minutes revision/file hash and shared links with
anonymous GET requests. No account, permission, approval or upload is inferred.
[Commands, private output and actual-application proof](docs/minutes-upload-plan.md).

The separate [authenticated preflight](docs/minutes-preflight.md) now verifies
the saved account, unambiguous Person, upload form and unchanged Minutes with
GET only. Actual Datatracker qualification passed, and the local binary is
updated. Confirmed submission is a separate command:

```sh
./bin/dtmap minutes upload --preflight /work/checked/minutes-preflight.json --confirm-upload
./bin/dtmap minutes reconcile --plan /work/proposed/minutes-upload-plan.json
```

Upload immediately changes active Minutes. On Linux, a supported prepared
artifact can create revision `00` in one existing empty session or revise an
unshared document in the same format. Reconciliation uses GET only; an uncertain POST is never
repeated automatically. [Scope, evidence and commands](docs/minutes-upload.md).

## Offline Grid Editor import plans

```sh
./bin/dtmap editor plan --minutes-plan /work/prepared/minutes-plan.json \
  --editor-url "$GRID_EDITOR_URL" --title 'Notes for editing' \
  --output-dir /work/new-editor-plan
```

Supply the actual configured loopback editor origin explicitly. The command
rechecks the prepared source/Markdown evidence and writes private plan/report/
request files with one saved retry key. It contacts no service and needs no
converter. Missing assets and unsupported content stay visible blockers;
planning never creates a document.
[Command, readiness flags and proof](docs/editor-import-plan.md).

## Confirmed Grid Editor import

```sh
./bin/dtmap editor import --plan /work/editor-plan/editor-plan.json --confirm-import
```

This creates one editor draft at the saved loopback origin. It rechecks the
request, saves its retry checkpoint, and uses the same key after uncertainty.
A successful association stays private; source files and Datatracker materials
are unchanged. Linux is the qualified import host. Minutes publication uses the separate confirmed adapter. [Recovery, receipt paths and real-editor proof](docs/editor-import.md).

## Receive a selected snapshot

```sh
./bin/dtmap editor receive --association /work/editor-plan/editor-association.json \
  --snapshot SNAPSHOT_ID --output-dir /work/new-received-snapshot
```

Uses only GET to verify the selected snapshot's document, byte count and hash.
The private output preserves exact Markdown and its source/import history.
Live edits continue separately; no review, approval or publication is inferred.
[Snapshot intake and real-editor proof](docs/editor-snapshot-receive.md).
Minutes upload remains separate [local TODO 016](TODO/016-reviewed-minutes-uploader.md).

## Offline submission plans

Requires Go 1.26 or newer; tested with the already-installed Go 1.26.9.
The form adapter uses the pinned `golang.org/x/net/html` parser.

```sh
make test
make build
./bin/dtmap plan \
  --manifest /path/to/presentation.json \
  --kind slides \
  --meeting mcp-503-cswg-workshop-status \
  --session 36233 \
  --output-dir /tmp/new-dtmap-plan
```

`plan` is also the default command. Inputs and targets must be explicit. The
output directory must be new, outside the artifact directory, and have an
existing parent. The tool refuses to replace an existing plan. It writes
`submission-plan.json` and `submission-plan.md` with mode 0600 in a mode-0700
directory. Each file is finalized atomically; wait for successful command exit
before reading the completed pair.

The default artifact is `artifacts.pdf`. `--artifact KEY` selects another
artifact explicitly; `--artifact-dir DIR` overrides the manifest's directory.
Every declared artifact path is confined to that root after symlink resolution.
All declared hashes are verified, including hashes for unselected artifacts.
Unknown metadata fields are retained and identified, not silently dropped.
Credential-like fields are rejected; credentials do not belong in manifests.

### Resolve an MCP reference to a reviewed target

```sh
./bin/dtmap plan --manifest /path/to/presentation.json --kind slides \
  --target-map /work/mcp-targets.jsonl --output-dir /work/new-deck-plan
./bin/dtmap target-check --plan /work/new-deck-plan/submission-plan.json
```

The map resolves the exact portable `meeting_context.source_name` to one
instance/group/meeting/session. Offline planning records the map path/hash;
changed maps require fresh planning. `target-check` uses anonymous GETs, and
later mapped writes repeat their own owning-group checks. Missing context is
not guessed; explicit `--meeting` / `--session` planning remains available.
[JSONL format, validation, and limits](docs/mcp-context-target-resolution.md).

### Mapping and review

- A slide plan maps the title, selected file, and explicit meeting/session
  route. It never invents a `summary` field on the slide-upload form.
- The complete manifest remains in `retained_metadata` and the Markdown report,
  including summaries, presenters, dates, links, hashes, source context, and
  other artifacts. Summary-to-abstract changes use the separate explicit commands below.
- Only exact `summary_status: human-approved` clears the summary-review gate.
  All unreviewed, rejected, missing, or unknown statuses remain blockers. The
  planner does not provide an approval command or verify who set that status.
- Speaker notes are not selected by default. Explicit `notes_pdf` selection
  retains a separate publication-review blocker.
- Only loopback origins are accepted. Planning makes no HTTP or DNS requests;
  it does not verify that the target exists or that the user has permission.
- `eligible_for_upload` describes file/review gates only. An explicit slide uploader is available and records `upload_implemented: true`
  for slide plans. It does not publish or approve the submission.

### Check the presentation date against Datatracker

```sh
./bin/dtmap date-check --plan /work/deck-plan/submission-plan.json
```

This command makes anonymous local GETs and compares the source date with the
session's official start in the meeting timezone, including base-schedule
entries. JSON goes to stdout: exit 0 means match, 3 means mismatch/unknown, and
4 means invalid input or a failed/incompatible read. It changes nothing and
is a separate check, not an automatic upload gate.
[Full contract and limits](docs/presentation-date-check.md).

### Add reviewed related links to an existing slide

```sh
./bin/dtmap links-plan --plan /work/deck-plan/submission-plan.json \
  --document slides-existing-name --output-dir /work/new-links-plan
./bin/dtmap links-update --plan /work/new-links-plan/links-plan.json --confirm-links
```

Planning is GET-only; review the generated before/after Markdown first. The
confirmed update uses the existing resources form, preserves existing entries,
and adds source URLs as generic related links. It verifies unchanged slide
content, credit, and session links. Existing saved login is used automatically.
The initial adapter requires Secretariat access through its conservative
snapshot helpers. [Details, permissions, and limits](docs/related-links-adapter.md).

### Formats

The conservative extension profile comes from the recorded local Datatracker
inspection, not a network capability check. A future adapter must check target
compatibility before posting.

| Kind | Accepted artifact extensions | Current behavior |
|---|---|---|
| slides | .doc, .docx, .pdf, .ppt, .pptx, .txt | Plan the slide form's title/file/target fields |
| minutes | .txt, .html, .htm, .md, .pdf | Generic offline plan. The separate Minutes workflows support single-session creation and same-format revision, using native guarded upload for HTML/HTM. |

The generic Minutes plan retains its historical `minutes-unsupported`
operation and explanatory blocker. Use `dtmap minutes upload-plan` for the
separate supported submission workflow described above.

This checks extensions and integrity; it does not convert files, certify their
MIME types, or claim they will be accepted by every Datatracker version.
Meeting identifiers can be numeric or safe lowercase slugs. Session identifiers
are canonical positive decimal IDs. A portable `meeting_context.source_name`
is preserved as source identity; it is never substituted for a target ID.

### Automation

```sh
./bin/dtmap plan ... --format json
./bin/dtmap version
```

Successful planning exits 0 even when the report has blockers; inspect
`eligible_for_upload`. Default stdout is a JSON object with output paths.
`--format json` emits the complete plan. Diagnostics are on stderr.

| Exit | Meaning |
|---|---|
| 0 | Command completed; review plan blockers separately |
| 2 | Invalid invocation or input; no plan written |
| 3 | Output collision or write failure |
| 4 | Upload/abstract command refused before POST |
| 5 | POST attempted; result uncertain or could not be safely recorded |

## Sign in once at your terminal

```sh
./bin/dtmap login
./bin/dtmap auth-status
```

`login` asks for your existing Datatracker account/email and password. Password
entry is hidden, and the password is not saved. It creates a private session
cookie file so later upload, abstract, publication, and revision commands can
use the login automatically. Existing review and confirmation gates still apply;
signing in does not grant a role or approve a source summary.

The default origin is `http://127.0.0.1:8000`. For a different local origin:

```sh
./bin/dtmap login --datatracker-url http://localhost:8000
./bin/dtmap auth-status --datatracker-url http://localhost:8000
```

Use exactly the origin in your submission plan: `localhost` and `127.0.0.1`,
different ports, and HTTP/HTTPS have separate saved sessions. On Linux the
default path is `$XDG_CONFIG_HOME/dtmap/sessions/<origin-hash>.cookies`, or
`~/.config/dtmap/sessions/<origin-hash>.cookies` when XDG_CONFIG_HOME is unset.
The JSON result names the path. Session files are mode 0600; dtmap's directories
are mode 0700. **The cookie file grants account access: do not share or commit it.**
It is not an encrypted password vault. Sign in again when the session expires.
`auth-status` makes a GET request and exits 0 when signed in, 4 otherwise;
malformed/unsupported sessions can return an error instead of status JSON.

Only the installed ordinary password form and root-path cookies are supported.
Login requires an interactive terminal. No password flags, password environment
variables, browser-cookie extraction, SSO/MFA automation, or remote/Vesta login
is implemented. Ctrl+C restores terminal echo. An unsuccessful or cancelled
login preserves an existing saved file. `--cookie-jar PRIVATE-FILE` overrides
the default; login only replaces recognized same-origin dtmap files.
See [the authentication contract](docs/authentication.md) and
[TODO 010](TODO/010-interactive-login-and-saved-sessions.md).

## Upload reviewed slides as pending proposals

```sh
./bin/dtmap upload \
  --plan /tmp/new-dtmap-plan/submission-plan.json \
  --confirm-upload
```

Run `dtmap login` first; the CLI selects its saved session for the plan's
exact loopback origin. An optional `--cookie-jar /path/to/private-auth.cookies`
retains the external Netscape-format file workflow. The file must be private
and regular (0600 recommended). Secure cookies are used only with HTTPS. The
client ignores proxy environment variables, disables automatic redirects, and
pins connections to verified loopback addresses, including `localhost`.

The uploader rebuilds the plan from the unchanged manifest/artifacts and
compares the target, mapping, retained metadata, hashes, and review gates.
Schema-1 plans from the earlier plan-only build remain readable; capability
flags are not treated as approval evidence. Modified or unreviewed inputs must
be reviewed and replanned. Reviewing a plan does not itself change the source
manifest's summary-review status. Use the source metadata's normal human-review
workflow before making a new eligible plan; this tool never marks it approved.

The installed upload view does not enforce the meeting-number/session-ID
relationship itself. This client checks it using GET-only legacy resources for
the session, meeting, and group, then parses the authenticated upload form and
its CSRF token. Unsupported API/form shapes, login redirects, or identity
mismatches stop before POST. This is a tested form adapter, not a claimed
stable slide-upload API. These preflight reads are not a server transaction.

One multipart POST sends only `title`, `file`, and `csrfmiddlewaretoken`.
It deliberately omits `approved` and scope-expansion fields, even for a chair.
The expected session-page redirect is handled explicitly. The client locates
the new pending proposal, verifies its title/pending view, and downloads its
staged file to compare bytes. Uploads are limited to 64 MiB in this version.

`upload-result.json` and `upload-result.md` are saved beside the reviewed plan
with private permissions. Success is `proposal-pending`: the result names a
proposal URL/ID, not a published document or active revision. No abstract is
updated. A durable checkpoint is written before POST. An unknown result exits
5 and says to inspect the server without retrying; login/preflight failures
exit 4. Existing result files or an in-progress marker block a repeat attempt
for that plan directory. This is not global deduplication across new plans.
No response bodies, cookies, CSRF values, or authorization headers are saved.

## Update a reviewed summary as an existing slide abstract

A pending proposal has no published slide document yet. After the ordinary
Datatracker approval process has produced an existing document, target its
canonical **document name**, not a proposal ID or the meeting's minutes name:

```sh
./bin/dtmap abstract-plan \
  --plan /tmp/new-dtmap-plan/submission-plan.json \
  --document slides-MEETING-sessa-DECK \
  --output-dir /tmp/new-abstract-plan

# Read abstract-plan.md and check both target and old/new text before saving.
./bin/dtmap abstract-update \
  --plan /tmp/new-abstract-plan/abstract-plan.json \
  --confirm-abstract
```

Replace the example name with the existing lowercase canonical slide name.
The first command makes GET requests only. It requires the unchanged eligible
submission plan and a nonempty reviewed `summary` (maximum 64 KiB). It writes
private JSON/Markdown files outside source inputs; the directory must be new.
This operation is online even though the ordinary `dtmap plan` remains offline.

Before saving, the updater rechecks the summary, original manifest/artifacts,
explicit meeting/session, document ID/name/type/title/owning group/revision,
session association, served file hash, and current abstract. The selected
session must belong to the owning group in this initial adapter. It compares
legacy API identity with the current document JSON view so stale document
metadata is refused. The authenticated form supplies the current abstract and
CSRF token. Summary line endings are normalized to LF for HTML form roundtrips.

One POST sends only `abstract` and `csrfmiddlewaretoken` through
`/doc/<name>/material/abstract/`. It changes no requested file, title, revision,
approval state, meeting abstract, or minutes. A change to this one shared
Document is visible wherever that same Document's abstract is rendered.
Datatracker records the normal abstract-change history event.

Success is `abstract-updated`, with the saved text, identity/revision, session
link, and file bytes checked again. Private `abstract-result.json` and `.md`
receipts include before/after text, document URL, file hash, observed revision,
HTTP status, and outcome. A durable checkpoint precedes POST. Existing receipts
or an in-progress marker block reuse of the same directory. Uncertain POSTs
exit 5: inspect the document/history and do not retry automatically.

**Concurrency limit:** Datatracker's edit form has no atomic compare-and-swap.
These GET checks cannot prevent another editor from changing a document between
preflight and POST. Coordinate edits. Unsupported/permission-denied forms stop
before POST. The adapter does not approve source summaries or pending proposals.
The current MCP 503 summaries remain unreviewed; testing uses fictional fixtures.

## Publish a reviewed pending new deck

Publication is a separate operation after `dtmap upload` has returned a verified
pending-proposal receipt:

```sh
./bin/dtmap approval-plan \
  --plan /tmp/new-dtmap-plan/submission-plan.json \
  --upload-result /tmp/new-dtmap-plan/upload-result.json \
  --output-dir /tmp/new-approval-plan

# Read approval-plan.md and review the staged file before publishing.
./bin/dtmap approve \
  --plan /tmp/new-approval-plan/approval-plan.json \
  --confirm-publication
```

`approval-plan` makes GET requests only and writes private JSON/Markdown in a
new directory outside source artifacts. It verifies the unchanged eligible
submission plan and pending upload receipt, proposal identity, owning
meeting/session/group, exact title, staged bytes, manager form, and absence of
the candidate Document. The plan shows the new canonical document name,
expected revision 00, requested session label, and file hash/size.

The initial adapter supports one pending **new deck** in one owning session.
It refuses existing candidates, revision/collision warnings, multiple requested
labels, session choosers, unsupported forms, resolved proposals, and changed
inputs/receipts. A submitter's status-only 200 is refused. No title editing,
file revision, decline, extra session selection, or abstract update is performed
by the new-deck approval adapter.
Accepted artifact sizes remain limited to 64 MiB; the real integration uses PDFs.

`approve` repeats preflight, checks the snapshot against the reviewed plan, and
writes a private checkpoint before one POST containing title, CSRF, and
`approve=approve`. Success requires the expected session redirect, resolved
approval page, matching new active revision-00 Document, exactly one intended
session association, and a separate **cookie-free download** with matching bytes.
The result classification is `published`; `approval-result.json` and `.md`
record the document URL/ID, revision, proposal, hash, HTTP status, and checks.

Existing receipts or an in-progress marker block repeat use of the same plan
directory. Unexpected POST results, response loss, or verification failures exit
5 with `outcome-unknown`: inspect the proposal/document/history without retrying
automatically. This is not deduplication across newly generated plans.

The server form has no atomic create-if-absent or expected-revision check. A
concurrent actor can change the candidate between GET and POST. Coordinate edits;
the client can detect an unexpected resulting revision but cannot undo or
prevent every race. Approval can trigger normal platform email, post-processing,
and integration work. Source summary approval and permission to publish are
separate; these commands never mark AI summaries reviewed. Abstract mapping
remains an explicit `abstract-plan` / `abstract-update` step after publication.

## Revise an existing slide file

```sh
./bin/dtmap revision-plan \
  --plan /tmp/replacement/submission-plan.json \
  --document slides-existing-canonical-name \
  --output-dir /tmp/new-revision-plan

# Review revision-plan.md, including every affected existing session.
./bin/dtmap revise \
  --plan /tmp/new-revision-plan/revision-plan.json \
  --confirm-revision
```

The input is an eligible artifact plan for the replacement and exact owner
meeting/session; no pending upload is needed. The GET-only revision plan shows
current/replacement hashes, expected next revision, canonical Document identity,
and every affected session. Explicit execution immediately publishes through
the named existing-deck manager form. It preserves title, name, abstract, owner,
and association identities/orders, verifies the next revision, and checks both
new and historical bytes using cookie-free downloads.

The initial scope permits complete same-meeting links and the supported manager
form without extra session choices. Cross-meeting/deleted/stale links, incomplete
or malformed list responses, format changes, unchanged bytes, and changed
snapshots are refused. Lists are bounded to 100 records; files to 64 MiB.
Results/checkpoints are private; uncertain POSTs must be inspected without
automatic retries. The server has no atomic expected-revision check, so
coordinate edits. See [the revision contract](docs/revision-adapter.md) and
[TODO 009](TODO/009-explicit-slide-file-revisions.md) for exact checks and limits.

## Minutes formats and adapter boundaries

One-source `dtmap minutes plan` supports repeatable PDF, Markdown, HTML and text
conversion flags. The confirmed `minutes upload` adapter supports standalone
UTF-8 Markdown on Linux for one existing mapped session. It can create
revision `00` or advance an existing unshared Markdown Minutes document.
`minutes upload-plan` uses anonymous GETs, `minutes preflight` uses
authenticated GETs, and recovery uses `minutes reconcile` with GETs only.
See [the confirmed upload contract](docs/minutes-upload.md).

TODO 024 qualified initial PDF creation. TODO 025 qualified unshared
same-format PDF revisions and TXT creation/revision on the pinned fork.
PDF and TXT must come from standalone prepared derivatives up to 4 MiB.
TXT must be valid UTF-8 without BOM/NUL. TODO 030 qualified standalone HTML
and HTM creation and same-extension revision against the guarded native v1
interface. Use an explicit `html` or `htm` upload-plan selection, an
authenticated preflight, `guarded-preview --confirm-preview` and
`guarded-upload --confirm-upload`. The guarded recovery command is
`guarded-reconcile`. TODO 031 adds one explicit guarded TXT-to-PDF revision
using native v2, preserving the canonical document, session link and old TXT.
Native v3 adds guarded shared PDF revision across all existing links in one
owning group and meeting. Use `preflight --shared-revision` and then
`guarded-upload --confirm-upload --confirm-shared-revision` after the explicit
guarded preview. Cross-group sharing and further format changes remain
outside the supported write scope.
[Shared PDF command sequence](docs/user-guide.md#guarded-shared-pdf-revision).
See the [capability matrix](docs/artifact-capabilities.md) and
[qualification evidence](docs/coordination-26-09-status.md).

### Bounded one-peer PDF replacement

The mapper's v4 replacement commands were qualified on Datatracker
`d400ab0c18133398da704616c1792933ab2a2e9b`. The operation starts with
exactly two scheduled sessions sharing one active PDF Minutes document in
one meeting and owning group. The authenticated actor must have existing
Minutes authority for both sessions. The initiating session must own the
session-specific document and the peer's canonical copy name and storage
destinations must be unused. The prepared PDF must differ from the current
shared PDF. Preview refuses identical bytes and leaves both links on the
existing shared document.

Select the exact peer with `minutes preflight --replace-peer SESSION-ID`,
run `minutes guarded-preview --confirm-preview`, review both effects, and
submit with `minutes guarded-upload --confirm-upload --confirm-replacement`.
The owner document keeps its ID and prior revisions. The peer keeps its
session link and gets a separate document at revision `00` with the exact
prior PDF and copy provenance. Later edits affect only their own document.
The durable attempt journal permits one submission. After uncertainty,
`minutes guarded-reconcile` uses authenticated GETs to verify both
documents and all five bound PDF downloads.

This requires the native v4 replacement routes, Linux loopback, local
material serving and PostgreSQL. With BlobDB enabled, the involved rows
must use the default database alias and replication must be off.
Additional peers, reused names, collision repair, recursive replacement,
cross-group or cross-meeting links, and other formats are unsupported.
See the [command sequence](docs/user-guide.md#bounded-one-peer-pdf-replacement).

For a broader operation, `dtmap minutes impact-plan --plan PATH --operation
shared-revise|replace|format-change --output-dir NEW-DIRECTORY` reads native
state with an existing authenticated session and writes only private review
evidence. See [impact planning and its limits](docs/minutes-broader-write-contract.md).

The default plan command remains offline. Uploads are scoped to supported
loopback targets and already-existing Datatracker meeting/session records.

See [current design](docs/mapper-design.md), [user guide](docs/user-guide.md),
[TODO 005](TODO/005-presentation-artifact-planner.md), and
[TODO 006](TODO/006-slide-proposal-uploader.md), and
[TODO 007](TODO/007-slide-abstract-updater.md). MCP source archives and
credentials must never be committed.


The [approval adapter contract](docs/approval-adapter-spec.md) and
[TODO 008](TODO/008-explicit-slide-approval-adapter.md) describe the separate
implemented publication workflow. The existing `upload` command continues to
create pending proposals only.

## Author/presenter credit and on-behalf-of uploads

The separate `dtmap attribution-plan` and `dtmap attribution-update` commands
add reviewed author credit to existing slides. They default to the signed-in
person when source credit agrees or is empty, and support explicit
`--on-behalf-of PERSON-ID` selections. Existing authors and the actual
authenticated operation actor are preserved. The existing Datatracker author
editor requires Secretariat permission; the mapper does not grant that role.
See [the attribution adapter guide](docs/attribution-adapter.md) for commands,
review steps, tests, and current display/mapping limits.
