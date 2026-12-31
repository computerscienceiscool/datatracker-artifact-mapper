# Authenticated Minutes preflight checkpoint

December 31, 2026 · mapper local TODO 016 remains open.

The source now implements `dtmap minutes preflight`. Focused Go fixtures verify
the account, Person lookup, supported upload form, stale-state checks, private
receipt and GET-only behavior. **Compatibility with the actual Datatracker
profile/API/form has not yet been run for this command.** This is a saved
development checkpoint, not a claim that the upload pipeline is complete.

The existing installed `bin/dtmap` remains the previously qualified upload-plan
build. A candidate containing preflight was compiled for verification, but has
not replaced that installed binary. Build this commit before the next isolated
compatibility run.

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
   its prepared Markdown or received immutable snapshot and source/import
   provenance. Reject altered routes, capability flags or input bindings.
2. Reserve a new private output directory outside the source, input bundles and
   saved upload-plan directory. Refuse existing output before contacting a server.
3. GET the account profile using the saved session. Require HTTP 200 and
   `X-Datatracker-Is-Authenticated: yes`. Parse the account username and Person
   name from the account form. Resolve that exact name to one linked Person
   through the existing API; ambiguous names are refused rather than guessed.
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

## Private receipt

Successful preflight writes only `minutes-preflight.json` and
`minutes-preflight.md`, with directory mode 0700 and file mode 0600. The original
plan and cookie file remain unchanged. The receipt binds the original plan's
SHA-256 and records the observed actor, current material and form structure.

`authenticated`, `actor_verified`, and `permissions_checked` become true only
after these implemented checks succeed. `upload_implemented`,
`eligible_for_upload`, `server_mutation_attempted`, and `team_approval_verified`
remain false. No cookie value, cookie-file path, password, CSRF token or raw
account page is retained. Actor/account details are private operation evidence.

All observations can expire. A concurrent revision, role change, session
cancellation, cutoff or expired login can invalidate the receipt immediately.
They must be checked again before a future separately confirmed submission.
The actual server account, not the source author or presenter, will own the
submission event.

## Verification and stopping point

The [verification record](evidence/minutes-preflight-verification.json) identifies
the tested source, candidate binary, checks, setup corrections and cleanup.
Unit fixtures cover create/revise/shared targets, saved and explicit sessions,
expired authentication, denied forms, ambiguous identities, unsupported form
controls, actor/state changes, tampered plans, private output and absence of
POSTs or credential leakage.

**Next session:** run this exact candidate against a disposable copy of the
actual Datatracker. Verify the account-profile shape and Person reference, an
authorized chair, an unauthorized participant, a canceled session, cutoff,
stale revision/links, and unchanged revision/cookie/source files. Keep all real
meetings and shared services untouched. Then qualify the preflight milestone
before implementing submission or uncertain-POST recovery.
