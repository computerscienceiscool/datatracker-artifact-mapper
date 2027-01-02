# Read-only Minutes upload plans

Mapper local TODO 016 established the Markdown path. TODO 024 added initial
PDF creation. TODO 025 added same-format PDF revisions and the TXT path.

This command prepares a private proposal for **one** existing Datatracker
group/meeting/session. It observes public target state with anonymous GET
requests and binds the explicitly selected artifact and its provenance.
It does not submit a material or change the editor.

## Commands

Choose one prepared derivative:

```sh
./bin/dtmap minutes upload-plan \
  --minutes-plan /work/prepared/minutes-plan.json \
  --publish-minutes-format markdown \
  --output-dir /work/new-minutes-upload-plan
```

Or choose one previously received immutable editor snapshot:

```sh
./bin/dtmap minutes upload-plan \
  --snapshot-receipt /work/received/snapshot-receipt.json \
  --publish-minutes-format markdown \
  --output-dir /work/new-snapshot-upload-plan
```

Exactly one input and exactly one publication-format flag are required.
Select `pdf` or `text` with `--minutes-plan` to plan a PDF or TXT operation.
The snapshot intake path accepts Markdown. The command uses the selected prepared
or received artifact without conversion.
An existing, nonempty prepared publication selection must agree with the flag.
The original preparation and snapshot receipts remain unchanged.

No login is needed for this public observation. Saved sessions are not read,
and there is no cookie-jar or confirmation option on this command. A server
that requires authentication for these resources is refused. A successful
plan does not establish upload permission or identify an acting account.

## Input validation

Prepared plans reuse the source/catalog/map/evidence and derivative-file
checks used by editor planning. Received snapshots additionally recheck the
saved import plan, verified import attempt, exact association, snapshot
metadata, received bytes and receipt. The editor is not contacted again.

The selected Markdown must be nonempty UTF-8, at most 4 MiB, without a NUL or
UTF-8 BOM. A BOM is refused because Datatracker removes it during upload; this
slice promises no silent normalization. LF and CRLF bytes are preserved.
Images, unresolved links, raw HTML and extra derivative assets appear as
content blockers. The plan does not host or copy assets. Source review flags
remain visible and are not automatically considered resolved.

A PDF must be the single standalone main file in its prepared derivative
bundle, with its recorded hash and size, a `%PDF-` header, and at most 4 MiB.
TXT must also be the single standalone main file and be nonempty UTF-8
without BOM/NUL, at most 4 MiB. The exact selected bytes are retained.
Datatracker performs native file validation during submission.

Inputs are revalidated after the GET sequence as well as before it. A change
during observation prevents a successful plan. These checks do not authenticate
a human reviewer or prove that conversion preserved every source detail.

## Target observation

The saved mapping supplies the loopback origin and exact target. There is no
server override. The existing loopback client disables proxies, redirects and
cookies; requests are bounded and lists must be complete and unpaginated.

The command independently resolves session → meeting and session → group.
That check matters because the actual upload view does not validate the
meeting segment in its URL against the supplied session ID.

When no Minutes association exists, the report proposes creation at revision
`00`. Otherwise it records:

- Current document ID, name, title, revision and uploaded filename.
- SHA-256 and byte count of the current stored file.
- Every observed linked session, group and revision.
- The expected following revision and a root-relative canonical document URL.

Ambiguous Minutes, wrong document types/owners, stale or duplicate links,
cross-meeting sharing, incomplete lists, unsupported filenames, unavailable
files, redirects and failed requests are refused. The current stored file is
read for evidence; it is never replaced or copied into the input artifact.

Shared Minutes and a current file with an extension different from the
selected artifact receive visible blockers. Replacement is outside this
plan. An occupied PDF plan saved as blocked under the earlier initial-only
contract stays blocked. Prepare and review a fresh plan for a supported
same-format revision.

This is a point-in-time observation, not an atomic snapshot or a reservation
of the next revision. The server can change between GETs or afterward. Every
source binding, target, revision, link, permission and acting account must be
checked again before a future write. The inspected form has no checked-revision
token, so a client-only stale-state check cannot eliminate the final race.

## Private output and flags

The output directory must be new, with an existing parent, and outside the
source archive and input bundles. Symlink aliases into those inputs are
refused. Linux verification checks mode 0700 for the directory and 0600 for:

| File | Contents |
|---|---|
| `minutes-upload-plan.json` | Input/provenance binding, selected artifact hash, verified target, current material state, proposed action, time and blockers. |
| `minutes-upload-plan.md` | Readable proposal with current revision and affected sessions. |

`target_verified_online` is true only after successful target checks. The separate command is now available, so fresh records report
`upload_implemented: true`. These flags remain false: `authenticated`,
`permissions_checked`, `actor_verified`, `eligible_for_upload`,
`server_mutation_attempted`, and `team_approval_verified`. No cookies, tokens, passwords or capability values
are stored. Local paths and meeting context remain private.

The future form submission will immediately change active Minutes. An identical
POST can allocate another revision even with the same retry header. The executor
must therefore record and reconcile uncertainty rather than automatically
repeat an upload. See [the verified workflow](minutes-upload-workflow.md).

## Verification and limits

- [42 real CLI checks](evidence/minutes-upload-plan-cli.json) used fictional
  prepared data and loopback API fixtures. They covered create/revise/shared
  plans, input hashes, private output, target refusals, changed inputs and the
  full saved import → receive → snapshot-plan chain. Converter evidence and
  those API responses were fixtures, not a fresh converter or deployed editor.
- [Actual Datatracker compatibility proof](evidence/minutes-upload-plan-django.json)
  ran the real binary against a disposable WSGI application at Datatracker
  `c621538`, private PostgreSQL and actual material storage. Nine checks passed
  using 26 anonymous GETs and zero planner POSTs. Setup created only fictional
  Minutes; the planner preserved revision `00` while observing create, revise
  and shared cases.
- Focused unit tests cover local receipt/provenance tampering, incomplete or
  incompatible API states, changes during GETs and CLI invocation guards.
  Exact commands, hashes and cleanup are in the
  [verification record](evidence/minutes-upload-plan-verification.json).

Reproduce the CLI fixture proof with:

```sh
python3 scripts/check-minutes-upload-plan.py --binary ./bin/dtmap
```

For the actual-application proof, use the private archived-code/database runtime
documented in [the workflow probe](minutes-upload-workflow.md). Copy
`scripts/probe-minutes-workflow.py` into that runtime as
`/proof/minutes_workflow_probe.py`, the built mapper as executable `/proof/dtmap`,
and `scripts/probe-minutes-upload-plan.py` as `/proof/run_probe.py`. The existing
disposable settings, database guards, private material directory and network-none
containers remain required. Execute `/proof/run_probe.py`; require nine checks
and preserve `django-plan-results.json` before removing the private runtime.
The WSGI listener uses an OS-assigned loopback port inside the isolated container.

**Publication is now separate:** [authenticated preflight](minutes-preflight.md)
and [confirmed upload/GET-only recovery](minutes-upload.md). Shared/replacement
execution and additional formats remain outside the initial uploader scope.
