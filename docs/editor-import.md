# Confirmed Grid Editor import

Mapper local TODO 015, slice B · implemented December 30, 2026.

The mapper can import one reviewed Markdown draft into the existing generic
Grid Editor API and record its document association privately. It does not
publish or approve Minutes. [Read-only snapshot intake](editor-snapshot-receive.md) completes local TODO 015 slice C.

## Import one saved plan

First create and read the [offline editor plan](editor-import-plan.md), including
its separate `editor-request.json`. Resolve any content/asset blockers before
continuing. Then run:

```sh
./bin/dtmap editor import \
  --plan /work/editor-plan/editor-plan.json \
  --confirm-import
```

This command makes a real `POST /api/documents` to the **saved loopback editor
origin**. It never guesses another service, creates a Datatracker record, uses
Datatracker cookies, or opens a browser. No password/account setup is needed for
the editor's existing local automation policy. That policy is not authentication
as JJ, Steve, or another human. Remote capability/session integration is outside
this adapter's initial scope.

Import is currently qualified on Linux. Planning remains separate and offline.
All source, catalog, map, evidence, prepared Markdown and request bytes are
revalidated before the POST. A blocked plan, changed payload, changed source,
invalid intent or missing confirmation fails before a request. Confirmation is
an explicit caller action; the tool does not infer team acceptance or personal
review/understanding by JJ.

## Retry the same intent

If the response is lost or the importing process exits, preserve the original
plan directory. Run the **same command with the same saved plan** again. There
is no automatic application retry loop. Each deliberate confirmed retry sends
the same exact body and `Idempotency-Key`. Do not generate a replacement plan to
recover an uncertain attempt: that would create a different key/import intent.

Before any POST, the importer writes and syncs an `outcome-unknown` attempt
entry containing the exact plan binding, origin, request hash and retry key.
Both file and directory synchronization must succeed first. A lost response
keeps this conservative pending state; it does not create a success association.
The editor's existing idempotency behavior must return the original document
for an identical retry. Reusing the key for changed content is not permitted.

A private advisory lock prevents concurrent invocations on one plan directory.
Linux releases it when the process exits, even after SIGKILL. Its empty
`.editor-import.lock` file remains intentionally; it does not require stale-lock
deletion before retry. A copied plan in another directory still carries the
same key, and server idempotency remains the duplicate-prevention boundary.

## Request and response checks

This adapter uses the existing document lifecycle API; it does not choose or
change browser/peer live transports. The HTTP client is limited to literal
loopback destinations. `localhost` is
dialed via loopback IPs without DNS. Environment proxies, cookie jars and
redirects are disabled. No cookie, authorization capability or browser-handoff
value is sent or saved. HTTPS retains normal certificate verification; an
untrusted local certificate fails rather than being bypassed.

Each invocation has a 10-second client limit; connection, TLS and response-header
limits are also bounded. The client does not follow a redirect even to another
local origin. Error bodies and network-error details are not copied into public
diagnostics or receipts because they may contain unrelated private information.

The accepted create responses are 201 with `created: true` and idempotent 200
with `created: false`. The importer checks a bounded strict JSON response,
required document ID, exact title, content byte count and SHA-256, and format
when supplied. The returned editor URL must be exactly the expected same-origin
`/?doc=DOCUMENT_ID` URL. Missing, conflicting, malformed or foreign response
values never become a successful association. Response metadata is the editor's
acknowledgment; it is not a cryptographic attestation or a fresh browser test.

## Private state and recovery

Original plan and request files are never changed. Additional files live in
that private plan directory; generated files are mode 0600 on Linux.
Input state must have no group/world permissions, and the directory must be
private. Child state symlinks are refused.

| File | Purpose |
|---|---|
| `.editor-import.lock` | Empty advisory-lock file; harmless after process exit. |
| `editor-import-attempt.json` | Bound intent plus chronological pending, rejected and verified attempts. A verified entry includes validated reply metadata. |
| `editor-association.json` | Initial source/Minutes/Markdown/target-to-editor-document provenance, request hash/key, document ID/URL and verification time. |
| `editor-import-result.json` | Latest import/recovery result and observed HTTP status. |
| `editor-import-result.md` | Readable receipt with request outcome and recovery guidance. |

Successful associations are not overwritten. A mismatching existing association
or corrupt/mismatched attempt causes refusal without another POST. A verified
checkpoint can recreate a missing association or result file after interrupted
local finalization, without contacting the editor again. A repeated known success
returns `already-imported` and makes no new request. The association binds the
initial import bytes, not the live document's current contents.

The saved plan/request, attempt and association carry the provenance needed for
later snapshot intake. Original source paths and Datatracker target IDs stay in
mapper-owned state, not generic editor metadata. The Markdown content itself is
sent exactly as reviewed and may contain private meeting text.

Earlier slice-A plans, whose capability snapshot says import was unimplemented,
remain usable: the importer accepts that exact known historical profile only
after current revalidation and `--confirm-import`. It does not rewrite those
plans or silently relax content/target/payload checks.

## Output and failures

Successful stdout is one JSON object with classification, document ID/editor
URL, association/result paths and whether this invocation attempted a POST.
Diagnostics are stderr-only. `editor receive` is a separate GET-only operation;
Minutes publication is a [separate confirmed operation](minutes-upload.md);
editor import/receive still never publishes.

- Exit 0: verified import or recovery of a previously verified import.
- Exit 4: preflight, confirmation, plan, permission, lock or saved-state failure
  before a new request.
- Exit 5: a request was attempted but was rejected, could not be verified, or
  could not finish its receipts; also used if success output cannot be emitted.

Read the checkpoint and result before interpreting an error as “no document
exists.” A timeout, crash or malformed acknowledgment can leave a document on
the server. Retrying the same saved intent is the supported recovery path.
Missing/corrupt provenance is not repaired by guessing a different document.

## Verification and reproduction

Full mapper Go tests, race checks and vet passed. Deterministic HTTP fixtures
cover lost responses, same-key retry, concurrency, checkpoint write failure,
timeouts, response mismatches, redirects, private state, legacy plans, blocked
content and association preservation.

The real CLI proof used an archive of qualified editor `e4acdc4`, its actual
lifecycle API and real Node/Automerge initializer. It accepted one fictional
document, killed the importer before its response arrived, restarted the editor
on the same state/endpoint, then verified 201 → 200 retry behavior, one retained
document, matching saved text/replica, unchanged inputs and private receipts.
The helper HTTP proxy and API runner were test fixtures; browser/DTLS/two-host
qualification was not rerun and no working editor checkout was changed.
Prepared Markdown was a converter-independent fixture; conversion has separate
local TODO 003 evidence. This run qualifies the importer and recovery path.

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o /work/dtmap ./cmd/dtmap
python3 scripts/check-editor-import.py \
  --binary /work/dtmap \
  --editor-root /path/to/grid-examples/ex3.5-grid-editor-dtls \
  --go /path/to/go/bin/go \
  --output /work/editor-import-proof.json
```

Use the existing pinned editor dependencies, Node and Go 1.26.9 for the recorded
proof. The script uses cached modules with downloads disabled and a private
archive/cache/runtime; installed sidecar dependencies are read-only inputs.
Owned processes, proxy and temporary runtime are removed on completion.

[33-check real-editor proof](evidence/editor-import-cli.json) ·
[Current 57-check offline regression](evidence/editor-import-plan-regression.json) ·
[Toolchain and source hashes](evidence/editor-import-verification.json).
No account, actual MCP archive, shared service, Datatracker material, reviewed
snapshot, team approval or publication was changed by this qualification.
