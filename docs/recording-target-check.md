# GET-only recording target verification

```sh
./bin/dtmap recording target-check --plan /private/offline/recording-plan.json \
  --output-dir /private/checks/new-recording-target
```

This explicit online step reads an unchanged offline recording plan and its
bound source intent. It anonymously checks the selected loopback Datatracker
API and writes a private observation. It does not load saved login, request
media, create a recording or modify the offline plan.

## What is verified

- Exactly one matching session, its actual meeting ID/number, and owning group
  ID/acronym must agree with the supplied target. Group type is not assumed.
- The session-presentation API must return a complete recording-filtered list:
  explicit metadata, at most 100 objects, matching count and no next page.
  Pagination is refused rather than silently returning a partial list.
- Each association must identify this session and a distinct recording
  document. The document list lookup must return the same name, valid ID,
  recording type and present bounded title/URL/revision metadata.
- The target and association list are read again. Identity/revision membership
  changes are refused; response ordering is not a replacement selector. The
  saved plan and its original source are revalidated before network access,
  after observation and before saving output.

Only fixed API-list routes are called. The existing client disables proxies
and redirects, uses no cookie jar and refuses non-loopback resolved addresses.
Responses are bounded by the existing 8 MiB JSON reader and 30-second per-request
client timeout. No returned next-page, document-page or media URL is followed.
There is no overall transaction, deadline or reservation across the full set.

## Recording identity and ownership

The result lists every supported association, not a guessed newest/title match.
It preserves document ID/name, association ID/revision, current document
revision, title, stored URL, owner group ID and a root-relative document route.
Null association revisions remain null. A shared reference owned by another
group is reported with `owned_by_target_group: false`; it is not copied,
reassigned or selected for modification. A foreign owner's group ID is parsed
from the document resource, not independently resolved to an owner account.

Existing stored URLs are reported as metadata, including empty or legacy
values; the new-intent HTTP(S) validator is not applied to rewrite them.
Media availability, bytes/hash, access and content are not verified. Active /
deleted state, session lifecycle and UI visibility remain unchecked. This slice
expects canonical relative API identities and bounded `recording-*` document
names; incompatible legacy/unowned records are refused rather than omitted.

## Output and limits

The new directory must be outside both the source-intent and offline-plan
directories. Existing outputs are not overwritten. POSIX directory mode is
0700 and JSON/Markdown modes are 0600. Only result paths are printed to stdout.
Titles/URLs from the API are JSON-quoted inside Markdown code blocks; they
cannot insert active images, HTML or links into the report.

`recording-target-check.json` uses operation `recording-target-check` and binds
the plan's exact bytes/hash. Its `target_verified_online` and
`recordings_complete` fields describe successful observations at check time.
The original offline plan's flags remain false and its bytes are unchanged.

Authentication, actor identity, permissions, lifecycle, media, team approval,
server mutation and creation eligibility remain false. `snapshot_atomic` is
false: the repeated target/list checks catch some changes, but document metadata
can change between reads or immediately afterward. The receipt is not a write
gate or content/publication approval. Team policy is not a new personal task.

Malformed, missing, ambiguous, redirected, denied, incomplete or changed data
fails without a success output directory. A report-write failure removes its
new directory. Concurrent untrusted filesystem replacement is outside this
local contract, as for offline plan output.

Exit 0 means the pair was saved. Exit 2 means invalid local state/options or an
unsuccessful observation/output. Exit 3 means files were saved but stdout paths
could not be emitted. Wait for successful CLI exit before consuming the pair.

## Qualification

Native regressions exercise target mismatches, foreign ownership, null versus
absent revision, missing document metadata, incomplete lists, redirects,
changes during observation, private output and inert Markdown rendering.

The real API proof uses fictional recordings in a guarded private Datatracker
archive/database, cached images, no container networking/published ports and
an internal loopback server. It runs the compiled CLI rather than mocking
Datatracker's response shape. The shared application is not started.

```sh
bash scripts/run-recording-target-django.sh /absolute/path/to/dtmap
```

That runner requires the pinned Datatracker commit and recorded cached Docker
images locally. It removes containers and prints its private runtime directory
for result collection; remove that directory after collecting the receipt.
The probe records fictional creation during fixture setup separately from the
read-only CLI, and checks document/association/history counts are unchanged.

Account-based [preflight](recording-preflight.md), explicit confirmed creation,
durable receipts and GET-only recovery are separate
[create/reconcile commands](recording-create.md). Exact-ID correction is a separate
[reviewed workflow](recording-corrections.md).
No recording capture, hosting or publication provider is selected here.

Qualified: **22 actual Datatracker checks, 33 anonymous GETs, zero POST/media
requests**. [Actual API receipt](evidence/recording-target-django.json). Full Go
tests, race checks, vet and build passed; the [59-check offline CLI regression](evidence/recording-target-offline-regression.json)
passed with zero requests. [Source/build/isolation evidence](evidence/recording-target-verification.json)
binds the exact binary used for both proofs and the installed ignored binary.
Private fixtures, database containers and build cache were removed after collection.
No shared app was started or real recording changed; no JJ review is inferred.

Authenticated account/form observation is a separate
[`recording preflight` command](recording-preflight.md) using the unchanged
offline plan. It does not trust this anonymous receipt as authorization.
