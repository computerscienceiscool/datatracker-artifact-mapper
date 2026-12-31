# Exact-ID recording-reference corrections

Mapper local TODO 021 changes title/URL metadata on one existing native
recording. It creates no recording or revision and captures/uploads no media.
It requires this fork's exact-ID form; the old order-based video API is never
used. The Document ID is supplied explicitly and never inferred from a title.

## Input and commands

Create private correction intent JSON. This is a **fictional schema example**,
not deployment configuration or a selected meeting:

```json
{
  "schema_version": 1,
  "document_id": "21",
  "title": "Corrected workshop recording",
  "url": "https://media.invalid/corrected.mp4",
  "target": {
    "base_url": "http://127.0.0.1:8000",
    "group": "cswg",
    "meeting": "mcp-fictional",
    "session": "41"
  }
}
```

The bounded strict UTF-8 JSON input requires unique supported fields, a canonical
positive document-ID string, explicit local target, trimmed title up to 255
characters and explicit HTTP/HTTPS URL up to 200 characters without credentials
or controls. It is separate from creation intent. Input hashes bind JSON bytes,
not media content. Keep URL query secrets out of public reports.

```sh
./bin/dtmap recording correction-plan --input /private/input/correction.json \
  --output-dir /private/review/new-correction
./bin/dtmap recording correct --plan /private/review/new-correction/recording-correction-plan.json \
  --confirm-correction
./bin/dtmap recording correction-reconcile \
  --plan /private/review/new-correction/recording-correction-plan.json
```

All three use the origin-specific saved login or optional `--cookie-jar PRIVATE`.
The original account is required for reconciliation. Explicit confirmation is
an instruction for this operation, not a claim of team publication approval.
Linux is the currently qualified platform for the local per-plan kernel lock.

## Review and fresh checks

`correction-plan` uses authenticated GETs only. Its private JSON/Markdown pair
shows exact document/name/link IDs, target, actual corrector, before/after title
and URL, unchanged revision and expected history-event ID. It verifies that the
selected Document ID is an active recording in the exact session and owned by
that group's record. It checks the complete cross-session association list and
refuses every shared record, even within one group, or foreign-owned reference.
A matching title, list order or recipient link is never an edit selector.
The mapper requires complete bounded API lists (at most 100 session associations
or correction-history events); pagination or an exceeded limit is refused.

Native add/edit access, current Person identity, target, reference set, form
controls and history are freshly checked and compared again before writing.
A changed account, source, metadata, sharing or history invalidates review.
The exact original intent is reloaded and hash-checked. The current CSRF token
stays only in memory. All HTTP traffic stays on the explicit loopback origin;
redirects, proxies and media URLs are never followed.

## One correction and recovery

`correct` requires the original correction plan plus `--confirm-correction`.
It acquires `.recording-correction.lock` and durably saves
`recording-correction-attempt.json` before making one POST. Repeated/concurrent
commands cannot post again for that plan directory, including after a crash or
partial response. The native transaction also compares reviewed metadata and
history before applying a change; a race returns 409 without a correction.

The exact Document ID/name, group, revision, session-association ID/revision and
other recording references must remain unchanged. The current metadata and one
native `changed_document` event must contain the exact reviewed before/after
payload, IDs and actual correcting Person. Event identity must follow the
reviewed history head. The original creation history is preserved. Correction
is not erasure: old values, including old URLs, remain in native history.

`correction-reconcile` makes GETs only and never resubmits. A dropped response
can be verified from the same record and matching history. Missing, changed,
ambiguous or inaccessible state remains unresolved. The first verified outcome
is retained if a later edit makes the current result uncertain. The per-plan
marker is not global server idempotency or an atomic observation: copying a
plan or using another tool must not bypass an unresolved attempt.

Mode-0600 result JSON and Markdown sit beside the retained plan. Keep the input,
plan and attempt together. No cookies, cookie path, CSRF value, raw form or raw
HTTP response body is stored. Media/team-approval flags stay false. JSON and
quoted inert Markdown contain private account identity, paths and recording
metadata, so these are private evidence rather than public artifacts.

Exit 0 means a completed plan or verified observed correction (or help).
Exit 2 is a refusal before an operation can proceed. Exit 4 means an attempt
exists and its outcome or derived evidence needs attention. Preserve it and use
GET-only reconciliation; never delete or copy an uncertain attempt to resubmit.

## Implementation and proof

- `internal/recording/correction.go`: standalone strict intent and source binding.
- `internal/upload/recording_correction.go`: exact target/ownership/sharing/form
  checks, review, confirmed correction, event verification and GET-only recovery.
- `internal/upload/recording_correction_lock_*.go`: independent local attempt lock.
- `cmd/dtmap/recording_correction.go`: the three command contracts.
- Datatracker `ietf/meeting/recording_views.py`, route/templates and native tests:
  transaction, expected-state guard and preserved native history. No migration.

The guarded isolated runner uses cached no-network containers and a private
fictional PostgreSQL database. Native correction and existing creation tests run
with model checks retained; deployment-specific environment/patch probes are
excluded. The actual compiled client proof covers duplicate titles, exact IDs,
unchanged revisions/decoys, prior history, foreign/shared refusals, changed or
revoked review, dropped response, concurrent-history conflict, retained first
verification and credential-free private evidence. No shared app is started.

See [native/CLI results](evidence/recording-correction-django.json),
[native test result](evidence/recording-correction-native-tests.json),
[source/build/isolation record](evidence/recording-correction-verification.json),
and [offline regression](evidence/recording-correction-offline-regression.json).
Qualification is assistant work, not JJ's review or reproduction. This is not
a full Datatracker test suite or deployment qualification.

Shared/foreign correction policy, deletion/unpublishing, media hosting/capture,
consent/retention and team publication decisions remain outside this feature.

Final qualification: **26 native tests and 46 compiled CLI/HTTP assertions**,
using 309 GETs and 3 controlled POSTs (two fictional corrections and one native
409 history conflict). Full Go/race/vet/build and 59 offline checks passed.
The exact tested binary is installed; private resources removed; shared app
remained stopped. The native changes require no migration.

Native patch: `3c2e694501f4e159ea3241ed37180eaedce45747` on the user fork branch
`jj/datatracker-grid-editor-integration`. The final runner archives that exact
commit without copying working-tree files. Its five executed native source
files match the qualified candidate hashes; source equivalence and final shell
syntax were verified after pinning.
