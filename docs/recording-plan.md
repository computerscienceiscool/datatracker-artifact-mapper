# Offline recording-reference plans

```sh
./bin/dtmap recording plan --input /private/input/recording.json \
  --output-dir /private/plans/new-recording-plan
```

This command reads one explicit JSON intent and creates `recording-plan.json`
and `recording-plan.md`. It makes **no network requests**, loads no saved login
and does not create a recording. It is separate from slide and Minutes upload.

## Input contract

The following is a **fictional schema example**, not a selected host, existing
meeting, reviewed recording or publication instruction:

```json
{
  "schema_version": 1,
  "title": "Fictional workshop recording",
  "url": "https://media.invalid/recording.mp4",
  "target": {
    "base_url": "http://127.0.0.1:8000",
    "group": "cswg",
    "meeting": "mcp-fictional",
    "session": "12"
  }
}
```

All fields are explicit. The target group is supplied ownership context, not
proof of ownership. No target is inferred from title, date, presentation order,
AI metadata or the uploader. No default origin is selected for this command.

- One regular UTF-8 JSON file, at most 32 KiB. Duplicate keys, unknown fields,
  extra JSON values and unsupported schema versions are refused. Source
  symlinks resolve to the actual file, whose path/bytes/hash are recorded.
- Title: nonempty, already trimmed, no controls, at most 255 Unicode characters.
- URL: explicit HTTP(S), at most 200 characters; no user information,
  whitespace, backslashes, invalid ports or raw/once-percent-decoded ASCII
  controls/DEL. Preliminary host checks accept ASCII/punycode DNS, IPv4, IPv6
  and localhost. Unicode DNS names must be supplied in punycode in this slice.
  Query strings/fragments are allowed. No DNS or media lookup occurs.
- Target: explicit loopback origin plus valid group, meeting and canonical
  positive session identifiers, using the existing target-map rules. A path,
  query, credentials or empty port in the origin is refused. Canonicalizing
  localhost/ports does not verify that anything is running there.

These preliminary checks are not a complete reproduction of installed Django
validation. The Datatracker form and actual database remain authoritative.
The 200-character bound matches the qualified fork at `dc80ea9dd`; this command
does not inspect the installed version or discover its storage limits.

## Output and privacy

The output directory must be new, with an existing parent, outside the actual
input file's directory. Existing paths are not overwritten. Resolved-parent
checks prevent using a symlink to put output inside the input directory.
The source is re-read before saving; changed input or a modified in-memory plan
is refused. On POSIX the output directory is mode 0700 and both files are 0600.
Windows ACL behavior was not qualified. Concurrent untrusted replacement of
filesystem paths is outside this local planning contract.

The JSON records the exact title/URL, normalized explicit target, proposed
create-form route and **input JSON** hash. That hash is not a recording/media
hash. No video file was downloaded, inspected or identified by it.

Only result-file paths go to stdout. Supplied fields are rendered as code in
the Markdown report so they cannot inject images, HTML or links. Keep both
the input and output private: URL query values can carry access information.
Private file modes are not content approval or a complete secrets detector.

The source is bound as supplied; this is not an import of a Workslides manifest.
Only title and URL map to the recording form. Presenter, duration, file identity,
captions and summaries are not mapped. Additional fields are rejected rather
than silently treated as approved or supported. Workslides remains the slide /
artifact producer; any future recording-metadata handoff needs an explicit
producer/consumer contract.

## Separate online observation

After reviewing this offline output, `dtmap recording target-check --plan PATH
--output-dir NEW` can produce a separate [GET-only observation](recording-target-check.md).
It does not modify this plan, verify account/media/publication readiness or
implement creation. The offline command itself still makes zero requests.

## Readiness and execution limits

`input_validated` describes these offline checks only. Target existence,
meeting/session/group agreement, official scheduling, lifecycle, account,
actor, permissions, media and team approval remain unverified. The plan cannot
authorize a write: `creation_implemented` and `eligible_for_submission` are
false and blockers stay present. Creation capability here describes the
**offline recording plan command**, not the separate confirmed create command
or whether Datatracker exposes a recording form.

The proposed route is `/meeting/<meeting>/session/<session>/recordings`, the
account-based create form. No request is made. The plan is refused by the slide
and Minutes upload commands. The separate [recording create/reconcile
workflow](recording-create.md) requires reviewed authenticated preflight and
explicit confirmation; `recording upload` is not a command.
No API key, service selector, CSRF value, idempotency key or retry is generated.

The existing form creates an active reference and repeated valid requests can
duplicate records. The separate create command repeats target/authority
checks, requires explicit confirmation and keeps an actual-actor attempt receipt
with GET-only uncertain-outcome recovery. Correction must identify the exact record rather than guess by title
or presentation order. Capturing/hosting media, consent, retention and team
publication choices remain separate; no personal approval task is inferred.

Exit codes: 0 for a completed plan/help; 2 for invalid input/options; 3 for an
output/revalidation failure or inability to emit result paths. Wait for successful
exit before consuming both files. Individual files are finalized atomically;
this pair is not a crash-recovery or server-idempotency mechanism.

## Verification

Native Go tests cover source/schema/URL/target refusals, Unicode title bounds,
source changes, forged readiness, private output and rendered report injection.
The compiled CLI proof uses fictional input and local request traps:

```sh
python3 scripts/check-recording-plan.py --binary ./bin/dtmap \
  --output /private/new-recording-plan-receipt.json
```

The receipt path must be new. The fixture creates/removes its own temporary
files and HTTP listener. It does not require Datatracker, a login or real media.
Committed receipts under `docs/evidence/recording-plan-*` record this slice's
actual qualification. A plan is not an accepted recording or a deployment.

Qualification: full `go test -count=1 ./...`, race tests, vet and build passed.
The [compiled CLI receipt](evidence/recording-plan-cli.json) records **59 checks
and zero observed requests**. [Source/build evidence](evidence/recording-plan-verification.json)
binds the tested binary and records two earlier proof-message mismatches. The
existing uploaders refused the recording plan in those attempts; the proof's
wording checks were corrected without changing Go code or enabling a write.
The installed ignored `bin/dtmap` matches the tested binary. No actual
Datatracker, browser/player, media, provider or recording was qualified here.
