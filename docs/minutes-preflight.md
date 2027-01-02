# Authenticated Minutes preflight checkpoint

December 31, 2026 historical checkpoint for TODO 016. TODO 024 also
qualified initial PDF preflight on the pinned fork. TODO 025 qualifies
same-format PDF revisions and TXT preflight. See the
[current coordination status](coordination-26-09-status.md).

`dtmap minutes preflight` is now qualified against the actual disposable
Datatracker at `c621538`, not only fixture responses. The run passed 34 checks
with 154 mapper GETs and zero mapper POSTs, covering the authorized chair,
saved/explicit sessions, shared scope, private receipts, unprivileged/expired
accounts, cancellation, cutoff, and stale revisions/links. The installed
`bin/dtmap` is updated to the tested preflight build. Confirmed submission is now available separately; preflight itself still never
submits or approves Minutes.

```sh
dtmap minutes preflight \
  --plan /work/proposal/minutes-upload-plan.json \
  --output-dir /work/new-minutes-preflight
```

An optional `--cookie-jar PRIVATE-FILE` selects an explicit private Netscape
cookie file. Otherwise the command uses the existing saved login for the exact
origin in the plan. It does not prompt for a password, create an account, change
roles, sign in automatically, or persist changed cookies.

## Implemented checks

1. Read one bounded private upload plan with strict JSON decoding. Revalidate
   its prepared Markdown/PDF/TXT or received immutable Markdown snapshot and source/import
   provenance. Reject altered routes, capability flags or input bindings.
2. Reserve a new private output directory outside the source, input bundles and
   saved upload-plan directory. Refuse existing output before contacting a server.
3. GET the account profile using the saved session. Require HTTP 200 and
   `X-Datatracker-Is-Authenticated: yes`. Parse the account username and Person
   name from the account form. Resolve that exact name to one linked Person
   through the existing API; ambiguous names are refused rather than guessed.
   The API does not publish `UserResource` and returns an empty user reference.
   Resolution uses the authenticated profile and its unique exact-name Person
   match, rather than requiring a fabricated user URL.
4. Recheck session → meeting/group and the current Minutes document, stored
   bytes and every linked session against the saved proposal. Refuse stale plans.
5. GET the actual session Minutes form with the authenticated session. Require
   one multipart upload form at the intended route, one file control, one CSRF
   control and only the supported optional session/scope controls. Record the
   presence of CSRF without saving its token or the raw form.
6. Recheck the actor, target/current Minutes and unchanged local plan afterward.
   Preserve shared/content/format blockers. Never choose replacement or propose
   additional sessions merely because a form checkbox was initially checked.

No POST operation exists in this preflight. The new `permissions_checked` flag
means the account could read the supported upload form at observation time.
It does not guarantee that a future POST will still be authorized or that the
file will pass all server-side validation.
PDF and TXT preflight require the plan to describe an empty session or one
unshared same-format current document. The receipt binds the original plan
hash. The readable report includes the selected format, artifact hash and
proposed revision.

## Private receipt

Successful preflight writes only `minutes-preflight.json` and
`minutes-preflight.md`, with directory mode 0700 and file mode 0600. The original
plan and cookie file remain unchanged. The receipt binds the original plan's
SHA-256 and records the observed actor, current material and form structure.

`authenticated`, `actor_verified`, and `permissions_checked` become true only
after these implemented checks succeed. Fresh records now set `upload_implemented: true` for the separate command;
`eligible_for_upload`, `server_mutation_attempted`, and `team_approval_verified`
remain false. Historical capability snapshots are retained unchanged. No cookie value, cookie-file path, password, CSRF token or raw
account page is retained. Actor/account details are private operation evidence.

All observations can expire. A concurrent revision, role change, session
cancellation, cutoff or expired login can invalidate the receipt immediately.
They must be checked again before a future separately confirmed submission.
The actual server account, not the source author or presenter, will own the
submission event.

## Verification

The earlier [checkpoint record](evidence/minutes-preflight-verification.json)
preserves last night's unit-only result. The new
[qualification record](evidence/minutes-preflight-qualification.json) binds this
candidate's sources and binary to the checks and cleanup. The
[actual-application observations](evidence/minutes-preflight-django.json) list
all 34 checks, including the nine existing public-plan checks.

The initial actual-application attempt refused the chair because the candidate
incorrectly required a published user-resource URL. An isolated serialization
check confirmed the empty reference; the implementation and regression fixture
now reflect that observed contract. The original failure is preserved in the
qualification record. It is not counted as a passing run.

Unit fixtures additionally cover ambiguous identities, unsupported controls,
actor/state changes and tampered plans. Full Go, race, vet and build checks
pass. The previous 42 CLI planning checks are retained as a regression.
The actual application run used fictional prepared Markdown; no fresh converter,
live editor, real account or meeting publication was qualified here.

To repeat the actual-application proof, reuse the network-none archived
Datatracker/private-PostgreSQL runtime from
[the workflow probe](minutes-upload-workflow.md). Copy
`scripts/probe-minutes-preflight.py` as `/proof/run_probe.py`,
`scripts/probe-minutes-workflow.py` as `/proof/minutes_workflow_probe.py`, and the
candidate binary as `/proof/dtmap`. Use the existing disposable settings and set
`XDG_CONFIG_HOME=/proof/config`. Require exit 0 and `preflight-results.json` with
34 passing checks. The fixture creates its own private sessions and fictional
setup revisions; only the mapper's observed HTTP traffic is counted, all GET.
Remove the private runtime after preserving the bounded report.

**Next operation:** [explicitly confirmed upload](minutes-upload.md), which
rechecks this observation and writes a durable attempt record before POST.
Shared/replacement scope and unsupported formats remain refused.
