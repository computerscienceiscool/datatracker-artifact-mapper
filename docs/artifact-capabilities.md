# Artifact mapper capability matrix

Offline commands bind local evidence and artifact bytes. Target checks and
preflight are observations. A write uses its operation-specific confirmation
and a supported loopback target. The [README](../README.md) lists the commands
and review inputs.

## Artifact formats

| Artifact | Offline preparation or planning | Native evidence | Mapper write scope |
| --- | --- | --- | --- |
| Presentation PDF | Workslides produces the artifact. `dtmap plan --kind slides` verifies manifest paths and hashes. | Local form qualification exercised pending proposals, approval and PDF revisions. | Confirmed proposal upload, separate publication, and explicitly reviewed same-format revision. |
| Presentation DOC/DOCX/PPT/PPTX/TXT | The same planner allowlist accepts these extensions. | Local source allowlist. The recorded revision integration exercised PDF. | The slide adapter uses the supported form and plan allowlist. Exact per-format runtime equivalence remains unqualified. |
| Presentation HTML and presenter notes | The manifest retains web HTML metadata. HTML is outside the slide file allowlist. An explicit `notes_pdf` selection can be planned and carries a publication-review blocker. | No audience slide HTML upload in the inspected form. | Presentations use an eligible audience artifact. Notes PDF remains separate. |
| Minutes Markdown | DOCX inventory and standalone Markdown derivative, or a selected immutable editor snapshot received via GET. The generic `plan --kind minutes` is descriptive. | Native standalone UTF-8 Markdown creation and revision retained exact LF/CRLF bytes in fictional runs. BOM handling differs. | Confirmed creation of revision `00` or revision of one existing unshared Markdown document. Linux, one session, standalone UTF-8 without BOM/NUL, up to 4 MiB. |
| Minutes PDF | Explicit offline PDF derivative with source and artifact hashes. Generic Minutes planner accepts the extension. | Initial creation verified on `dc80ea9` and `7b52f70`; same-format PDF revision qualified on `7b52f70`. | Confirmed creation or unshared same-format revision from one standalone prepared PDF up to 4 MiB. Linux, loopback, explicit `pdf` selection. |
| Minutes HTML / HTM | HTML derivative with explicit `.html` or `.htm` submission intent. | Compiled mapper creation and same-extension revision passed on native `608c56add`. Normalized storage and downloads matched independently computed native output, with source and stored digests bound separately. | Standalone guarded creation and same-extension revision, Linux, loopback, native v1 interface with local material serving. |
| Minutes plain text | Plain-text derivative. Generic Minutes planner accepts TXT. | Creation and same-format revision preserved exact UTF-8 bytes on `7b52f70`, including native LF/CRLF fixtures. | Confirmed creation or unshared same-format revision from one standalone prepared TXT file, explicit `text`, Linux and loopback. |
| Minutes DOCX / other formats | DOCX is immutable inventory/conversion input. Other extensions are outside the Minutes planner allowlist. | No native DOCX Minutes upload in the inspected form. | Use an explicitly selected supported derivative. |
| Recording URL reference | `recording plan` binds the explicit URL, title and target offline. Correction starts from an exact native Document ID. | Verified native creation and exact-ID title/URL correction on disposable fork fixtures. | Create a reference, or correct one owned reference. Media bytes, capture and hosting remain separate. |

## Read, write and recovery boundaries

| Operation | Read and confirmation boundary | Recovery and limits |
| --- | --- | --- |
| Slide proposals | Anonymous `target-check` is optional discovery. `upload --confirm-upload` revalidates the plan and reads authenticated form/CSRF state before POST. | Pending proposal receipt and staged-file verification. Durable checkpoint blocks repeat use. Inspect uncertain outcomes without resubmission. |
| Slide publication | Authenticated GET-only `approval-plan` binds one pending new deck. `approve --confirm-publication` explicitly publishes. | Verify canonical identity, revision and bytes. Preserve the checkpoint and inspect uncertainty. |
| Slide revision | Authenticated GET-only `revision-plan`; `revise --confirm-revision` writes one active revision. | Preserve canonical document, original file history and supported same-meeting associations. Cross-meeting, changed format and additional-session selection are excluded. Inspect uncertainty with retained evidence. |
| Slide abstract, related links and attribution | Separate authenticated GET-only `abstract-plan`, `links-plan` and `attribution-plan`. Confirm each corresponding update explicitly. Date comparison is GET-only. | Read back edited metadata. Preserve existing resources and actual actor history. Attribution needs existing native permission and exact Person matching. |
| Editor Markdown | Offline `editor plan`; `editor import --confirm-import` writes to the editor. `editor receive` uses GETs for one selected immutable snapshot. | Editor import retains its durable retry key and association. Snapshot receipt binds exact Markdown. Datatracker submission is a separate confirmation. |
| Minutes Markdown | `minutes upload-plan` uses anonymous GETs; `minutes preflight` uses authenticated GETs to verify the actual Person and native form. `minutes upload --confirm-upload` changes active Minutes. | Durable one-attempt journal and GET-only `minutes reconcile`. Revisions preserve document identity and older file bytes. All shared/replacement execution and format changes are excluded. |
| Minutes PDF / TXT | Anonymous GET-only upload plan with explicit `pdf` or `text`, then authenticated GET-only preflight of one empty session or an unshared same-format document. Confirmed upload sends one native request. | The durable guard and GET-only reconciliation verify active revision, canonical identity, sole association, actor and exact new download. Revisions preserve the original link ID and prior file. Shared/replacement and format changes are excluded. |
| Guarded Minutes | Use authenticated preflight, explicit `guarded-preview`, then `guarded-upload --confirm-upload`. Preview sends the original bytes and upload renews it before one conditional write. | The guarded attempt shares the existing journal and lock. `guarded-reconcile` verifies state and old and normalized new revision bytes with authenticated GETs. Native proof covers HTML/HTM, including committed-response loss. |
| Guarded TXT-to-PDF revision | Authenticate `preflight --format-transition txt-to-pdf`, explicitly preview the prepared PDF, then confirm both upload and format transition. Native v2 requires one scheduled, active unshared TXT at `00`–`98`. | Existing canonical document/link and old TXT are preserved. `guarded-reconcile` verifies both explicit revisions and the current unversioned PDF through GETs. |
| Native-only Minutes evidence | PDF proof used one authenticated native POST per disposable fixture. Earlier Markdown native proof also exercised shared revision and two replacement paths. | A shared native revision can advance other sessions. Replacement may relink other sessions or reuse an interim identity. Those paths need their own approved mapper scope and qualification. |
| Broader Minutes impact plans | `minutes impact-plan` accepts a bound upload plan and explicit `shared-revise`, `replace` or `format-change`. Authenticated GETs observe actual account, existing documents, owners, revisions, links, and native-form visibility. | Private review evidence only. Replacement candidates are a bounded existing namespace inventory. No receipt authorizes or enables execution. |
| Recording create and correction | `recording target-check` uses anonymous GETs. Creation preflight and exact-ID correction planning use authenticated GETs. `recording create --confirm-create` and `recording correct --confirm-correction` are separate writes. | Durable attempt records and GET-only `reconcile` or `correction-reconcile`. Corrections preserve native identity, associations and history, and refuse shared or foreign records. |

See [Minutes form findings](minutes-upload-workflow.md),
[confirmed Minutes limits](minutes-upload.md),
[native PDF proof and tested pins](coordination-26-09-status.md),
[slide revision verification](revision-adapter.md), and
[recording correction limits](recording-corrections.md).
