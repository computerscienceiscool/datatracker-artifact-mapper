# Artifact mapper coordination status

## Coordination worklist

All assigned mapper software in MAP-01–08 is complete. Real archive adoption
and recording capture or hosting remain deferred under MAP-09/10.
TODO 025 qualified single-session PDF revisions and
TXT creation and revision. TODO 030 qualified the compiled guarded HTML/HTM
adapter against the native Datatracker v1 interface. MAP-07's read-only impact
planner is qualified under TODO 026. TODO 031 qualified one guarded
TXT-to-PDF revision against native v2 and TODO 033 qualified all-existing-link
same-group PDF revision against native v3. TODO 034 qualified the
bounded one-peer PDF replacement against native v4. Other format pairs
and wider authority scopes are unselected future work.

Local TODO 023 tracks MAP-01–05. Local TODO 024 tracks MAP-06. Local
TODOs 001–022 retain their recorded scopes.

| Item | Status | Evidence and next action |
| --- | --- | --- |
| MAP-01 | complete | Verified GitHub identity `computerscienceiscool`, push permission and default `main` on the configured JJ-owned mapper repository. The fast-forward push and remote query both exited 0. Remote `main` resolved to TODO 022 at `38d547871b04f8a0892d1fd9f94e6c6658ca648b` immediately afterward. |
| MAP-02 | complete | [README](../README.md) and [SPECIFICATION](../SPECIFICATION.md) describe the delivered Markdown/PDF/TXT adapters and native guarded HTML/HTM scope. Historical native PDF proof remains recorded. |
| MAP-03 | complete | The [artifact capability matrix](artifact-capabilities.md) separates formats, offline operations, native evidence, authenticated checks, confirmed writes and recovery. |
| MAP-04 | complete | The offline check passed against Workslides `e3367d9d81985572cde893c67d3bb2ce56016b2f`. Both changed-artifact cases failed with exit 2. Reuse the recipe if the producer contract changes. |
| MAP-05 | complete | Native initial PDF creation passed 24 checks on `dc80ea9dd0847da0eedc375bed22884a6439379f` and current local fork `7b52f70b85dc63c152f861873ed7317323885f90`. Use the pinned evidence for the adapter decision. |
| MAP-06 | complete | [Local TODO 024](../TODO/024-initial-pdf-minutes-adapter.md) implements initial PDF creation only. The compiled adapter passed 35 native checks including a confirmed write and GET-only recovery. Use the documented review chain for eligible PDF plans. |
| MAP-07 | complete | Single-session PDF revisions, TODO 026 read-only impact planning, TODO 031 guarded TXT-to-PDF, and TODO 032 lock/schedule correction are qualified. TODO 033 completed same-group/same-meeting shared PDF revision on native `7ef65eb38`. TODO 034 qualified the one-peer split and verified identical-PDF refusal on native `d400ab0c1`. These cover every named approved flow. Additional format pairs, cross-group or cross-meeting authority, recursive replacement and collision repair are unselected future scope. |
| MAP-08 | complete | TXT creation/revision qualified under TODO 025. TODO 030 verified native standalone HTML/HTM creation and same-extension revision on `608c56add`, including normalized storage and downloads, known no-write refusals, a concurrent ordinary writer and GET-only recovery after committed-response loss. Shared/replacement and cross-format execution remain MAP-07. |
| MAP-09 | deferred | Central 155 needs an owner-selected archive export and artifact list, an approved MCP source-to-Datatracker group/meeting/session mapping for each selected artifact, a publish/withhold/redact decision for each item with privacy concerns, and the authorized person and target environment for adoption. Offline inventory, preparation and review remain available. |
| MAP-10 | deferred | The recording-reference workflow is complete for its bounded scope. Actual capture and hosting need the chosen capture provider, approved hosting service and repository or destination, public or restricted access rules for that destination, and an owner authorized to publish and grant access. For reference entry, supply the approved media URL and exact Datatracker session. |

### TODO 034 exact native one-peer replacement proof

JJ authorized this bounded implementation and required the limits in each
repository's root README. The implementation was pushed to JJ's mapper
`main` at `7d299e09a2c8b6466e91b594c749fc17cdf02148`. The independent run
built that exact Git archive with Go 1.26.9 and ran
`scripts/run-pdf-minutes-django.sh BINARY one-peer-replacement` against the
native archive `32fde1866b0ec6ae904e02267f3fbaddb8c53bd0`. The compiled
mapper passed 79 assertions. The run exited 0, removed its test database
and reported `cleanup=yes`. It used separate PostgreSQL and app containers
with networking disabled and the local filesystem plus BlobDB profile.
JJ's Datatracker fork published that exact native pin on
`jj/datatracker-grid-editor-integration`.

- Offline preparation produced the source-bound PDFs. Upload planning used
  anonymous GETs and preflight used authenticated GETs. Explicit native
  preview used a multipart POST and made no changes to documents, links,
  revision events or materials. Missing replacement confirmation and
  shared-revision confirmation sent no requests.
- A moved peer slot blocked the mapper before native submission and before
  creating the attempt journal. An occupied peer PDF and a stale competing
  token each returned v4 `409 state_changed` with the affected state
  unchanged. A concurrent repeat of the same reviewed plan made no requests.
- The one confirmed native write returned 200 before the fixture replaced
  its response with 503. The mapper had already persisted its uncertain
  attempt. With the immediate joint state read also withheld, upload
  exited 4. Explicit reconciliation exited 0. It used authenticated GETs
  only, including two successful joint state observations and all five PDF
  routes. The mapper sent no second write.
- Fictional Document `1` retained owner link `1` and advanced to `01`.
  Peer link `2` moved to new Document `2` at `00`. Copy event `4` records
  source Document `1` revision `00` by the actual Person `32`, also the
  actor on both new revision events. The prior PDF was 19,612 bytes with
  SHA-256 `84d9acd2e3839dbc5defd6b475a5e83a33aa2c03d862e77ffaf98ef6c70d04ee`.
  The replacement PDF was 19,625 bytes with SHA-256
  `f8792482962226a8a8fb37f6c31378ebe236606fe540d2e38f9f84900eb178e0`.
  Historical, revisioned and current downloads matched the expected
  bytes. Filesystem and BlobDB bytes were independently checked.
- A separate v1 owner revision advanced to `02` while the peer's link,
  document, events and bytes stayed fixed. A separate peer revision
  advanced to `01` while the owner stayed fixed. Both documents retained
  their sole links, old PDFs and the peer copy provenance after the edits.

Affected regressions using the same archived binary and native pin also
exited 0. Guarded v1 passed 67 assertions, TXT-to-PDF v2 passed 29, and shared
PDF v3 passed 33. All three disposable databases were removed and every
runtime reported `cleanup=yes`. Local `go test ./...`,
`go test -race ./...`, `go vet ./...`, shell syntax and Python syntax checks
passed separately. The local HTTP fixtures also tested changed effects
and wrong copy bytes. An initial archive build selected conflicting Go
driver and compiler versions. The verified repeat pinned both to 1.26.9.
All four fixture directories and their containers were confirmed absent.
The disposable archived build, Pandoc and transient logs were removed.

The native owner separately tested rollback, concurrent duplicate
submission and authorization refusals. Those assertions are separate
from the compiled mapper's 79 checks.

#### Identical PDF refusal on the updated v4 pin

The mapper built from `2c45620e05f2b5c4bf3a302da42fc79809b16c07` passed
94 independent assertions on native `d400ab0c18133398da704616c1792933ab2a2e9b`,
verified on JJ's Datatracker integration branch. Planning and authenticated
preflight made only GET requests. Both a direct native preview and the
compiled CLI preview received `409 unsupported_scope` for a PDF identical
to the stored shared PDF. The CLI exited 2, wrote no preview receipt or
attempt journal and sent no submission. The sole Document ID, its two
session link IDs, history, filesystem, BlobDB and downloaded bytes were
unchanged.

The same fixture accepted a distinct PDF, verified the two document
histories and five bound downloads, recovered from a lost submission
response using authenticated GETs, and verified later independent edits.
The run exited 0, removed its database and reported `cleanup=yes`. The
runtime containers, fixture directory, temporary build and private logs
were confirmed removed. The native owner separately reported ten passing
v4 tests, including direct submit refusal. The mapper runtime was unchanged.

#### Original decision and acceptance criteria

Reviewed `7ef65eb385d896a3f5a39a875a772364bbcf07d5` and the earlier native
fixture where the owner revision advanced and one peer association moved to
a new PDF copy. Recommend authorizing one PDF-to-PDF replacement with the
session-specific owner name, one eligible same-group peer and a completely
unused peer canonical destination. Native preview and submission must each
check both sessions' permissions, assignments and exact associations.
The Datatracker owner confirmed collision checks across native namespaces,
exclusive publication of both files, one same-alias database profile,
and authenticated meeting-locked recovery of both documents. The decision
covers this nonrecursive operation only. This is a documentation milestone
based on source inspection and existing qualification.
[Decision and fixture acceptance](minutes-one-peer-replacement.md).

JJ clarified that diverging Minutes must become two independent documents.
The bounded proposal leaves the owner with its existing Document ID and
history and gives the peer a new Document ID with one retained session
association and native copy provenance. Acceptance requires distinct later
PDF revisions on both sides, with exact verification of the other side's
unchanged link, document, events and downloads after each edit. JJ then
approved the mapper and native implementation of this bounded operation.

### TODO 031 MAP-07 decision proposal

Inspected `608c56add9b5da0a8a46f854f9bc5b0eac61baab` from Git, including the
actual role and cutoff checks, form choices, current guarded version, normal
writer lock, revision function and recursive reclaim helper. The ordinary
form checks the route session; it can advance other existing links and can
reclaim peer names and bytes through replacement. The proposal binds the
complete immutable before-state and expected effects, new and old representations,
owners, actual actor and each association. The Datatracker owner confirmed
the standalone lock and storage approach and recommended explicit new
operation/version negotiation that preserves strict v1. Current resolution
must select the PDF and the prior revisioned TXT must still download unchanged.

The decision is whether to assign that single operation to the two code
owners. It uses existing native material-manager and Secretariat roles,
with no change in group policy. A separate future cross-group decision would
define whose authority is sufficient across every affected owner and
session. The proposal is based on read-only pinned source inspection and
the existing native fixture evidence. [Decision and fixture acceptance](minutes-broader-write-contract.md#decision-request).

JJ subsequently authorized the standalone TXT-to-PDF increment. The native
owner verified `2f4d8ad1bea98a678fffcbfbb3e98166876fedf1` with 18 v2, v1 and
ordinary native tests. The mapper's separate CLI and disposable proof use
`transition` mode and the exact native pin. The v2 operation requires extra
format-transition confirmation and three exact downloads: prior TXT,
revisioned PDF, and current unversioned PDF.

### TODO 031 native TXT-to-PDF mapper proof

The compiled mapper candidate SHA-256
`75294edce528e883796a36de4d028d7d8193fb76fcd6173f0237f11bf19c0bd6`
passed `transition` mode on native `2f4d8ad1bea98a678fffcbfbb3e98166876fedf1`
in the mapper's separate containers. The run made 156 GETs and six POSTs:
one initial TXT creation, three v2 previews, one committed transition and
one explicit `409 state_changed` refusal using the independent stale native
binding. All 29 assertions passed. The working database and
`/tmp/jjparallel-map.p282dlrI` were removed. Go unit tests, race tests and
`go vet ./...` also exited 0.

The confirmed transition retained Document `1`, association `1`, Person
`32` and new revision event `2` at `01`. The prior revisioned TXT remained
391 bytes with SHA-256
`53635e75f30949b200319e887ae6e5d954698fce2212462cf78833e6dfb0b538`. The
revisioned PDF and current unversioned PDF served the exact 19,612 bytes
with SHA-256 `2199804c9f18527386ee8995c68f2f953cc8486444fb039ff1873cabf2ff5188`.
The loopback fixture held the native 200 after commit and substituted 503.
The CLI preserved the durable uncertain journal at exit 4. A concurrent
same-plan repeat sent no HTTP, and authenticated GET-only reconciliation
verified both explicit revisions and the current PDF at exit 0. The stale
binding did not alter document, link, revision history or material bytes.

A fresh archive of mapper `f105501415917cbc2674813fc35cffbd00a1675d`
(tree `9cbb27d0be9eeeb0df5723a6b29d122ff0caf5c1`) produced the same binary
SHA-256 and repeated the 29 assertions, 156 GETs and six POSTs at the same
native pin. The fixture still served the exact 391-byte prior TXT. The
regenerated 19,612-byte PDF matched native storage and both PDF URLs at
SHA-256 `6be366d3757b151c3dc1bed9ddf8178af957051d4022cbffda67d57d3acfc0ef`.
The new digest reflects a separately generated converter artifact. The
rerun removed the database and `/tmp/jjparallel-map.8jWbfibe`.

On the same mapper archive and native pin, `guarded` repeated the v1
HTML/HTM proof with 67 assertions, 332 GETs and 17 POSTs. It verified the
existing durable recovery, competing ordinary writer and stale refusals.
The database and `/tmp/jjparallel-map.notvTIle` were removed.
`adapter-formats` also passed 67 assertions, 401 GETs and six fictional
same-format PDF/TXT POSTs, with database and `/tmp/jjparallel-map.hipQm6R2`
removed. The independent Markdown CLI probe passed 42 checks. The owner-side
18-test native result and these independent mapper runs are separate proofs.
The exact archive passed 971 Go tests and subtests with zero failures,
including the compiled CLI fixture, and `go vet ./...` exited 0. The native
runner cleaned all three mapper fixture databases, containers, and runtimes.
The wrapper removed the temporary source, build and pinned converter.
A redundant repeat imposed a separate 90-second Go timeout. That limit
interrupted the upload and editor packages after 643 passes. The complete
same-archive run above finished with all 971 passing.

### MAP-07 next shared PDF decision

The [next scope request](minutes-broader-write-contract.md#decision-request-for-a-shared-pdf-revision)
is one native guarded PDF revision affecting every already-linked session in
the document's owning group and meeting. Existing native authority must hold
for every affected session. The proposal retains the complete association set,
one native meeting lock, versioned review, and independent GET-only recovery.
Replacement, other transitions and cross-group authority remain separate.

JJ authorized this all-existing-links operation under TODO 033. Go preflight
and confirmation bind explicit shared PDF intent. The v3 preview and receipt
bind every prior and next link, storage profile, schedule fingerprint, actor,
revision event type and three material routes. Local HTTP fixtures exercised
unsupported v3, peer refusal, a moved peer slot, added link, exact after-state,
lost-response recovery and one-attempt refusal. The independent compiled CLI
native runner uses `shared-pdf` mode.

### TODO 033 native shared PDF mapper proof

The compiled mapper candidate, SHA-256
`1ecf158cb547b979744bce054de7e0e17071e24932ebea052653346ee5ece2b5`,
passed on native `7ef65eb385d896a3f5a39a875a772364bbcf07d5` with 32
assertions, 194 GETs and nine POSTs. The disposable seed was one ordinary
native PDF creation with two existing links. Native v3 preview rejected a
canceled peer at 403. An independently reviewed v3 contender was refused
at 409 without partial effects. The mapper rejected a changed peer schedule
before arming an attempt and blocked a concurrent repeat of the same plan.

A single guarded commit kept Document `1`, links `1` and `2`, actor Person
`32` and new event `2`. The fixture replaced the native successful response
with 503. The mapper retained the uncertain journal and verified the entire
association set and all three PDF URLs through authenticated GET-only recovery.
The prior 19,612-byte PDF matched stored and downloaded SHA-256
`3283a5b1fa14c6ecb4e1e47700e87a4d0c955bbd554e9df97bd624748003ea68`.
The 19,625-byte revised and current PDF matched SHA-256
`0c50963f65540298ec2a3c4cec3234c659f69cf5dfe9b7658e4ccbd63f18e6d9`.
The database and `/tmp/jjparallel-map.8jeOH0d0` were removed. Go,
race, vet and script syntax checks passed on the mapper candidate.

The owner's native evidence separately covers authorization, invalid link
sets, cutoff, locking and partial-storage failure rollback.

The clean archive of mapper `cae3e99cb906054f5f5aecd17e3dc3d4542b6ece`
(tree `eeba15d6c957269c40fb7d80778723216ee9c40f`) produced the same mapper
binary. It independently passed 33 assertions, 195 GETs and nine POSTs on
native `7ef65eb385d896a3f5a39a875a772364bbcf07d5`. The native contender now
obtained its own preview through the opposite linked session and received
409 after the route session's v3 commit. It left the successful revision
and every association unchanged. The recovered result preserved Document
`1`, association IDs `1` and `2`, actual Person `32`, and event `2`, with
the same exact revisioned and unversioned evidence checks. The regenerated
prior PDF was 19,612 bytes with SHA-256
`1758a5ba9f49c2f18df26618805d24021b76e7b2dbbeb763464c0c185359d3bf`.
The regenerated revised and current PDF was 19,625 bytes with SHA-256
`0daa6d70390377a925eeabf257302f1b0a22801ffbcc8768ec3c6dc9b9631a49`.
Both storage and downloads matched those run-specific converter artifacts.
Django and the wrapper removed the database and `/tmp/jjparallel-map.45jI6m9z`.

The same archive and native pin passed affected v1 HTML/HTM (67 assertions,
332 GETs, 17 POSTs) and v2 TXT-to-PDF (29 assertions, 156 GETs, six POSTs).
Their databases and isolated runtimes `/tmp/jjparallel-map.sGS3geM7` and
`/tmp/jjparallel-map.Kv2pyvYW` were removed. All three compiled native runs
exited 0. The exact archive passed 25 selected Go tests and subtests,
including compiled fixture recovery. Full Go tests, race tests and vet had
already passed on the same code. The archive, converter and binaries
were removed on exit.

The Datatracker owner separately reported 30 passing native tests on the
same application pin after refetching the Document in the opposite-session
race assertion. Simultaneous native POSTs from the two linked sessions
returned one 200 and one 409, with one new revision event and both existing
links advanced. A subsequent ordinary peer unlink invalidated a new binding.
That independent native test fixture also reported cleanup.

### TODO 032 native Minutes removal and schedule freshness

Read-only inspection at native `2af3623b6` confirmed that
`remove_sessionpresentation` checks the session's permissions, cutoff and
activity, then deletes the association and creates a removal event outside
the guarded upload's meeting lock. The ordinary Minutes upload and guarded
v1/v2 upload paths participate in that lock. The previous proof covers
ordinary upload ordering and observed fixture traffic. It did not qualify
concurrent removal or a move between official slots while still scheduled.

The Datatracker owner corrected the native behavior. The mapper added
an independent `guard-locks` fixture. It uses authorized browser removal and PostgreSQL wait
evidence to check lock participation. It tests stale schedule and association
bindings and verifies the existing cancellation denial in both v1 and v2.
The fixture compares documents, associations, revision history and stored
material before and after each refusal. The native owner confirmed the
official assignment and status will be bound in opaque preview tokens,
without changing the v1/v2 JSON responses.

The exact tested mapper commit is `2896026511a9dfd656c7b4800fee820f605340ab` (tree
`f44fc53191497fb584e4aed05419f5dc9b42c00f`), native commit
`89db7543675f5ff3667fa419eea1621d9896f7ac`. Mapper binary SHA-256
`75294edce528e883796a36de4d028d7d8193fb76fcd6173f0237f11bf19c0bd6`.
`guard-locks` exited 0 with 28 assertions and 20 native HTTP requests. For
both v1 and v2, a moved official slot gave 409, cancellation gave 403,
ordinary removal waited on the meeting lock and returned 302, and attempted
use of the pre-removal binding gave 409. Refusals left documents, links,
events and bytes unchanged. The native removal preserved old revision bytes
and logged its actual actor. Django removed the database and the wrapper
reported `cleanup=yes` for `/tmp/jjparallel-map.xaQ6D24B`. The separate
owner-side result passed 23 native tests.

### MAP-07/08 native format and association evidence

The isolated `native-formats` runner exited 0 on Datatracker
`7b52f70b85dc63c152f861873ed7317323885f90`, using the MAP-06 image pins.
Ten fictional native POSTs returned 302. No mapper write adapter was used
in this first qualification. The runtime `/tmp/jjparallel-map.2bDoBP9g`
reported `cleanup=yes` and Django confirmed test database removal.

| Case | Observed effects |
| --- | --- |
| Unshared PDF revision | Document `1` and association `1` stayed fixed from `00` to `01`. The previous bytes remained available, the download matched the revised bytes, and Person `32` was recorded. |
| Unshared TXT | Document `2` and association `2` stayed fixed from `00` to `01`. Exact 31-byte UTF-8 TXT was preserved for CRLF and LF fixtures. Person `32` was recorded. |
| Native TXT-to-PDF change | Document `2` advanced to `02.pdf` with the same association and kept the `01.txt` bytes. The mapper scope stays same-format. |
| HTML and HTM | Both extensions accepted the same 89-byte benign fixture and stored the same 29-byte output from pinned Datatracker `clean_html` using Bleach 6.4.0. Submitted SHA-256 `519f0aa6e37123068e27f05f18015379dda465c2da1091926af5bbc497337d50`; stored/downloaded SHA-256 `68790fe3c37e2a451a022c0238ba16f5ca6c8e61251a4e5768a9307e5b780309`. |
| Shared PDF revision | Document `5` advanced from `00` to `01` for both linked sessions, even when no additional session was selected in the revision form. |
| Shared interim replacement | Owner's Document `5` advanced to `02`. The peer's link was moved to Document `6` at `00`, whose bytes matched the old shared `01`. This path can relink peers and reuse canonical identities. |

### MAP-07/08 compiled supported adapter proof

TODO 025 adds `--publish-minutes-format text` for a single prepared standalone
UTF-8 TXT derivative without BOM or NUL, up to 4 MiB. It permits same-format
PDF and TXT revisions of one unshared document. Previous blocked PDF plans
remain blocked and readable. A fresh plan is required for new revision intent.
Markdown, snapshot intake, explicit confirmation, attempt journaling and
GET-only recovery retain their existing behavior.

Mapper build base `5474eb61dac49940064fae1f43a7ea87435b2100` plus the TODO 025
production Go changes. `go build -o "$build_dir/dtmap" ./cmd/dtmap`
exited 0. Binary SHA-256
`d72e3a1823da8cf905d8cf9e857dbfff0d7983f3616e3a0e665390f9d64f7b9e`.
With Pandoc 3.1.11.1 on PATH,
`bash scripts/run-pdf-minutes-django.sh "$build_dir/dtmap" adapter-formats`
exited 0 with 67 assertions, 401 GETs and six fictional native POSTs on the
same Datatracker and image pins. Preparation used LibreOffice and Pandoc.
The Pandoc binary matched the existing pinned SHA-256
`3768fba7eaffb658d6485cd968e9e83c4d4642f95c84fd0f334796f53d19d069`.

| Operation | Exact result |
| --- | --- |
| Direct PDF revision | Document `1`, association `1`, revision `01`, event `2`, Person `32`. Old PDF retained. New download matched 19,625 bytes, SHA-256 `98200af151443d8bd4b1653f7c1978b8f473f6da027cef8caafecb5726a81a78`. CLI exit 0. |
| PDF revision after committed-response failure | A fixture substituted 503 for native 302 after commit. The attempt remained uncertain at exit 4. A concurrent duplicate, later same-intent repeat and separately planned stale revision exited 2. GET-only reconciliation exited 0 and verified Document `2`, association `2`, rev `01`, Person `32`, old PDF and new exact 19,625-byte download, SHA-256 `6bdf9ddc974bfe14547c5f4ed399eabbd66908c2f46917450a069f74a63760e7`. |
| TXT initial and revised | Both CLI writes exited 0. Document `3`, association `3`, and actor Person `32` remained consistent from `00` to `01`. Downloads matched the 391-byte original and 396-byte revision. Revised SHA-256 `763c68e36fda527398f5b91c3aa5e33e401fe97f11dc8cdbe400445005f44bdb`. |

The two confirmation/stale-source refusals exited 2 before POST. All runtime
writes were confined to fictional sessions. Django removed the test database
and the native runner reported `cleanup=yes` for
`/tmp/jjparallel-map.NTeuF3jV`. `go test ./...`, `go test -race ./...`,
`go vet ./...`, shell syntax checks and `git diff --check` exited 0. The
compiled Markdown planning probe exited 0 with 42 checks. Go fixtures also
covered retired occupied PDF plans, cross-format refusal and invalid TXT.

TODO 025 implementation `4b36bfc1a40aff4800fdb0a73dfc28be9f5aa396` was
pushed by fast-forward to the verified mapper `origin/main`.
`git ls-remote --heads origin main` returned that exact hash before the
status-only follow-up. A clean export of that commit, tree
`d250c033e7bf0214c7317f628a68a816d423993c`, was built with Go 1.26.9 and
`go build -buildvcs=false -trimpath`. Binary SHA-256
`cd6a637eb289500a54bd1adf315f1d6c61a7cbb71ddf38269b49cf55b678c353`.
The archived runner again exited 0 with 67 checks, 401 GETs, six fictional
POSTs, exact initial/revised files and GET-only PDF revision recovery. The
Markdown probe again exited 0 with 42 checks. The rerun removed the disposable
database, containers, runtime `/tmp/jjparallel-map.aZ02jKr3`, source export
and temporary Pandoc binary.

### Remaining MAP-07/08 contract dependencies

The [broader write proposal](minutes-broader-write-contract.md) specifies the
reviewed affected-link set, exact pre/post identity and byte evidence,
permissions, collision inspection and race boundary. Shared/replacement and
cross-format writes await explicit decisions on the allowable scope and
authority, and on native preview or conditional-write requirements. The
observed interim replacement can relink a peer and the native reclaim path
can recurse through occupied destinations.

The same proposal specifies distinct source and expected-stored hashes for
HTML/HTM. The inspected native upload/download path does not expose a
supported target sanitizer preview bound to reviewed bytes. Agree the
Datatracker-owned validation/preview interface or approve an equivalent
verifiable pinned normalization contract before enabling writes. A later
download cannot serve as the pre-write expected hash.

### TODO 026 read-only impact planner

`minutes impact-plan --plan PATH --operation shared-revise|replace|format-change
--output-dir NEW-DIRECTORY` uses authenticated GETs and writes distinct
private review evidence. It binds the original upload plan, source and
artifact bytes, actual actor, current document and revision, all observed
associations and session owners, and supported form visibility. A replacement
report includes the bounded existing candidate-name namespace and all its
observed links. It identifies the unresolved cascade rather than claiming a
complete prediction of allocations or effects. Impact output is incompatible
with submission preflight. See the [command and guard contract](minutes-broader-write-contract.md).

Mapper base `cb19c26b0e97ea9f27cac4742541b8fb949726a8` plus TODO 026 source.
`go build -o "$build_dir/dtmap" ./cmd/dtmap` exited 0. Binary SHA-256
`a7544012f42423c66594ec4eb6ca4e204e7c6ea84815c53cbad8e026525189f2`.
The isolated `impact` runner mode exited 0 with 48 assertions on
Datatracker `7b52f70b85dc63c152f861873ed7317323885f90` and the same image
pins. It exercised these read-only plan chains:

| Operation | Observed document and links | Requests |
| --- | --- | --- |
| Format change, TXT to PDF | Document `2`, session `260926`. | 42 GETs, zero POSTs |
| Shared revision | Document `5`, sessions `3` and `260925`. | 54 GETs, zero POSTs |
| Replacement | Document `5`, sessions `3` and `260925`, plus native namespace evidence. | 58 GETs, zero POSTs |

The fixture's ten native POSTs populated or mutated only fictional
Datatracker records for comparison. The planner made no native writes.
Django removed the database and runtime `/tmp/jjparallel-map.4QMP43pv`
reported `cleanup=yes`. The sanitizer preview/state contract request
was sent to the coordinator and Datatracker worker.

The initial Go test run exited 1 because the replacement-collision fixture
assumed the wrong lexical position for its candidate. The revised assertion
matches canonical name/revision, and the CLI now rejects repeated operation
flags. `go test ./...`, `go test -race ./...`, `go vet ./...`, shell syntax
and diff checks all exited 0 after those changes. The unit cases also cover
denied peer-form reads, stale plans, paginated replacement evidence,
private output and refusal to treat an impact report as write preflight.

The follow-up exported implementation commit
`0ddea0eefcc67fa51a6678bbabb41ce100f1f3b3` (tree
`6c61ff6671ec843ecf4a212e358d8ed290d4c774`). Go 1.26.9 with
`-buildvcs=false -trimpath` produced binary SHA-256
`c643ddeedced9ab027cfe2352ed494321b979c9a48a0a6e8a43af0d17b5ee787`.
Both isolated `impact` and the Markdown planning probe exited 0, repeating
48 native assertions and 42 Markdown CLI checks. The same 154 GETs made up
the three impact chains, with zero planner POSTs. Cleanup removed the native
database and containers, `/tmp/jjparallel-map.Oo7vYU6V`, and the archived
build in `/tmp/jjparallel-map-commit.7W3guKdX`. The fast-forward push and
remote-head query exited 0 and verified `origin/main` at that exact
implementation hash before this status-only follow-up.

The Datatracker worker's proposal now covers an authenticated GET state
representation, an explicit multipart preview POST with no server mutation,
and an opt-in conditional native submission. Mapper feedback requested
versioned response and failure semantics, transient guard bindings, exact
normalized download evidence, explicit collision/absence distinctions,
and GET-only recovery that remains available after binding expiry.
The proposal has no implemented native endpoints yet. MAP-07 and MAP-08
remain in progress at that integration boundary.

### TODO 027 draft guarded Minutes validations

The Datatracker owner agreed on provisional fixture shapes and header
`Datatracker-Minutes-Preview` under proposal `88631afdb`. The mapper
[draft response contract](minutes-guarded-client-draft.md) was implemented in
`internal/minutesguard` without a transport or CLI caller in TODO 027.
That milestone validated supplied state, preview, guarded submission results and
independent revisioned materials. Preview expiry and binding are excluded
from stored review evidence. A matching successful receipt is only a
reported commit. Recovery independently checks authorized state, actual
event/actor, sole association and exact new and prior representation bytes
using explicit media and identity encoding.

`go test -json ./internal/minutesguard` recorded 58 passing tests and
subtests. Fixtures used in-memory HTTP responses for creation and revision
of Markdown, PDF, TXT, HTML and HTM, including changed expected output,
expired/changed previews, structured refusals, malformed or uncertain
responses and incorrect recovery bytes/identity. No native endpoint, actual
sanitizer, real login, or HTTP request was used in this mock proof. Earlier
pinned native PDF/TXT/impact fixtures are separate evidence.
`go test ./...`, `go test -race ./...`, `go vet ./...`, and
`git diff --check` all exited 0.

TODO 027 was published to the JJ-owned `origin/main` at
`425ed53650b93989bda1da70cdba89d9b721a448`. A fresh `git archive` of that
commit reran `go test -count=1 -json ./internal/minutesguard` and reported
58 passing tests and subtests with zero failures. The export was removed
when the test command exited.

At this milestone the outstanding decision was authorization for the
single-session state/preview and guarded native submit, with
shared locks for ordinary and guarded clients and no side effects on a
state/sanitizer mismatch. Then run native disposable acceptance on the
final wire contract and wire the mapper's separate explicit preview and
durable one-attempt confirmation. Shared/replacement/format-changing writes
require their own authority and complete native impact evidence.

### TODO 028 guarded Minutes request preparation

`internal/minutesguard` now constructs provisional state, multipart preview and
exact material GET requests. Tests inspect the request method, local route,
CSRF field, declared MIME, original filename, body and exact revision headers.
Changed inputs, a cross-format request, shared associations, unsafe filenames,
unbound routes, a missing CSRF token and a non-loopback origin are refused.
This exercises request preparation offline. No authentication, transfer,
publication or CLI behavior was exercised in this milestone.
`go test ./internal/minutesguard`, `go test ./...`, `go test -race ./...`,
`go vet ./...` and `git diff --check` all exited 0. The request milestone was
published to the JJ-owned `origin/main` at
`be0b2175b973469e47d1550f99837499ccb67fad`. A clean `git archive` of that
commit reran the package with 70 passes and zero failures. The temp export
was removed at command exit. The Datatracker owner confirmed at this
milestone that `5894a6f4c` had no native implementation
or wire changes. Once the owner can supply an implemented pin, check the
request/response round trip in independent native disposable acceptance.

### TODO 029 guarded Minutes CLI and provisional HTTP proof

The opt-in `guarded-preview`, `guarded-upload` and `guarded-reconcile`
commands reuse authenticated preflight, exact target and actor checks, and
the original plan's lock and one-attempt journal. An `.html` or `.htm`
selection binds a standalone prepared HTML file. Legacy upload refuses those
formats. The renewed preview must match the reviewed state, source and
normalized representation before the guarded POST. The binding is sent only
in the one request header. Recovery uses authenticated state and exact
revision GETs and retains earlier verified evidence if a later read diverges.

Local HTTP fixtures passed creation and same-format revision for both
extensions. They also passed occupied state, changed normalization, stale
source, structured refusal, concurrent repeat, wrong downloaded bytes and
lost response. The compiled CLI separately exercised an HTM revision, two
previews, one committed fixture write with its response dropped, and GET-only
recovery of both revision downloads. The fixture checks the CSRF field,
auth cookie, transient binding, actual actor, revision and sole association.
No native Datatracker, archive write, deployment or shared environment was
used in this proof.

The first full Go run failed on the existing help test's `GET-only` wording.
The restored wording passed in the subsequent run. `go test ./...`,
`go test -race ./...`, `go vet ./...` and `go build ./...` then exited 0.
The compiled CLI proof ran under `DTMAP_GUARDED_FIXTURE_BINARY` against the
temporary `go build -trimpath` output. Fixture servers and temporary files
were closed or removed. [Commands and recovery](user-guide.md#guarded-minutes-commands).

Clean-archive acceptance used commit
`d3f4bfe63dd835b76a820627bd6db2527d874f87`, tree
`c0e6d987259b257fa8904e0daa1f06d2805b53e0`. The
`go build -buildvcs=false -trimpath` binary SHA-256 was
`919b6ff0f5c0e527c478cc0bc610e858c987ac556d647e868aa2279ad6027197`.
`go test -count=1 -json ./...` with `DTMAP_GUARDED_FIXTURE_BINARY` pointing to
that binary reported 951 passing tests and subtests, including 15 guarded
HTTP and CLI results, with zero failures. `go test -race ./...` and
`go vet ./...` passed from the same export, and the test command removed
`/tmp/jjparallel-map-guarded.5UOKGR2Q` on exit.

The Datatracker owner confirmed the provisional multipart fields and header.
JJ subsequently confirmed authorization for native state, preview and guarded
standalone creation and same-format revision. The coordinator assigned native
implementation to the Datatracker owner. TODO 030 below records independent
qualification at the committed native pin. Shared/replacement and cross-format
writes require a separate effects and authority contract.

### TODO 030 native guarded acceptance

`scripts/run-pdf-minutes-django.sh PATH-TO-COMPILED-DTMAP guarded` requires an
explicit full `DTMAP_DATATRACKER_REVISION`. It uses isolated Docker containers,
separate database and material paths, and standalone Pandoc HTML derivatives
for initial and revised HTML and HTM. The fixture binds loaded ORM state,
revision events and both stored and downloaded material independently. It
also checks the original file survives, that a stale binding leaves no
partial records or material, that an ordinary form can overtake a guarded
request, and that the CLI recovers a committed result via GET after the
fixture replaces the original successful response with HTTP 503.

The first preparation run stopped at the fixture's embedded image because
the native guarded path requires a single prepared file. That runtime
`/tmp/jjparallel-map.bJycNas5` was removed. The fixture now disables the image
for guarded runs and retains it for the other converter and adapter checks.
The retry on `7b52f70b85dc63c152f861873ed7317323885f90` prepared all four HTML
inputs with Pandoc 3.1.11.1 (verified binary digest above), passed five setup
checks, then the CLI exited 2 because the old native state route returned
404. The runner exited 1 with zero POSTs. Django confirmed database removal
and the wrapper reported `cleanup=yes` for `/tmp/jjparallel-map.4LA83hNT`.
This is old-pin refusal evidence.

Follow-up regression on published runner `8dd436702fcc1a1e50214bf7d8f0d26f751e1604`
built mapper binary `919b6ff0f5c0e527c478cc0bc610e858c987ac556d647e868aa2279ad6027197`.
`python3 scripts/check-minutes-upload-plan.py --binary PATH` passed 42 Markdown
CLI checks. `bash scripts/run-pdf-minutes-django.sh PATH adapter-formats` on
the same old native pin passed 67 assertions, 401 GETs and six fictional
PDF/TXT writes. Django removed the database and the wrapper reported
`cleanup=yes` for `/tmp/jjparallel-map.vUWeJbPM`. Both commands exited 0.
These regressions preserve the old baseline.

The positive run used mapper sources from `8dd436702fcc1a1e50214bf7d8f0d26f751e1604`
and `go build -buildvcs=false -trimpath`, binary SHA-256
`919b6ff0f5c0e527c478cc0bc610e858c987ac556d647e868aa2279ad6027197`.
The independent mapper ran against Datatracker
`608c56add9b5da0a8a46f854f9bc5b0eac61baab`. Pinned image IDs and Pandoc digest
matched the prior fixtures. `guarded` exited 0 with 67 assertions, 332 GETs
and 17 POSTs in two fictional scheduled standalone sessions. Ten preview
POSTs returned HTTP 200 without material changes. Four guarded POSTs actually
committed, including the one native 200 whose response was substituted with
503. One unguarded native form POST returned 302 and two stale guarded POSTs
returned HTTP 409 with no partial effects.

| Material | Document / link | Actual Person / event | Stored and downloaded normalized bytes |
| --- | --- | --- | --- |
| HTML `00` | `1` / `1` | `32` / `1` | 3,883, SHA-256 `9d60236c4ef1622293d8b91595c44118797a399911aa3cbbdaddb8ab1237e74b` |
| HTML `01` | `1` / `1` | `32` / `2` | 3,888, SHA-256 `0018640c4c004fb9de11b44cd9d3f4e77b19962b6e769979b569272b142edf76` |
| HTM `00` | `2` / `2` | `32` / `3` | 3,883, SHA-256 `9d60236c4ef1622293d8b91595c44118797a399911aa3cbbdaddb8ab1237e74b` |
| HTM `01` | `2` / `2` | `32` / `4` | 3,888, SHA-256 `0018640c4c004fb9de11b44cd9d3f4e77b19962b6e769979b569272b142edf76` |

The fixture separately verified the original input fingerprints, native
`clean_html` output, exact revision response type and bytes, BlobDB bytes,
canonical identity, sole link and unchanged old downloads. Missing
confirmation and changed prepared bytes stopped before any request. A second
process for the same attempt was blocked while the native revision was
committed and the response held. The original HTM revision command exited 4.
`guarded-reconcile` exited 0 and verified both exact revisions and Person `32`
using only authenticated GETs. The ordinary form later won an interleaving on
the HTM document and advanced it to `02`. The resumed guarded request refused
without altering the winner's document, links, revision events or files.

The current-pin `adapter-formats` regression exited 0 with 67 assertions,
401 GETs and six fictional PDF/TXT POSTs. The two new-pin runs removed their
databases and reported `cleanup=yes` for `/tmp/jjparallel-map.oiBz3MRU` and
`/tmp/jjparallel-map.FaEH1Sy7`. The original source trees were read via Git,
with no shared or live writes. Datatracker's separate six-test native suite
also covered the guarded PDF/TXT/Markdown endpoints, CSRF and storage
rollback. This mapper acceptance covers the single local-serving profile.

The final help-and-evidence commit `d595dba98926de257bc1511f8a51f05f3466a633`
(tree `fa581216bb8bde5d826dfcadb148b793fdce7e45`) was retested from a clean
Git archive. Binary SHA-256
`9a16fb06d68614fdbe82aa82f126fe98cf2554612a2ca23e47ade444dcd91483` repeated
67 native assertions, 332 GETs and 17 POSTs against `608c56add`. The HTM
revision retained the same normalized digest, and the fixture removed the
database and `/tmp/jjparallel-map.yUsSBe1t`. The first Go rerun passed 949
tests and subtests but failed the existing `public-directory` auth fixture
because the native runner's `umask 077` masked the intended public mode.
A separate clean archive using the normal test umask passed all 951 tests
and subtests and `go vet ./...`. Both archives and temporary binaries were
removed. Docker reported no remaining mapper-owned containers.

### MAP-04 Workslides selected-path proof

`bash scripts/check-workslides-selected-path.sh` exited 0. The recipe builds
from a read-only Git archive of the pinned producer fix and mapper Go source
unchanged from `38d5478`. It creates a fictional deck with selected nested PDF
and HTML paths containing spaces and different conventional files. Workslides
metadata generation and validation exited 0. The selected PDF SHA-256 was
`053b3af10d6c33905effa0a98db686f0949189bcef0378c98015b718b14085db`.
The conventional PDF hash was
`6a0a9b7b1358bc70907594429f2626b7531bbec57069f074a8fedd5c11139403`.

The mapper's offline plan selected the nested PDF, preserved the MCP
reference and presenter, mapped the reviewed title, and resolved the fictional
target through JSONL. Presenter credit remained retained metadata.
Substituting conventional bytes at the selected PDF path and altering the
declared but unselected HTML each returned exit 2 without a plan. The
validated manifest remained byte-identical. There were zero application
requests or writes. Cleanup removed `.jjparallel-map-workslides.6WEd4gSC`
from the lab filesystem.

### MAP-05 current Datatracker fork proof

The current local checkout was `jj/datatracker-grid-editor-integration` at
`7b52f70b85dc63c152f861873ed7317323885f90`. The committed application diff
from `dc80ea9` concerns recording corrections, including the shared meeting
URL module. The Minutes form, view, storage and download implementation files
did not change in that comparison. The separate runtime checked actual current
URL wiring with the native application.

Run `bash scripts/run-pdf-minutes-django.sh PATH-TO-COMPILED-DTMAP` with
`DTMAP_DATATRACKER_REVISION=7b52f70b85dc63c152f861873ed7317323885f90` for the
current-fork proof. The default revision remains the original pin. Set
`DTMAP_APP_IMAGE` and `DTMAP_POSTGRES_IMAGE` to the exact IDs below to reuse
those local images. The recipe only archives the verified full commit.
It emits sanitized assertions and removes the private working bytes. Regenerated
DOCX and PDF hashes can vary between runs.

The current-fork invocation exited 0 with the original pinned images.
Twelve GETs and one native multipart POST verified the empty fictional
session, actual Person and form, HTTP 302, active canonical Document `1` at
revision `00`, sole association `1` to session `260922`, and revision event
`1` by Person `32`. The 19,612-byte derivative and HTTP 200 download matched
SHA-256 `18523c3547e778a5e749dc9b0c9122107c97a19eae4a2e47f776eb76af6ab3a7`.
The fictional DOCX hash was
`7a7296a3d85b751344eecb089b0b6e23dfe50e9a0e1935956eec3565d851d685`.
Document and material paths matched the original proof below. Runtime
`/tmp/jjparallel-map.WdfHVoy8` reported `cleanup=yes`. Follow-up Docker
and filesystem searches found no owned containers or directories.
This evidence covers the pinned sources and fixture. Deployment compatibility
requires its own verification.

### MAP-06 implemented and qualified

JJ assigned [TODO 024](../TODO/024-initial-pdf-minutes-adapter.md). The
[upload contract](minutes-upload.md) covers explicit `pdf` selection from one
hash-bound prepared PDF up to 4 MiB, Linux and loopback, and initial creation
at `00` in one existing empty session. Snapshot intake remains Markdown.
The anonymous plan binds the explicit format, artifact and exact target.
Authenticated preflight and final submission recheck provenance, the actual
Person, native form, and that the target still has no Minutes.
Confirmation arms the durable per-plan attempt before sending `minutes.pdf`
as `application/pdf`. Canonical identity, active revision `00`, sole
association, revision actor and exact downloaded bytes are verified through
the existing observation chain. A PDF plan for an occupied target is blocked
without a proposed revision. The native form has no atomic expected-state
condition across clients. MAP-07–10 retain their deferred boundaries.

#### MAP-06 compiled adapter evidence

Mapper base `396f41bfc92282c9cb950a62a836a37ffcac97fd` plus the TODO 024
changes. `go build -o "$proof_build/dtmap" ./cmd/dtmap` exited 0 with Go
1.26.9 on Linux/amd64. Final binary SHA-256
`6f264c2d3e17f98539944725f856ad47b71e17087eee86f2525349690727106a`.

`bash scripts/run-pdf-minutes-django.sh "$proof_build/dtmap" adapter`
exited 0 on Datatracker `7b52f70b85dc63c152f861873ed7317323885f90` with the
same full image IDs listed below and LibreOffice 24.2.7.2. The run passed
35 assertions, 125 GETs, and exactly two fictional native POSTs. Offline
inventory and both PDF preparations exited 0. Upload planning used anonymous
GETs. Preflight used authenticated GETs and bound the original plan hash.

| Case | Result |
| --- | --- |
| Initial creation | CLI exit 0, native 302. Document ID `1`, `minutes-interim-2027-map-pdf-01-202701011100`, active revision `00`, sole association ID `1` to session `260922`, event ID `1` by Person `32`. Anonymous HTTP 200 downloaded the exact 19,612 bytes, SHA-256 `74af3badb3b649837bf6d2069ce3e22540dc2bc080a1db09bcbf86743c078d0f`. |
| Missing confirmation and stale prepared PDF | Each exited 2 before any POST or attempt marker. |
| Occupied session | Upload-plan exited 0 with a visible blocker and no revision proposed. Preflight exited 2. Original association and POST count were unchanged. |
| Concurrent repeat | While the native response was held after commit, the same plan's second process exited 2. It made no POST. |
| Post-commit failure | The fixture replaced native 302 with HTTP 503 on the wire. CLI exited 4 and preserved the armed attempt. A repeat and a separate now-stale empty-session plan each exited 2 without a new POST. |
| Reconciliation | CLI exit 0 using GETs only. Document ID `2`, `minutes-interim-2027-map-pdf-02-202701011100`, active revision `00`, sole association ID `2` to session `260923`, event ID `2` by Person `32`. Anonymous HTTP 200 downloaded the exact 19,612 bytes, SHA-256 `c74a7a0cc8259b43523e92baf5b38f7e40e675027221ba2ed65d33221548f189`. |

The original upload plan stayed byte-identical. No fixture cookie appeared in
the reports or receipts. The disposable database was torn down and
`/tmp/jjparallel-map.RuA7k3ev` reported `cleanup=yes`. The earlier successful
candidate run, before separating PDF retention from Markdown reads, also
reported `cleanup=yes` for `/tmp/jjparallel-map.eu7YRZ07`.

`go test ./...`, `go test -race ./...`, `go vet ./...`, and
`git diff --check` exited 0. Go fixtures exercised binary PDF selection,
an unexpected redirect, a dropped TCP response, and the existing Markdown
creation, revision and recovery paths. The earlier help-text assertion
failed before the GET-only wording was restored. The final compiled
`scripts/check-minutes-upload-plan.py --binary "$proof_build/dtmap"`
regression exited 0 with 42 checks of the Markdown planning interface.

TODO 024 implementation commit `4ff7c86dd282a0018905109d96edfdfd91ea5833`
was fast-forwarded to verified JJ-owned `origin/main` at
`https://github.com/computerscienceiscool/datatracker-artifact-mapper.git`.
Both the push and subsequent remote-head query exited 0. The query returned
that exact milestone hash before the status-only follow-up. Final runtime
listings found no owned proof containers or directories.

#### Exact committed-source rerun

The rerun built solely from `git archive 4ff7c86dd282a0018905109d96edfdfd91ea5833`
(tree `a99c27a9c4b6ac1574380c22dc492f17bc2cac86`). Two export build attempts
exited 1 before native execution. The shell selected Go 1.24.13 outside the
checkout, then an explicit Go 1.26.9 executable inherited the wrong compiler
directory. With that executable and its matching `GOROOT`,
`go build -buildvcs=false -trimpath -o "$proof_export/dtmap" ./cmd/dtmap`
exited 0. The resulting SHA-256 was
`f4efe8d542539f3466e4a53c340515419c68a840e2cb05eed96f965ab5455a69`.

The archived adapter runner and Markdown CLI probe both exited 0 using this
binary. On the same Datatracker and image pins, the run passed 35 assertions,
125 GETs and two fictional native POSTs. Both downloads were HTTP 200 and
matched their 19,612-byte inputs. Document `1` was immediately verified at
`00` with SHA-256
`58ac2664042bb135df3a4866b30b00114d2e322c04fecafe8663aeb231a5871b`.
GET-only recovery verified Document `2` at `00` with SHA-256
`874de5abb96591f3188e2d5e4f3fc0cced3c5962964cebdd5a54d15dc52e06e7`.
Each document retained its sole intended session association and recorded
Person `32`. The Markdown probe passed 42 checks. Django tore down the
disposable database, the runner reported `cleanup=yes` for
`/tmp/jjparallel-map.CS9hEcxx`, and the source export and binary in
`/tmp/jjparallel-map-commit.GwOybuTx` were removed.

### Worklist checks and delivery

- TODO 022 was published as `38d5478`. Its earlier local-only evidence is
  retained below.
- TODO 023 changes documentation and qualification scripts. Go/CLI behavior
  and the sibling checkouts retain their existing scope.
- `go test ./...`, shell syntax checks for both qualification runners,
  and `git diff --check` exited 0. The pinned native Minutes source-file
  comparison with `git diff --exit-code` exited 0.
- TODO 023 was committed as `5e50e9c17b222910e682e41ed68a6d62f3930d7d`.
  The fast-forward push to
  `https://github.com/computerscienceiscool/datatracker-artifact-mapper.git`
  exited 0. `git ls-remote --heads origin main` exited 0 and returned that
  exact milestone hash before the status-only follow-up. The supplied
  worklist is preserved as an untracked input.

## Original TODO 022 qualification

Base commit: `2406f9c` (Add exact-ID recording corrections and recovery).
Local TODO 022 is complete. Datatracker accepted one native PDF Minutes
submission in an empty fictional session. The final run passed 24 checks and
verified the public download against the selected file byte for byte. The
existing mapper CLI and interfaces keep their current scope.

## Local backlog and command contracts

The [local TODO index](../TODO/TODO.md) marks 001–021 complete within their
documented bounds. The [README command contracts](../README.md) and the
individual adapter guides describe the delivered behavior. At the original
checkpoint, README and SPECIFICATION still contained stale Minutes status text.
MAP-02 reconciled those summaries with TODO 016.

| Workflow | Local TODOs and representative commits | Command and operation boundaries |
| --- | --- | --- |
| Presentations | 005–014. `302662c` planning, `f99949d` proposals, `a692564` abstracts, `b529d24` approval, `7a96d44` revisions, `13a5c41` login, `a0cf162` attribution, `23a22fa` date checks, `db17187` related links, `a2f8fae` MCP context resolution. | `plan` is offline. Target and date checks observe server state. Authenticated review precedes the applicable write. Pending proposal upload, approval, revision and metadata edits are separate operations. |
| Minutes and editor | 001–004, 015–016. `fe568c0` inventory, `ee0b4da` mapping, `125059b` derivatives, `0489d19` editor handoff, `3e8dabf` editor plan, `6c41c89` editor import, `890b738` snapshot intake, `4b4a010` upload plan, `62ac98e` preflight, `d75ebd8` upload and recovery. | Inventory, `minutes plan` and `editor plan` are offline. Confirmed `editor import` writes to the editor. `editor receive` reads the selected immutable snapshot. `minutes upload-plan` uses anonymous GETs, `minutes preflight` uses authenticated GETs, and `minutes upload --confirm-upload` changes active Minutes. `minutes reconcile` is GET-only. |
| Recording references | 017–021. `ffc43ce` plan, `e5a19d1` target verification, `44bfc02` preflight, `53a595b` creation and recovery, `2406f9c` exact-ID corrections and recovery. | `recording plan` is offline. `target-check` uses anonymous GETs, and `preflight` and `correction-plan` use authenticated GETs. Confirmed `create` and `correct` write reference metadata, and reconciliation is GET-only. |

## Assigned qualification

PDF is already a supported offline Minutes derivative under TODO 003. The
reviewed submission chain under TODO 016 accepts Markdown only. The
[earlier native workflow investigation](minutes-upload-workflow.md) left PDF
upload unqualified. [TODO 022](../TODO/022-native-pdf-minutes-qualification.md)
records the bounded PDF evidence below.
Meeting/group/session/people provisioning is outside the current mapper
contract and would require coordination with Datatracker and central tracking.

### Final run evidence

| Boundary | Observed result |
| --- | --- |
| Offline preparation | Existing `dtmap inventory` and `dtmap minutes plan --minutes-format pdf --publish-minutes-format pdf` both exited 0. The plan bound the fictional DOCX SHA-256 `0803e49206f383d0f91b32d25a151cc0599a313dd7ee0f23f921e1d6068d0e6f` and the LibreOffice 24.2.7.2 PDF at `derivatives/pdf/minutes.pdf`. |
| Anonymous target observation | Four GETs returned 200. Session `260922` belonged to meeting `interim-2027-map-pdf-01` and group `map-pdf` (ID `18`). The session had no Minutes in the native API or database. |
| Authenticated preflight | Profile and upload form each returned 200 with the signed-in header. A separate anonymous Person API GET resolved the exact profile name to fictional chair Person `32`. The probe established the fictional session with Django's test login helper in memory. The form exposed the multipart file and CSRF controls. |
| Native write | One multipart POST to `/meeting/interim-2027-map-pdf-01/session/260922/minutes` with `minutes.pdf` and `application/pdf` returned 302 to `/meeting/interim-2027-map-pdf-01/session/map-pdf`. The only submitted fields were the file and native CSRF field. |
| Canonical record | Exactly one active Document was created, ID `1`, name `minutes-interim-2027-map-pdf-01-202701011100`, revision `00`. Its canonical `/doc/minutes-interim-2027-map-pdf-01-202701011100/` page and Document API returned 200. The session page linked to the canonical document page. |
| Association and actor | Exactly one SessionPresentation was created, ID `1`, for session `260922` at `00`. The association API matched the database. NewRevisionDocEvent `1` identified actual signed-in Person `32` at `2027-01-02T03:22:56.215325Z`. |
| Download and storage | GET `/meeting/interim-2027-map-pdf-01/materials/minutes-interim-2027-map-pdf-01-202701011100-00.pdf` returned 200 and `application/pdf`. The uploaded derivative, stored bytes and downloaded bytes were identical: 19,612 bytes, SHA-256 `1dfad17f8bb1bdce826ca58f95984b0f41da9935c0bbd816a78aac688f829e40`. |

The final run recorded 12 GETs and one POST. Each run used a fresh fixture.
The first run exited 1 before HTTP due to a model import in the probe. The
second exited 1 after a successful native POST because the probe expected a
direct PDF link on the session page. The pinned template links to the
canonical document page. The corrected run verified that link and checked
the material download separately. Both earlier runtimes were removed.

### Reproduction and cleanup

- Mapper source base `2406f9c1b5de35dc4ba8090bf44e02743a58a718`.
  `go build -o "$proof_build/dtmap" ./cmd/dtmap` exited 0 with Go 1.26.9
  on Linux/amd64. Binary SHA-256
  `593cda1d52db21b970d24181fabe78987a1cdd82421d2f8f1221847222c4c788`.
- `bash scripts/run-pdf-minutes-django.sh "$proof_build/dtmap"` exited 0 on
  the final run. It archived Datatracker
  `dc80ea9dd0847da0eedc375bed22884a6439379f` from the read-only source checkout.
  The local application image ID was
  `sha256:4cdb3f3bbb3a3ba0f280b8b8c07783a0a0d7017c864372cd864f522de6d7a07f`
  (Django 4.2.30). The PostgreSQL image ID was
  `sha256:526f86d93c6ea08fd3f1fe5605650cacc781b2c6013169a0ad8f42c7d3d84f32`.
- Runtime `/tmp/jjparallel-map.7Whap8dR` used the private
  `jjparallel_map` PostgreSQL instance, test database
  `test_jjparallel_map_pdf`, a private socket and material tree, and loopback
  port `18746` inside its own network-disabled app container. It published
  no host port. The fixture PDF, plan and transient build were removed.
  Django confirmed test-database teardown, the runner reported
  `cleanup=yes`, and Docker and filesystem listings found no
  `jjparallel-map*` resources. The temporary artifact path is retained here
  for interpretation of the recorded hash.

### Later Go adapter requirements

If separately assigned, extend explicit format selection through the current
upload-plan, preflight, confirmed upload and GET-only reconciliation chain.
For initial PDF creation, bind the single selected PDF, provenance, bytes,
format and exact empty-session target in the reviewed plan. Use the observed
multipart field and PDF filename/MIME, revalidate the signed-in Person and
form immediately before POST, and arm the durable attempt guard first.
Recognize the expected session redirect and verify active revision `00`,
exact identity and sole association, event actor and exact downloaded bytes
before recording success. Retain existing reviewed plans, receipts and the
Markdown contract. Keep PDF revision, shared/replacement operations, format
changes, and real archive adoption outside this qualification.

## Ownership and unresolved dependencies

- The Go mapper owns artifact validation, reviewed target mappings, plans,
  and adapters for supported operations. Current native evidence covers
  initial PDF creation on the pinned disposable target.
- Bring missing or ambiguous presentation source metadata to Workslides.
  The portable `meeting_context` identifies the MCP source. Reviewed target
  IDs belong to the mapper's mapping. No Workslides change is needed for the
  assigned Minutes PDF qualification.
- Bring unavailable native operations or missing identity, revision, scope or
  actor evidence to Datatracker. The pinned target supplied the evidence for
  this slice. A later adapter needs separate assignment and mapper-specific
  qualification. Keep credentials and cookies in the private authentication
  flow and out of the report and evidence.

## Checks

- `go test ./...`, `bash -n scripts/run-pdf-minutes-django.sh` and
  `git diff --check` exited 0. Native requests and writes were limited to
  the disposable Datatracker fixtures.
- Scope of the local commit: TODO 022, TODO index, this report, runner,
  isolated Django settings and native probe. Push: none.
- Prior qualification, as recorded in the local TODOs: TODO 015 passed 51
  real-editor round-trip checks. TODO 016 passed 34 authenticated preflight
  checks with GET only and 52 submission/recovery checks including three
  fictional POSTs. TODOs 017–021 record offline checks, anonymous target GETs,
  authenticated preflight GETs, and disposable confirmed create/correct
  checks. Those proofs were not rerun for this handoff.

Next: JJ should bring the absolute path
`/home/jj/lab/cswg/datatracker-artifact-mapper/docs/coordination-26-09-status.md`
back to the coordinator for central tracking. The supported MAP-07/08 phases
are qualified and their broader write contracts remain gated. MAP-09/10
stay deferred.
