# Separate pending-slide approval adapter — implemented contract

**Status:** Implemented for the bounded new-deck/single-session scope in mapper
TODO 008. The existing `dtmap upload` still creates pending proposals only.
This contract does not approve real MCP summaries or authorize live publication.

## Why approval needs its own plan

In the inspected local Datatracker fork, approving a proposal can create a new
slide Document or make the proposal a new revision of an existing Document.
A same-name/title collision can select an existing deck even when the proposal
originally had no Document. An explicit pending revision may have become older
than the current file. The existing form warns about these cases; its POST does
not take an expected-current-revision precondition.

This behavior comes from `ietf/meeting/views.py` (`ApproveSlidesForm`,
`approve_proposed_slides`, and `upload_session_slides`),
`ietf/meeting/utils.py` (`material_document_name` and the slide linking helpers),
and `ietf/meeting/models.py` (`SlideSubmission.approve` / `_resolve`) in the
inspected checkout. It is a local-fork contract, not a claim about every
upstream Datatracker version.

## Initial scope

Implement approval of one pending **new** deck into exactly the reviewed
owning session. Keep title unchanged. Refuse explicit revisions, collisions,
extra requested/linked sessions, expired/resolved proposals, ambiguous forms,
and unsupported identity responses. Active-file revisions need their own
future plan showing old/new revision and every affected session.

Do not expand the existing uploader's default behavior, use upload's `approved`
checkbox, or combine approval with abstract updates. Continue to require the
unchanged eligible source submission plan. Source summary review and permission
to publish a slide file remain distinct concepts; the tool does not manufacture
either approval.

## Commands

```sh
dtmap approval-plan \
  --plan /path/to/submission-plan.json \
  --upload-result /path/to/upload-result.json \
  --cookie-jar /path/to/private-auth.cookies \
  --output-dir /tmp/new-approval-plan

# Review approval-plan.md and the exact staged PDF before publishing.
dtmap approve \
  --plan /tmp/new-approval-plan/approval-plan.json \
  --cookie-jar /path/to/private-auth.cookies \
  --confirm-publication
```

`approval-plan` must perform GET requests only. JSON/Markdown output must show
proposal ID/URL, owning group, meeting, exact session, staged-file hash/size,
unchanged title, expected new canonical document name, revision 00, and the
public-reader result to verify. State clearly that approval changes publication
status. Require a new private output directory outside inputs.

## Preflight and one POST

1. Strictly read and revalidate the source plan and successful pending-upload
   receipt. Reject inconsistent target/title/hash/proposal ID/URL or tampered
   metadata before authentication/network. Reuse credential redaction and the
   loopback-only transport; never follow redirects or use proxies automatically.
2. Verify session/meeting/group identity independently of route text. The
   installed approval view looks up a proposal by ID; do not assume putting an
   expected meeting number in its URL validates that relationship.
3. Verify proposal identity/title, staged bytes, pending manager form, and
   publication scope using only fields/forms actually exposed by the installed
   version. The verified `SlideSubmissionResource` response has filename, id,
   resolved, resource_uri, session, submitter, time, and title. It lacks status,
   doc, and requested sessions; do not invent those fields. Use the tested
   manager/status views and subsequent published-document checks.
4. Obtain the current CSRF token/cookie from the manager form. The ordinary
   installed approval form has title, CSRF, Approve/Decline buttons, and
   conditionally session checkboxes. Unsupported or ambiguous form shapes stop.
   Never choose every offered session by default. For this initial single-session
   scope, refuse an expanded scope rather than silently narrowing someone's
   proposal or guessing.
5. Validate the server-computed candidate document name against the staging
   filename and explicit proposal ID; do not reproduce title-slug rules by
   guesswork. Check for existing candidate documents and all revision/collision
   warnings immediately before POST. Refuse existing targets in initial scope.
6. Recheck the source and proposed target against the reviewed approval plan.
   Save a durable private pre-POST checkpoint. Send exactly one multipart POST
   to `/meeting/<meeting>/slidesubmission/<id>` with unchanged title,
   `csrfmiddlewaretoken`, and `approve=approve`. Do not send decline, file,
   abstract, or upload-form approval fields. Include session only if a separately
   tested supported form requires that exact reviewed single session.
7. Require the expected same-origin session-page redirect. Verify the proposal's
   resolved approval view and its linked canonical slide Document, published
   revision, unchanged title/group, selected session association, and bytes.
   Test a signed-out file download and report that observed access. After
   approval the staging file is removed, so verify published bytes instead.
8. Save a receipt with observed Document ID/name/URL, proposal ID, revision,
   file hash, HTTP status, verification results, and classification. Preserve
   uncertainty after any attempted POST and never retry automatically. Block
   existing result files or an in-progress marker in the same plan directory.
   This is not deduplication across newly generated plans.

Use `published` only after the required checks succeed. A 200 status/form alone
is not success; an already-resolved proposal must not be treated as a newly
performed approval. Do not log raw responses, email addresses, cookies, or CSRF.

## Limits to disclose

The form has no atomic create-if-absent or expected-revision check. Another
editor can create/revise a candidate between preflight and POST. Client checks
cannot guarantee a transaction. Initial scope must require coordinated edits
and detect/report any unexpected resulting revision instead of claiming it
prevented the change. Do not modify Datatracker to conceal this limitation.
Legacy read resources may be cached; corroborate current document/form state
where available and describe the remaining freshness boundary.

Approval can trigger the platform's normal email, material-resolution,
post-processing, and integration work. Keep these mocked/disabled in disposable
verification; don't claim the real deployment has no side effects. Do not
attempt live MCP 503 approval as part of this implementation test.

## Required tests and evidence

- A submitter without management permission can get a 200 status-only response
  even after POST; assert unchanged pending state rather than demanding 403.
  An unrelated user receives 403. Neither outcome is publication.
- Source and receipt tampering, unreviewed summaries, changed local/staged bytes,
  wrong proposal/session/meeting, missing cookies/CSRF, participant permissions,
  login redirects, unsupported fields, and multi-session ambiguity: no POST.
- New single deck: exactly one POST, approved proposal, new revision 00 Document,
  exact staged-to-published bytes, intended session, and signed-out download.
- Two decks: distinct documents; approving one preserves the other and minutes.
- Existing document/title collision, explicit pending revision, or intervening
  newer revision: refuse the initial new-deck command before POST.
- Already resolved or repeated invocation: no extra publication/revision.
- Unexpected redirect, server error, response loss, wrong published title/bytes
  or revision: uncertainty receipt and no automatic retry.
- Disposable integration through the actual adapter CLI and authenticated HTTP,
  including fixture/database/file/cookie cleanup. Platform-only Django test-client
  proof is useful research but is not proof that a mapper approval command works.


## Platform research proof

[Verified findings, runner, results, and source fingerprints](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-slide-publication-findings.md).
Four scenario groups passed in a disposable database, with preserved controls,
old-file downloads, and cleanup. That earlier platform-only proof is distinct
from the subsequently implemented adapter and its real CLI integration.

[Adapter implementation proof](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-artifact-approval-proof.md).
