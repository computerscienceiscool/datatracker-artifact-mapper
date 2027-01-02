# Confirmed Minutes upload and reconciliation

Mapper local TODO 016 covers unshared Markdown. TODO 024 added initial PDF
creation. TODO 025 added same-format PDF revisions and single-session TXT.

`dtmap minutes upload` submits one explicitly confirmed Minutes creation or
revision through Datatracker's existing authenticated form. It immediately
changes active Minutes. It does not approve the content on behalf of the team,
assign MCP numbers, change authors, grant roles, migrate an archive or deploy
anything. Datatracker source and access rules are unchanged.

## Which file goes to which command?

| File | Created by | Used for |
|---|---|---|
| `prepared/minutes-plan.json` | `minutes plan` | Source, conversion and target-map provenance. |
| `proposed/minutes-upload-plan.json` | `minutes upload-plan` | The selected artifact and observed current target/revision. Keep this path for recovery. |
| `checked/minutes-preflight.json` | `minutes preflight` | Reviewed account/Person/form observation. Supply this to upload. |
| `proposed/minutes-upload-attempt.json` | `minutes upload` | Durable one-attempt journal. Never delete it to try again. |

An immutable editor snapshot can replace the prepared derivative input to
`upload-plan`; see [snapshot receipt intake](editor-snapshot-receive.md).
The upload itself consumes the bound preflight, not live editor text.

```sh
./bin/dtmap minutes preflight \
  --plan /work/proposed/minutes-upload-plan.json \
  --output-dir /work/checked

# Review the plan, preflight, selected content and intended public visibility.
./bin/dtmap minutes upload \
  --preflight /work/checked/minutes-preflight.json \
  --confirm-upload
```

Use the existing `dtmap login` session for the exact loopback origin in the
plan, or add `--cookie-jar PRIVATE-FILE` to preflight/upload. No credentials
appear in flags, receipts or logs. The actual signed-in account, not a guessed
source author, is verified against the server's revision event after upload.

## Supported scope

- One existing mapped group, meeting and session at an explicit loopback origin.
- One explicitly selected standalone UTF-8 Markdown artifact, without a BOM or
  NUL, up to 4 MiB. Original LF/CRLF bytes are retained.
- Creation at `00`, or a new revision of the session's existing unshared `.md`
  Minutes. Revision preserves document ID/name, canonical URL and previous file.
- For PDF or TXT, use the prepared derivative bundle and select
  `--publish-minutes-format pdf` or `--publish-minutes-format text` on
  `minutes upload-plan`. Both are standalone files up to 4 MiB.
  PDF begins with `%PDF-`. TXT is nonempty UTF-8 without BOM/NUL.
  Both support creation in an empty session or a same-format revision of
  one existing unshared document. A revision preserves identity, association
  and the previous revision's file bytes.
- One session only. Additional form checkboxes are never submitted, even when
  checked by default. Shared/replacement scope, format changes and content/asset
  blockers are refused before POST.
- Linux process locking for the mutation and reconciliation journal.

Use guarded Minutes v1 for standalone HTML/HTM creation and same-extension
revision. [Guarded command sequence and reviewed preview](user-guide.md#guarded-minutes-commands).
Standalone TXT-to-PDF and same-group shared PDF use separate guarded
operations. [TXT-to-PDF](user-guide.md#guarded-txt-to-pdf-revision) and
[shared PDF](user-guide.md#guarded-shared-pdf-revision) describe their
confirmation and recovery steps. Conversion fidelity and privacy still need
the team's normal review.

## Fresh checks and the one-POST boundary

Upload rereads the private preflight and original plan with strict bounded JSON
validation. It rechecks the complete source/catalog/map/derivative or snapshot
chain, current target, account/Person, stored file hash, revision, links and form.
The acting account and supported form must still match the reviewed preflight.
Expired access, role changes, cutoff or canceled sessions are refused by the
existing server checks. Confirmation is required before any network operation
by this command.

The original upload-plan directory must be private (0700). The command takes an
exclusive nonblocking kernel lock there, then writes and syncs
`minutes-upload-attempt.json` and its directory **before** calling POST. A
partial or complete existing attempt blocks every later POST for that plan,
including through a different preflight receipt. The empty `.minutes-upload.lock`
file remains after process exit; the kernel releases its lock automatically.

Only the `file` and transient `csrfmiddlewaretoken` multipart fields are sent.
The Markdown part is `minutes.md` with `text/plain`. The PDF part is
`minutes.pdf` with `application/pdf`. The TXT part is `minutes.txt` with
`text/plain`. Immediate PDF and TXT verification requires the redirect to
the intended session. The
bounded loopback client disables proxies and redirects. The request has no
replay body and no idempotency header: the server does not deduplicate this
form. No automatic application retry exists.

This is one-attempt protection for the retained plan directory, not global
server idempotency. Independently created/copied plans, manual state deletion
or another client can bypass that local coordination. Concurrent server edits
can still occur after the last GET. Matching evidence is an observation, not a
causal server receipt proving which same-account client caused it.

## Before/after evidence

A successful result verifies:

1. The exact expected next revision and selected SHA-256/byte count.
2. The original document ID/name for a revision, with one intended session link.
3. The previous revision's original bytes, when there was a previous material.
4. The active current state from the document JSON.
5. One unambiguous new-revision event naming the expected document, revision
   and actual acting Person, with a valid server timestamp.

Private `minutes-upload-result.json` and `minutes-upload-result.md` are written
beside the authoritative attempt journal, all mode 0600. No cookie, password,
CSRF token, raw form or submitted Markdown text is copied into these receipts.
The input artifact remains in its original private bundle. The first successful
observation is retained as `verified_outcome`, even if a later check differs.

New preparation/observation records report `upload_implemented: true` because
the separate command exists. They remain `eligible_for_upload: false` and do
not submit anything. Known historical records with the earlier capability
snapshot are accepted only after current validation; they are not rewritten.

## If the result is uncertain

```sh
./bin/dtmap minutes reconcile \
  --plan /work/proposed/minutes-upload-plan.json
```

Supply the **original upload plan**, not the preparation plan or preflight.
Reconciliation reads public state using GET only and needs no login. It cannot
submit or retry an upload. Preserve the original source/provenance files,
preflight, plan and attempt journal unchanged; current readers require that
retained chain. If it is missing/changed, restore the preserved inputs or review
the server manually rather than edit/delete the journal.

| Observation | Meaning |
|---|---|
| `verified` | Expected revision, exact bytes, single link, active state and actor match. |
| `not-observed` | The old state is still visible. A delayed request may still complete; another POST is not safe. |
| `needs-review` | Revision, identity, bytes, links, old file or actor differs. Retain the evidence and investigate. |
| `unavailable` | State could not be read completely. This does not prove that upload failed. |

Even a crash before the request actually starts can leave an armed journal.
That conservative uncertainty is intentional. Reconciliation never reopens
that intent for automatic retry. A verified upload followed by a later document
change retains its earlier proof while reporting the latest mismatch.

Exit 0 means verified publication/reconciliation. Exit 2 means an input,
confirmation, precheck, lock or duplicate-attempt refusal. Exit 4 means a POST
may have occurred, the state remains unresolved, or result output could not
be completed. When available, stdout gives the saved evidence paths even on
exit 4; diagnostics stay on stderr. An attempt marker remains authoritative
if writing a convenience receipt/report fails.

## Qualification

[Actual Datatracker observations](evidence/minutes-submit-django.json) record
52 checks against pinned `c621538`, private PostgreSQL and actual material
storage. Three fictional mapper POSTs exercised creation, revision and
reconciliation after a response failure following the actual backend commit.
The WSGI fixture substituted HTTP 503 for the successful redirect; it did not
change Datatracker source. The same run checked missing confirmation, stale
plans, shared scope, revoked role, durable markers and duplicate refusals.

Unit regressions separately cover a dropped TCP response, overlapping upload
process intent, unavailable/unchanged/divergent state, wrong actor, modified old
file, a blocked journal write, historical plans and retained first verification.
Full commands, source/binary hashes and cleanup are in the
[verification record](evidence/minutes-submit-verification.json).

TODO 024 exercised the compiled PDF adapter on the pinned current
Datatracker fork. The fixture verified initial creation and the
GET-only recovery of a committed creation whose success response was
replaced by HTTP 503. The Go fixtures also exercised a dropped TCP response.
See [the current qualification evidence](coordination-26-09-status.md).

TODO 025 verified compiled PDF and TXT creation and same-format revision,
including the original association, actor and old/new downloads. The fixture
also recovered a committed PDF revision whose response was replaced by
HTTP 503. See [proposed broader write guards](minutes-broader-write-contract.md).

The new proof used fictional prepared Markdown, not a real MCP archive or new
converter/live-editor qualification. Previous editor import/snapshot proofs
remain separate. No real meeting, shared service, team policy or deployment was
changed by qualification.
