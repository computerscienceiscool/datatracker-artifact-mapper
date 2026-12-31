# Minutes upload workflow: verified behavior and adapter requirements

Mapper local TODO 016 · inspection checkpoint · December 30, 2026.

Five functional Django tests passed against Datatracker revision
`c621538b3203774adab8a202930e237c247ad43c`, using fictional records in
separate application/PostgreSQL containers. Both containers had networking
disabled; their only database connection was a private filesystem socket.
The shared Datatracker checkout, database and services were unchanged.

This document records the original workflow-inspection checkpoint. The later
[confirmed adapter](minutes-upload.md) now implements its initial Markdown scope. Preparing a derivative, freezing an editor snapshot or receiving
that snapshot does not publish Minutes or establish team approval.

## Actual form and effect

The Django route is `ietf.meeting.views.upload_session_minutes`:

```text
GET  /meeting/{meeting}/session/{session_id}/minutes
POST /meeting/{meeting}/session/{session_id}/minutes
```

GET supplies the multipart form and CSRF token. POST accepts the `file` field,
optional `apply_to_sessions` and, for shared materials, `scope`. A successful
upload returns 302 to the session page. The redirect alone is insufficient
proof: the client must fetch the saved document, revision and file afterward.

The upload immediately creates **active Minutes** or revises existing Minutes.
It does not create the pending slide proposal used by the slides adapter.
Publication through this form says nothing about the team's acceptance of the
content or the proposed approval of minutes at the following meeting.

## Observed results

| Check | Functional result | Consequence for the mapper |
|---|---|---|
| First upload and correction | Initial revision `00`, then `01`, same document ID/name; original file bytes remained retrievable. One session-material link remained. | Revise the existing Minutes document and preserve its identity/history. |
| Operation attribution | The revision event named the signed-in chair's Person record. | Keep the real acting account in server history; source participants are separate evidence. |
| CSRF and permissions | Missing CSRF was rejected. An unprivileged signed-in person received 403 on GET and a CSRF-valid POST; an anonymous GET received 403. | Use the existing authenticated form and CSRF checks. Do not grant roles automatically. |
| Cutoff and canceled session | A chair received 403 after the materials cutoff and for a canceled session. | Preserve server access rules. Inspect applicability without promising that a login is enough. |
| Identical retry | Reposting the same bytes with the same `Idempotency-Key` header created revision `02`. | Never automatically repeat an uncertain Minutes POST using the editor import's retry rules. |
| Wrong meeting URL segment | Correct session ID with meeting `999999` still updated that session to revision `03`. | Independently verify session → meeting → group; do not treat the form URL as that verification. |
| Shared revision | Two sessions shared one document. `scope=revise` advanced both session links to `01`. | Show every affected session, including links not checked in the current form. |
| Group-wide replacement | `scope=replace` created a distinct document at `00` for the target and preserved the shared `01` document for the other session. | Replacement is a different operation, not an ordinary revision. |
| Interim replacement | Replacing a shared interim document reused its owning session's document at `01` and relinked the other session to a copy preserving the old bytes. | Never promise that replacement always creates a new document or preserves all associations. |
| Markdown LF / CRLF | Both fictional UTF-8 fixtures were stored byte for byte. | Record the exact selected artifact and verify stored bytes. This is not a general promise for every input. |
| UTF-8 BOM | The server removed the three-byte BOM. | Exact input/storage hashes can differ even for valid text. |
| HTML | The benign 69-byte input became 25 bytes after sanitization. | HTML needs an explicit normalization contract before exact-byte upload verification. |

The permission results describe the tested chair and unprivileged accounts,
not an exhaustive role matrix. Source inspection separately shows the
Secretariat cutoff exception and rejection of rescheduled/inactive sessions;
those exceptions were not exercised by this probe. PDF upload, text-file
upload, arbitrary encodings, attachments and all deployment configurations
remain unqualified here. Existing derivative preparation support is unchanged.

The probe verifies old content with Datatracker's `retrieve_bytes()` storage
function. It does not claim a separate browser/download-route test for every
revision or MIME type.

## Source locations at the pinned revision

Paths below are relative to the Datatracker repository, not this mapper.

| Path | Relevant implementation |
|---|---|
| `ietf/meeting/urls.py` | Session Minutes upload route. |
| `ietf/meeting/views.py`, `upload_session_minutes` | Permission/cutoff/inactive checks, form processing and immediate upload redirect. The meeting URL segment is redundant. |
| `ietf/meeting/forms.py`, `UploadMinutesForm` and `ApplyToSessionsFormMixin` | File/UTF-8 validation, optional extra sessions and revise/replace controls. |
| `ietf/meeting/utils.py`, `save_session_minutes_revision` | Revision allocation, active state, actual-actor event and history. |
| `ietf/meeting/utils.py`, `link_material_to_sessions` | Revision propagation to existing linked sessions. |
| `ietf/meeting/utils.py`, `reclaim_material_name` | Session-name reuse, copies and relinking during replacement. |
| `ietf/meeting/utils.py`, `handle_upload_file` | Stored bytes, HTML sanitization and material file handling. |
| `ietf/utils/validators.py`, `validate_utf8_text` | UTF-8 validation and BOM removal. |

## Proposed first uploader boundary

These are implementation recommendations derived from the findings, not
implemented commands or a new team policy.

1. Build a read-only, reviewable upload plan for one explicitly mapped existing
   group/meeting/session. Accept either a revalidated prepared derivative or a
   verified received-snapshot receipt. Require one explicit publication format;
   do not infer it from availability or the live editor.
2. Start execution qualification with non-BOM UTF-8 Markdown, which matches the
   received snapshot contract and the tested exact-byte path. Keep other
   formats visibly unsupported by that adapter until separately qualified.
   Do not silently transform or substitute an artifact.
3. Resolve the target online and bind group, meeting, session, current Minutes
   ID/name/revision, stored hash and linked-session set in the plan. Record
   permissions/form controls separately from document content. Show the acting
   account and that submission immediately changes active Minutes.
4. Keep initial execution to creation or ordinary revision for an unshared
   Minutes document. Report shared targets as requiring separately reviewed
   scope support. Never silently choose `replace` or add other sessions.
5. Revalidate source/provenance and current target immediately before a
   separately confirmed POST. A client-side stale-state check still has a race
   after its final GET: the inspected form exposes no checked revision token.
   Do not claim atomic protection against concurrent editors. A server contract
   change, if needed, is a separate implementation decision.
6. Save a private durable attempt record before POST. After response or network
   uncertainty, reconcile document identity, before/after revisions, actor,
   associations and stored hash. If attribution or outcome is ambiguous, stop
   for review. A second POST is not a safe recovery default; the server ignored
   the retry header in this probe.
7. After verified success, retain the selected input/provenance, actual stored
   bytes/hash, canonical document link, revision and original-revision evidence.
   Keep team approval, MCP numbering, migration, deployment and role assignment
   outside the uploader.

**Planning slice delivered:** [GET-only upload plans](minutes-upload-plan.md)
now cover prepared Markdown and received immutable snapshots. Authenticated
submission is now the [separately confirmed adapter](minutes-upload.md).

## Proof files and reproduction

- [Machine-readable observations](evidence/minutes-workflow-results.json)
- [Revision, image, setup history and source hashes](evidence/minutes-workflow-verification.json)
- [Probe source](../scripts/probe-minutes-workflow.py)
- [Disposable settings](../scripts/fixtures/minutes-workflow-settings.py)

The probe is not a production CLI. Its bootstrap deliberately requires
`DTMAP_DISPOSABLE_PROBE=1`, settings module `dtmap_settings`, database socket
`/proof/socket` and test database `test_dtmap_minutes_jaicrm67`. It creates and
drops that test database. Run it only in a disposable runtime meeting those
guards; never point it at a shared database or supply production credentials.

Reproduction procedure (requires the recorded cached application image and
`postgres:17-alpine`; no dependency download is needed):

1. Create a private temporary directory with `code`, `socket`, `home`, `tmp`
   subdirectories. Permit socket-directory access to the container's PostgreSQL
   user while keeping the enclosing directory private. Extract `git archive
   c621538b3203774adab8a202930e237c247ad43c` from Datatracker into `code`.
2. Create only the archived `code/ietf/settings_local.py` with a fictional
   `SECRET_KEY`, `SERVER_MODE="test"` and `TEST_CODE_COVERAGE_CHECKER=None`.
   Copy the linked disposable settings to the temporary root as
   `dtmap_settings.py`, and the probe as `run_probe.py`.
3. Start a uniquely named `postgres:17-alpine` container with `--network none`,
   a tmpfs `/var/lib/postgresql/data`, and the socket directory mounted at
   `/fixture-socket`. Set `POSTGRES_USER=dtmap_fixture`,
   `POSTGRES_DB=dtmap_fixture`, and a fictional fixture password matching the
   linked settings. Pass `postgres -c
   unix_socket_directories=/var/run/postgresql,/fixture-socket -c
   listen_addresses= -c shared_buffers=32MB`. Publish no ports.
4. Wait for `pg_isready -h /fixture-socket -U dtmap_fixture -d dtmap_fixture`.
   In this private container only, create `citext`, `hstore` and `pg_trgm`
   extensions in `template1` before Django creates its test database.
5. Start the cached application image with `--rm --network none --entrypoint
   python3 --user 1000:1000`. Mount archived `code` read-only at `/code` and
   the private root at `/proof`; use working directory `/code`.
   Set `PYTHONDONTWRITEBYTECODE=1`,
   `PYTHONPATH=/proof:/code:/code/ietf:/home/dev/.local/lib/python3.12/site-packages`,
   `HOME=/proof/home`, `TMPDIR=/proof/tmp`,
   `DJANGO_SETTINGS_MODULE=dtmap_settings`, `DTMAP_DISPOSABLE_PROBE=1`.
   Execute `/proof/run_probe.py`.
6. Require exit 0 and `results.json` reporting five successful tests. Preserve
   bounded observations and source/image hashes, then remove only the two
   fixture containers and their private directory. Verify their absence and
   that the shared Datatracker working tree is unchanged.

Early bootstrap attempts failed on package/settings initialization, database
socket initialization, missing database extensions and an unredirected material
path. A probe helper also collided with a base-test attribute. These were
test-runtime/probe corrections, not Datatracker fixes. An initial assertion
that every replacement creates a new document was wrong for interim Minutes;
the final probe separately verifies both observed naming cases. No failed
attempt is presented as a successful functional proof.
