# Presentation-date comparison

`dtmap date-check` compares the source presentation date with the official
session's calendar date in the meeting timezone. It uses an existing eligible
submission plan, revalidates its source manifest and artifact hashes, and makes
anonymous GET requests to the plan's loopback Datatracker origin.

```sh
./bin/dtmap date-check --plan /work/deck-plan/submission-plan.json
```

Output is one JSON result on stdout. No output directory, login, cookie jar,
upload confirmation, or author-edit role is required. The command does not
read saved sessions or change files, people, documents, or meeting schedules.

## Results and exit codes

| Status | Meaning | Exit |
|---|---|---|
| `match` | Source date equals the official session's local calendar date | 0 |
| `mismatch` | Both dates resolved and differ | 3 |
| `missing-source-date` | Date absent, null, or empty | 3 |
| `invalid-source-date` | Value is not a valid `YYYY-MM-DD` string | 3 |
| `unresolved-schedule` | No selected schedule or no matching public agenda entry | 3 |
| `ambiguous-schedule` | More than one official agenda entry refers to the session | 3 |
| `unresolved-timezone` | Timezone missing, invalid, or host-dependent `Local` | 3 |
| No result JSON | Invalid invocation/plan, changed source, HTTP error, redirect, incompatible identity/schema, or disagreeing schedule reads | 4 |

Missing/invalid source dates return before making network requests. Error
messages go to stderr. A successful comparison includes source date, session
date, meeting timezone, UTC/local start timestamps, assignment ID, official
agenda URL, and check timestamp. The JSON result does not change the plan's
`verified_online` or `eligible_for_upload` fields.

## Official schedule selection

The legacy schedule resource omits the schedule's `base` relationship. Instead
of inventing it or selecting any assignment in a session's list, this command
reads `/meeting/<meeting>/agenda.json`. The installed Datatracker view builds
that agenda from the selected schedule and its base schedule.

The command:

1. Verifies the explicit session belongs to the planned meeting.
2. Reads the meeting timezone and selected-schedule identity.
3. Finds exactly one agenda entry for that session ID and resource URI.
4. Confirms its assignment belongs to the session and resolves the timeslot.
5. Verifies the timeslot belongs to that same meeting and its timestamp agrees
   with the agenda. A change/disagreement returns an error, not a guessed date.
6. Converts the timestamp using the explicit meeting timezone before comparing
   dates. The Go binary embeds timezone data for systems lacking zone files.

The conference's opening date, `Session.scheduled`, upload timestamp, and
`Document.time` / Last updated are not substituted for the official timeslot.
Multiple agenda entries are reported as ambiguous even when their dates match.
Sessions omitted from the public agenda cannot be resolved by this command.
HTTP redirects are refused; requests use the existing loopback-only transport
with no proxy, no credentials, bounded responses, and a `no-cache` request.

## Limits

This is a point-in-time read-only check, **not an automatic upload gate**.
Existing upload/publication commands are unchanged. A mismatch requires review;
there is no date override or schedule-edit side effect. Rerun before relying on
an older result. The API does not provide an atomic snapshot across these GETs;
an internally consistent but stale server cache is not ruled out by the client.
No date is written into Last updated or another unrelated document field.

External-link import/display is separate work. Source metadata remains the
responsibility of Workslides; target resolution and comparison belong here.

## Verification

The Go tests cover UTC/local midnight, summer offsets, UTC and positive-offset
zones, multi-day conferences, a base-schedule agenda entry, missing/invalid
source dates, missing/ambiguous schedules, invalid timezones, wrong identities,
redirect/permission failures, changed source inputs, and changing schedule data.
They assert GET-only requests, no cookies, and unchanged plan bytes.

December 23 local CLI verification passed 13 checks using both existing MCP 503
decks plus fictional mismatch/missing/invalid inputs and a changed-source plan.
Both real dates matched December 3, 2026, at 15:00 PST. Source manifests and
shared records were unchanged. Evidence is linked from TODOs 122 and 157 in
`/home/jj/lab/26-09`; this repository's implementation task is TODO 012.
