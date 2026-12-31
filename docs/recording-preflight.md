# Recording account preflight

Mapper local TODO 019 extends the standalone recording-reference workflow.
It does not require an earlier anonymous target-check receipt: private instances
may return different data to a signed-in account. The unchanged **offline plan**
is the input; every relevant observation is made again under the selected login.

```sh
./bin/dtmap recording preflight \
  --plan /private/plans/recording-plan.json \
  --output-dir /private/checks/new-recording-preflight
```

Use the origin-specific login saved by `dtmap login`, or supply
`--cookie-jar /private/session.cookies` for an existing mode-0600 Netscape jar.
No password is requested or saved by this command. Never commit session files.
The explicit loopback origin comes from the hash-bound offline plan. The HTTP
client refuses proxies, redirects and non-loopback destinations. No media URL
or external document link is followed. HTTP reads may update ordinary server
session/CSRF state; this command issues no POST and changes no recording.

## Checks and implementation

1. Strictly reload the saved offline plan and rebuild its source binding.
   Refuse a changed input, forged plan, existing output or output beneath either
   the intent directory or offline-plan directory before loading credentials.
2. Read the authenticated profile and resolve its exact display name to one
   unique Person through the local API. Ambiguous names are refused. The account
   and Person are observed together; no presenter/author credit is inferred.
3. Verify exact session, meeting and owning-group identities. Read the complete
   recording associations and their document metadata using the current login.
   Preserve foreign ownership and explicit null association revisions; choose no
   record for editing. Refuse incomplete/paginated or incompatible responses.
4. GET the native `/meeting/<meeting>/session/<id>/recordings` page. Require a
   signed-in HTTP 200 and exactly one supported add form: same-route POST,
   title text input (255), URL input (200), required enabled controls and a
   syntactically valid CSRF control. Ignore the separate delete forms. Refuse
   alternate actions, unexpected fields, ambiguous forms and unsupported
   control overrides. Datatracker's generated title default is allowed; it does
   not replace the reviewed title in the unchanged offline plan.
5. Repeat actor, target, full recording metadata and form access observations.
   Refuse changes and revalidate the plan/source again before saving output.

`internal/upload/recording_preflight.go` owns these checks and receipt writing;
`cmd/dtmap/recording_preflight.go` owns CLI parsing. Existing actor resolution,
private saved-session handling and loopback-only HTTP helpers are reused.
`recording_target.go` supplies recording identity/association readers; its
anonymous target-check operation remains separate.

## Output contract

Only paths are printed on stdout: `preflight_json` and `preflight_markdown`.
The fresh directory is mode 0700, with `recording-preflight.json` and
`recording-preflight.md` mode 0600. A refusal exits 2 without success output.
Files record source/plan hashes, exact target and current recording identities,
actual signed-in Person/account, exact `proposed_form` title/URL, supported control names, token-presence
boolean, timestamp, warnings and remaining blockers. JSON includes current
recording titles and URLs as metadata; keep these reports private.

No cookie, credential-file path, CSRF value, raw form or raw profile is retained.
Untrusted report fields are rendered as quoted inert text. Private reports still
contain account identity and local source paths; they are not public artifacts.

`authenticated`, `actor_verified`, `target_verified_online`,
`recordings_complete`, `permissions_checked` and `lifecycle_checked` are true
on success. The last two mean the known native view admitted this account
through its role, cutoff, active-session and official-schedule gates **at the
observed times**. They do not certify a role assignment or future authorization.

`creation_implemented`, `eligible_for_submission`, `server_mutation_attempted`,
`media_verified`, `team_approval_verified` and `snapshot_atomic` remain false.
This non-atomic observation is neither a reservation nor a submission gate.
A later write must freshly recheck authorization, intent and target state.
Confirmed creation, durable attempt receipts and GET-only recovery are provided
by the separate [create/reconcile commands](recording-create.md), which repeat
the fresh checks. Earlier preflights without `proposed_form` must be regenerated
and reviewed. Exact-ID [corrections](recording-corrections.md) are a separate workflow. Never blindly retry an
uncertain create: the native form permits duplicate references.

## Qualification

Run native Go tests with `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...` and `go build ./cmd/dtmap`.
The authenticated mock tests assert GET-only traffic, no credential leakage,
unchanged offline plans, changed-state refusal and private output permissions.
Form tests exercise supported native defaults and unsupported controls.

The guarded actual-form probe is
`scripts/run-recording-preflight-django.sh /absolute/path/to/dtmap`.
It archives Datatracker `dc80ea9dd0847da0eedc375bed22884a6439379f`, uses already
installed images, private fictional data, no-network containers and a new
PostgreSQL database over a private Unix socket. It never starts the shared app
or selects its database. Its runner removes its own containers and leaves one
private result directory for collection and explicit cleanup.

The coordinator records actual results in
[evidence/recording-preflight-django.json](evidence/recording-preflight-django.json)
and [evidence/recording-preflight-verification.json](evidence/recording-preflight-verification.json).
Qualification describes assistant-run checks, not JJ's review or reproduction.

Final result: **21 actual-form checks / 90 GETs / zero POST or media requests**,
with unchanged recording documents, associations and history. All full Go, race,
vet, build and 59 compiled offline checks passed. Two initial native-form
refusals exposed the overly strict empty-title assumption; the corrected parser
and final proof passed. The exact qualified binary is installed. Private
runtimes, containers and build cache were removed; the shared app stayed stopped.
