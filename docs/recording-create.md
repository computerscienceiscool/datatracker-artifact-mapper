# Confirmed recording-reference creation and recovery

Mapper local TODO 020 implements the native account-based recording form.
This stores a **title and HTTP/HTTPS link**. It captures, uploads and downloads
no media. The shared application and real meeting records are outside the tests.
Creation/reconciliation are currently qualified on Linux only.

## Use the reviewed workflow

1. Prepare explicit standalone intent using `recording plan` as described in
   [the offline contract](recording-plan.md).
2. Run `recording preflight` and read its private Markdown/JSON review. It now
   includes `proposed_form` with the exact title and URL, group, meeting, session,
   local origin and actual signed-in Person/account. Values in Markdown are
   quoted JSON strings; this keeps arbitrary text inert and preserves escaping.
3. Confirm one immediate creation:

   ```sh
   ./bin/dtmap recording create \
     --preflight /private/checks/reviewed/recording-preflight.json \
     --confirm-create
   ```

   Use the origin-specific saved login or add `--cookie-jar PRIVATE-FILE`.
   Creating a reference makes it active in the local Datatracker immediately.
   This confirmation is the operator's instruction, not inferred team approval.
4. If the response is uncertain, inspect the receipt and use GET-only recovery:

   ```sh
   ./bin/dtmap recording reconcile \
     --plan /private/plans/original/recording-plan.json
   ```

   The original signed-in account is required; `--cookie-jar` is also available.
   Keep the original source, offline plan, preflight and attempt together.

An older TODO 019 preflight that lacks `proposed_form` cannot authorize creation.
Generate and review a new preflight from the unchanged offline plan. Neither the
offline plan nor a preflight is rewritten to make its capability/approval flags
true. Those files describe their own preparation/GET-only command scopes.

## Submission boundaries

- Require `--preflight` and `--confirm-create` before opening an account.
- Strictly reload the private preflight and hash-bound source/plan. Acquire a
  nonblocking kernel lock on the original offline-plan directory. Refuse an
  existing attempt, including a partial marker left by a crash.
- Repeat the authenticated Person, exact target, full recording references and
  native create-form checks. Any difference from the reviewed observations
  requires another reviewed preflight. Refuse an existing exact title/URL match,
  including a foreign-owned reference; never choose an edit target by title.
- Fetch the current CSRF control into memory, then revalidate source/plan and
  preflight binding again. Submit only `title`, `url` and `csrfmiddlewaretoken`
  to the same native route with the current cookie, Origin and Referer.
- Before POST, exclusively create and fsync `recording-create-attempt.json` and
  its parent directory. Set `state: uncertain` and `post_may_have_occurred: true`
  conservatively before sending. A crash before the network call can therefore
  leave uncertainty. The attempt is never deleted to enable another submission.
- Send at most one POST. The client refuses redirects, proxies and non-loopback
  addresses. `GetBody` is cleared to prevent automatic replay of the form.

The marker and lock prevent repeat/concurrent submissions for that retained
plan directory. They are **not global server idempotency**: copied/new plans,
other tools and simultaneous same-account activity remain outside that lock.
Do not copy/re-plan an unresolved intent to bypass the marker. Identical earlier
references are refused, but a concurrent server transaction is not prevented.

## What counts as a verified observed outcome

The current target must agree with review. All earlier associations and their
metadata must remain unchanged, with exactly one new association. The new record
must have the exact reviewed title and URL, target-group ownership, a distinct
document ID/name, active state and initial document/association revision `00`.
Its unique initial revision event must identify the actual confirmed Person and
document. The native API serializes event times to whole seconds (`ietf/api/__init__.py`,
`Serializer.format_datetime`). Creation history before the attempt's whole-second
floor is refused. Ordering within that second cannot be established, and clock
differences may leave uncertainty; this is not a request-causality guarantee.

The target and reference set are read again before accepting the observation.
This is consistent observed evidence, not an atomic snapshot, transaction
receipt or proof against another simultaneous identical action by that account.
A non-success HTTP response is left uncertain until explicit reconciliation.

`reconcile` only makes GETs. It never retries creation, including when there is
no new record. Missing, changed, deleted, ambiguous or unavailable data remains
unresolved. Even a rejected request is not an instruction to delete the marker
and retry. Reconciliation saves the latest outcome and keeps the first matching
observation in `verified_outcome` if later data changes.

## Private receipts and exit codes

The original private offline-plan directory contains mode-0600:

- `recording-create-attempt.json` — authoritative durable attempt.
- `recording-create-result.json` — derived current receipt.
- `recording-create-result.md` — human-readable evidence.

The empty private `.recording-create.lock` remains after the operation; the
kernel lock ends when the process closes it. Existing unsafe state/report paths
are refused. Replacements use temporary files, fsync and rename. If a derived
receipt cannot be saved, preserve the authoritative attempt and reconcile.
Reports contain account identity, local paths and recording metadata; keep them
private. No cookie value, cookie-file path, CSRF value, raw form, password or raw
HTTP response body is saved. Media and team-approval verification stay false.

Exit 0 means a verified current observed outcome (or help). Exit 2 means a local
or fresh-check refusal before submission/reconciliation could proceed. Exit 4
means an attempt exists but its current outcome or receipt needs attention.
When available, stdout contains attempt/receipt/report paths plus state and
verification; stderr contains a bounded explanation, not credentials.

Implementation: `internal/upload/recording_submit.go`, Linux/other lock files,
and `cmd/dtmap/recording_submit.go`. The shared recording access observer keeps
preflight and submission checks aligned. Existing private JSON/state and HTTP
helpers are reused without changing Minutes submission behavior.

## Qualification

Native Go regressions cover one-attempt submission, dropped and rejected
responses, ambiguity, wrong URL/actor/state/time, changed earlier references,
concurrent lock refusal, source/review changes and private receipt handling.
The actual-form runner is:

```sh
bash scripts/run-recording-create-django.sh /absolute/path/to/dtmap
```

It archives Datatracker `dc80ea9dd0847da0eedc375bed22884a6439379f` and uses cached
images with a private PostgreSQL database, private Unix socket and no-network
containers. Fictional native creates are verified independently. One response
connection is deliberately shut down after the native view commits, proving
GET-only recovery without a second POST. Another request is rejected before
creation, proving absence is not permission to retry. Extra fictional state is
then introduced to check ambiguity and retained first verification.

The runner removes its containers and leaves one private result directory for
sanitized evidence collection and explicit cleanup. It never starts the shared
app or selects its database. See
[evidence/recording-create-django.json](evidence/recording-create-django.json),
[evidence/recording-create-verification.json](evidence/recording-create-verification.json)
and [offline regression](evidence/recording-create-offline-regression.json).
Assistant qualification is not JJ's review or reproduction.

Exact-ID [corrections](recording-corrections.md) are a separate implemented
workflow. Recording capture/hosting, media privacy/content review,
consent/retention policy, team publication decisions and a Workslides producer
contract remain separate work. No deployment is performed by this feature.

Final qualification: **61 native assertions / 224 GETs / 3 controlled POSTs /
zero media requests**. Two POSTs created fictional native references and one
was fixture-rejected; recovery never repeated a POST. Full Go, race, vet, build,
and all 59 offline regression checks passed. The exact native-qualified binary
is installed. Private containers, runtimes and cache were removed, and the
shared app remained stopped. Earlier report-encoding and overly precise timing
refusals are preserved in the verification record.
