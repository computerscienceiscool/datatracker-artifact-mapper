# Artifact mapper coordination status

Base commit: `2406f9c` (Add exact-ID recording corrections and recovery).
Local TODO 022 is complete. Datatracker accepted one native PDF Minutes
submission in an empty fictional session. The final run passed 24 checks and
verified the public download against the selected file byte for byte. The
existing mapper CLI and interfaces keep their current scope.

## Local backlog and command contracts

The [local TODO index](../TODO/TODO.md) marks 001–021 complete within their
documented bounds. The [README command contracts](../README.md) and the
individual adapter guides describe the delivered behavior. The README's older
“Not implemented yet” paragraph and the opening status in
[SPECIFICATION.md](../SPECIFICATION.md) lag TODO 016 and the current Minutes
commands. Treat those statements as stale documentation.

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
back to the coordinator for central tracking.
