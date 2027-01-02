# Artifact mapper coordination status

## Coordination worklist

Local TODO 023 tracks MAP-01–05. Local TODOs 001–022 retain their
recorded scopes. Conditional items require their own assignments.

| Item | Status | Evidence and next action |
| --- | --- | --- |
| MAP-01 | complete | Verified GitHub identity `computerscienceiscool`, push permission and default `main` on the configured JJ-owned mapper repository. The fast-forward push and remote query both exited 0. Remote `main` resolved to TODO 022 at `38d547871b04f8a0892d1fd9f94e6c6658ca648b` immediately afterward. |
| MAP-02 | complete | [README](../README.md) and [SPECIFICATION](../SPECIFICATION.md) describe the delivered Markdown adapter and separate native PDF proof. |
| MAP-03 | complete | The [artifact capability matrix](artifact-capabilities.md) separates formats, offline operations, native evidence, authenticated checks, confirmed writes and recovery. |
| MAP-04 | complete | The offline check passed against Workslides `e3367d9d81985572cde893c67d3bb2ce56016b2f`. Both changed-artifact cases failed with exit 2. Reuse the recipe if the producer contract changes. |
| MAP-05 | complete | Native initial PDF creation passed 24 checks on `dc80ea9dd0847da0eedc375bed22884a6439379f` and current local fork `7b52f70b85dc63c152f861873ed7317323885f90`. Use the pinned evidence for the adapter decision. |
| MAP-06 | needs decision | Assign or defer a Linux, loopback, initial PDF Minutes adapter for one existing empty session. See the exact proposal below. |
| MAP-07 | deferred | PDF revisions, shared/replacement and format changes require an explicit scope and separate native evidence for document identities and affected links. |
| MAP-08 | deferred | Select a concrete additional format first. HTML needs a normalization/verification contract. TXT needs actual native form and download evidence. |
| MAP-09 | deferred | Central 155 needs owner-reviewed mappings, privacy decisions and adoption authority for real archive material. |
| MAP-10 | deferred | Media capture, hosting, restricted-material access and destination decisions belong to their owners. The existing reference workflow retains its current scope. |

### MAP-04 Workslides selected-path proof

`bash scripts/check-workslides-selected-path.sh` exited 0. The recipe builds
from a read-only Git archive of the pinned producer fix and mapper Go source
unchanged from `38d5478`. It creates a fictional deck with selected nested PDF
and HTML paths containing spaces and different conventional files. Workslides
metadata generation and validation exited 0. The selected PDF SHA-256 was
`053b3af10d6c33905effa0a98db686f0949189bcef0378c98015b718b14085db`.
The conventional PDF hash was
`6a0a9b7b1358bc70907594429f2626b7531bbec57069f074a8fedd5c11139403`.

The mapper's offline plan selected the nested PDF, preserved the MCP
reference and presenter, mapped the reviewed title, and resolved the fictional
target through JSONL. Presenter credit remained retained metadata.
Substituting conventional bytes at the selected PDF path and altering the
declared but unselected HTML each returned exit 2 without a plan. The
validated manifest remained byte-identical. There were zero application
requests or writes. Cleanup removed `.jjparallel-map-workslides.6WEd4gSC`
from the lab filesystem.

### MAP-05 current Datatracker fork proof

The current local checkout was `jj/datatracker-grid-editor-integration` at
`7b52f70b85dc63c152f861873ed7317323885f90`. The committed application diff
from `dc80ea9` concerns recording corrections, including the shared meeting
URL module. The Minutes form, view, storage and download implementation files
did not change in that comparison. The separate runtime checked actual current
URL wiring with the native application.

Run `bash scripts/run-pdf-minutes-django.sh PATH-TO-COMPILED-DTMAP` with
`DTMAP_DATATRACKER_REVISION=7b52f70b85dc63c152f861873ed7317323885f90` for the
current-fork proof. The default revision remains the original pin. Set
`DTMAP_APP_IMAGE` and `DTMAP_POSTGRES_IMAGE` to the exact IDs below to reuse
those local images. The recipe only archives the verified full commit.
It emits sanitized assertions and removes the private working bytes. Regenerated
DOCX and PDF hashes can vary between runs.

The current-fork invocation exited 0 with the original pinned images.
Twelve GETs and one native multipart POST verified the empty fictional
session, actual Person and form, HTTP 302, active canonical Document `1` at
revision `00`, sole association `1` to session `260922`, and revision event
`1` by Person `32`. The 19,612-byte derivative and HTTP 200 download matched
SHA-256 `18523c3547e778a5e749dc9b0c9122107c97a19eae4a2e47f776eb76af6ab3a7`.
The fictional DOCX hash was
`7a7296a3d85b751344eecb089b0b6e23dfe50e9a0e1935956eec3565d851d685`.
Document and material paths matched the original proof below. Runtime
`/tmp/jjparallel-map.WdfHVoy8` reported `cleanup=yes`. Follow-up Docker
and filesystem searches found no owned containers or directories.
This evidence covers the pinned sources and fixture. Deployment compatibility
requires its own verification.

### MAP-06 decision

Approve or defer an adapter for **initial PDF creation in one existing empty
session**. If assigned, allow exactly one explicit
`--publish-minutes-format pdf` for a hash-bound prepared PDF and keep snapshot
intake Markdown-only. Bind the target and absence of Minutes in the reviewed
plan. Recheck the actual actor, form and empty target at authenticated
preflight and immediately before confirmed submission. Send `minutes.pdf`
as `application/pdf` after arming the durable one-attempt guard. Verify
canonical identity, active revision `00`, sole link, actor and download bytes.
Qualify stale inputs, occupied sessions, concurrent repeat and response loss
with fictional trials and GET-only reconciliation. Preserve Markdown behavior
and reviewed historical inputs. PDF revisions, shared/replacement, format
changes and deployment remain separate.

### Worklist checks and delivery

- TODO 022 was published as `38d5478`. Its earlier local-only evidence is
  retained below.
- TODO 023 changes documentation and qualification scripts. Go/CLI behavior
  and the sibling checkouts retain their existing scope.
- `go test ./...`, shell syntax checks for both qualification runners,
  and `git diff --check` exited 0. The pinned native Minutes source-file
  comparison with `git diff --exit-code` exited 0.
- TODO 023 was committed as `5e50e9c17b222910e682e41ed68a6d62f3930d7d`.
  The fast-forward push to
  `https://github.com/computerscienceiscool/datatracker-artifact-mapper.git`
  exited 0. `git ls-remote --heads origin main` exited 0 and returned that
  exact milestone hash before the status-only follow-up. The supplied
  worklist is preserved as an untracked input.

## Original TODO 022 qualification

Base commit: `2406f9c` (Add exact-ID recording corrections and recovery).
Local TODO 022 is complete. Datatracker accepted one native PDF Minutes
submission in an empty fictional session. The final run passed 24 checks and
verified the public download against the selected file byte for byte. The
existing mapper CLI and interfaces keep their current scope.

## Local backlog and command contracts

The [local TODO index](../TODO/TODO.md) marks 001–021 complete within their
documented bounds. The [README command contracts](../README.md) and the
individual adapter guides describe the delivered behavior. At the original
checkpoint, README and SPECIFICATION still contained stale Minutes status text.
MAP-02 reconciled those summaries with TODO 016.

| Workflow | Local TODOs and representative commits | Command and operation boundaries |
| --- | --- | --- |
| Presentations | 005–014. `302662c` planning, `f99949d` proposals, `a692564` abstracts, `b529d24` approval, `7a96d44` revisions, `13a5c41` login, `a0cf162` attribution, `23a22fa` date checks, `db17187` related links, `a2f8fae` MCP context resolution. | `plan` is offline. Target and date checks observe server state. Authenticated review precedes the applicable write. Pending proposal upload, approval, revision and metadata edits are separate operations. |
| Minutes and editor | 001–004, 015–016. `fe568c0` inventory, `ee0b4da` mapping, `125059b` derivatives, `0489d19` editor handoff, `3e8dabf` editor plan, `6c41c89` editor import, `890b738` snapshot intake, `4b4a010` upload plan, `62ac98e` preflight, `d75ebd8` upload and recovery. | Inventory, `minutes plan` and `editor plan` are offline. Confirmed `editor import` writes to the editor. `editor receive` reads the selected immutable snapshot. `minutes upload-plan` uses anonymous GETs, `minutes preflight` uses authenticated GETs, and `minutes upload --confirm-upload` changes active Minutes. `minutes reconcile` is GET-only. |
| Recording references | 017–021. `ffc43ce` plan, `e5a19d1` target verification, `44bfc02` preflight, `53a595b` creation and recovery, `2406f9c` exact-ID corrections and recovery. | `recording plan` is offline. `target-check` uses anonymous GETs, and `preflight` and `correction-plan` use authenticated GETs. Confirmed `create` and `correct` write reference metadata, and reconciliation is GET-only. |

## Assigned qualification

PDF is already a supported offline Minutes derivative under TODO 003. The
reviewed submission chain under TODO 016 accepts Markdown only. The
[earlier native workflow investigation](minutes-upload-workflow.md) left PDF
upload unqualified. [TODO 022](../TODO/022-native-pdf-minutes-qualification.md)
records the bounded PDF evidence below.
Meeting/group/session/people provisioning is outside the current mapper
contract and would require coordination with Datatracker and central tracking.

### Final run evidence

| Boundary | Observed result |
| --- | --- |
| Offline preparation | Existing `dtmap inventory` and `dtmap minutes plan --minutes-format pdf --publish-minutes-format pdf` both exited 0. The plan bound the fictional DOCX SHA-256 `0803e49206f383d0f91b32d25a151cc0599a313dd7ee0f23f921e1d6068d0e6f` and the LibreOffice 24.2.7.2 PDF at `derivatives/pdf/minutes.pdf`. |
| Anonymous target observation | Four GETs returned 200. Session `260922` belonged to meeting `interim-2027-map-pdf-01` and group `map-pdf` (ID `18`). The session had no Minutes in the native API or database. |
| Authenticated preflight | Profile and upload form each returned 200 with the signed-in header. A separate anonymous Person API GET resolved the exact profile name to fictional chair Person `32`. The probe established the fictional session with Django's test login helper in memory. The form exposed the multipart file and CSRF controls. |
| Native write | One multipart POST to `/meeting/interim-2027-map-pdf-01/session/260922/minutes` with `minutes.pdf` and `application/pdf` returned 302 to `/meeting/interim-2027-map-pdf-01/session/map-pdf`. The only submitted fields were the file and native CSRF field. |
| Canonical record | Exactly one active Document was created, ID `1`, name `minutes-interim-2027-map-pdf-01-202701011100`, revision `00`. Its canonical `/doc/minutes-interim-2027-map-pdf-01-202701011100/` page and Document API returned 200. The session page linked to the canonical document page. |
| Association and actor | Exactly one SessionPresentation was created, ID `1`, for session `260922` at `00`. The association API matched the database. NewRevisionDocEvent `1` identified actual signed-in Person `32` at `2027-01-02T03:22:56.215325Z`. |
| Download and storage | GET `/meeting/interim-2027-map-pdf-01/materials/minutes-interim-2027-map-pdf-01-202701011100-00.pdf` returned 200 and `application/pdf`. The uploaded derivative, stored bytes and downloaded bytes were identical: 19,612 bytes, SHA-256 `1dfad17f8bb1bdce826ca58f95984b0f41da9935c0bbd816a78aac688f829e40`. |

The final run recorded 12 GETs and one POST. Each run used a fresh fixture.
The first run exited 1 before HTTP due to a model import in the probe. The
second exited 1 after a successful native POST because the probe expected a
direct PDF link on the session page. The pinned template links to the
canonical document page. The corrected run verified that link and checked
the material download separately. Both earlier runtimes were removed.

### Reproduction and cleanup

- Mapper source base `2406f9c1b5de35dc4ba8090bf44e02743a58a718`.
  `go build -o "$proof_build/dtmap" ./cmd/dtmap` exited 0 with Go 1.26.9
  on Linux/amd64. Binary SHA-256
  `593cda1d52db21b970d24181fabe78987a1cdd82421d2f8f1221847222c4c788`.
- `bash scripts/run-pdf-minutes-django.sh "$proof_build/dtmap"` exited 0 on
  the final run. It archived Datatracker
  `dc80ea9dd0847da0eedc375bed22884a6439379f` from the read-only source checkout.
  The local application image ID was
  `sha256:4cdb3f3bbb3a3ba0f280b8b8c07783a0a0d7017c864372cd864f522de6d7a07f`
  (Django 4.2.30). The PostgreSQL image ID was
  `sha256:526f86d93c6ea08fd3f1fe5605650cacc781b2c6013169a0ad8f42c7d3d84f32`.
- Runtime `/tmp/jjparallel-map.7Whap8dR` used the private
  `jjparallel_map` PostgreSQL instance, test database
  `test_jjparallel_map_pdf`, a private socket and material tree, and loopback
  port `18746` inside its own network-disabled app container. It published
  no host port. The fixture PDF, plan and transient build were removed.
  Django confirmed test-database teardown, the runner reported
  `cleanup=yes`, and Docker and filesystem listings found no
  `jjparallel-map*` resources. The temporary artifact path is retained here
  for interpretation of the recorded hash.

### Later Go adapter requirements

If separately assigned, extend explicit format selection through the current
upload-plan, preflight, confirmed upload and GET-only reconciliation chain.
For initial PDF creation, bind the single selected PDF, provenance, bytes,
format and exact empty-session target in the reviewed plan. Use the observed
multipart field and PDF filename/MIME, revalidate the signed-in Person and
form immediately before POST, and arm the durable attempt guard first.
Recognize the expected session redirect and verify active revision `00`,
exact identity and sole association, event actor and exact downloaded bytes
before recording success. Retain existing reviewed plans, receipts and the
Markdown contract. Keep PDF revision, shared/replacement operations, format
changes, and real archive adoption outside this qualification.

## Ownership and unresolved dependencies

- The Go mapper owns artifact validation, reviewed target mappings, plans,
  and adapters for supported operations. Current native evidence covers
  initial PDF creation on the pinned disposable target.
- Bring missing or ambiguous presentation source metadata to Workslides.
  The portable `meeting_context` identifies the MCP source. Reviewed target
  IDs belong to the mapper's mapping. No Workslides change is needed for the
  assigned Minutes PDF qualification.
- Bring unavailable native operations or missing identity, revision, scope or
  actor evidence to Datatracker. The pinned target supplied the evidence for
  this slice. A later adapter needs separate assignment and mapper-specific
  qualification. Keep credentials and cookies in the private authentication
  flow and out of the report and evidence.

## Checks

- `go test ./...`, `bash -n scripts/run-pdf-minutes-django.sh` and
  `git diff --check` exited 0. Native requests and writes were limited to
  the disposable Datatracker fixtures.
- Scope of the local commit: TODO 022, TODO index, this report, runner,
  isolated Django settings and native probe. Push: none.
- Prior qualification, as recorded in the local TODOs: TODO 015 passed 51
  real-editor round-trip checks. TODO 016 passed 34 authenticated preflight
  checks with GET only and 52 submission/recovery checks including three
  fictional POSTs. TODOs 017–021 record offline checks, anonymous target GETs,
  authenticated preflight GETs, and disposable confirmed create/correct
  checks. Those proofs were not rerun for this handoff.

Next: JJ should bring the absolute path
`/home/jj/lab/cswg/datatracker-artifact-mapper/docs/coordination-26-09-status.md`
back to the coordinator for central tracking and the MAP-06 assignment decision.
