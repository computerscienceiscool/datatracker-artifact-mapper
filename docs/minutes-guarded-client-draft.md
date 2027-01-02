# Guarded Minutes response validation draft

TODO 027 prepares mapper-side validation for the provisional Datatracker
proposal at `88631afdb`. The Datatracker worker confirmed the field grouping,
canonical decimal strings and provisional `Datatracker-Minutes-Preview`
header for fixtures. Mapper CLI wiring is exercised against a local HTTP
server under TODO 029. Native conformance requires an implemented pin.

`internal/minutesguard` prepares requests and consumes supplied HTTP responses.
The guarded CLI calls it through the existing authenticated loopback client.
The established uploader uses its existing separate form path. Both writers
use the same lock and attempt file for one retained upload plan.

TODO 028 adds requests for the local state GET, explicit multipart preview
and exact revision downloads. Preview verifies the source size and digest
before packaging the original filename, MIME and bytes with the CSRF token.
The caller must use the existing authenticated loopback client and explicitly
authorize preview transfer. The request is sent to `/minutes/preview` and
has no replay body or binding header. Recovery GETs require the canonical
revision and extension with explicit media type and identity encoding.

The guarded commands revalidate the upload plan and preflight, including
actor, target, native form and standalone scope. Upload obtains a fresh
preview and compares the complete non-secret review. It places the fresh
binding on the one guarded request, saves durable uncertainty before sending,
and reconciles through authenticated state and exact material GETs. A
structured pre-mutation refusal survives in the journal and does not open a
retry. See the [command examples](user-guide.md#provisional-guarded-minutes-commands).

## Candidate response fields exercised by fixtures

| Response | Required draft shape |
| --- | --- |
| State | HTTP 200, `schema_version: 1`, `code: "state"`, and `state` containing kind, target, actor ID, validator identity, canonical name, document and links. Explicit absence is a null document and an empty link array. State can also report `current`, `deleted`, `name_collision`, or `ambiguous`. |
| Preview | HTTP 200, `preview_ready`, same state, operation, source fingerprint and normalized representation. Validate a future UTC RFC3339 expiry and an opaque transient binding. Only the non-secret review evidence is returned to the caller. |
| Confirmed write result | HTTP 201 `created` for a creation or HTTP 200 `revised` for a revision, with committed state including the output fingerprint. A valid receipt reports a commit. Final verification still needs an independent authorized state observation and exact revisioned download. |
| Pre-mutation refusal | The exact agreed status and code pair. These are 409 `state_changed` or `unsupported_scope`, 403 `forbidden`, and 422 `invalid_input` or `preview_expired`. A generic middleware response, missing response, malformed JSON, redirect, unrelated 4xx or 5xx remains uncertain once an attempt is sent. |

All JSON responses in this draft require `Cache-Control: no-store`. State
binds the explicit loopback origin, group ID/acronym, meeting ID/number, session
ID and authenticated Person ID, which remains distinct from the current
revision event's actor. Documents include canonical ID/name, owner group,
revision, last revision event ID and actor, revisioned download route and
stored representation. Links are sorted by numeric association ID and include
the owner group, session ID and linked revision. Decimal IDs and revisions
are strings. Sizes are bounded JSON integers. Digests are lowercase SHA-256.

The draft reader limits response JSON to 64 KiB and accepts a nonempty source
up to 4 MiB and an expected normalized representation up to 16 MiB. These
are client-side draft bounds, subject to agreement when qualifying the native
interface. The expected media type includes the native charset when supplied.
The stored extension distinguishes `.html` and `.htm`.

## Validation exercised independently

- An explicit preview must match exact preflight state and original source
  filename, declared MIME, size and hash. A renewed preview may change its
  binding and expiry. Validator, input, state and normalized evidence stay
  identical to the reviewed values. The original and expected stored hash
  can differ, including for HTML/HTM.
- Only standalone creation or a same-format revision can produce a mock
  review. Shared or ambiguous scope remains outside the draft write
  contract. The separate `impact-plan` continues to report observed effects.
- Reconciliation requires the reviewed identity, expected active revision
  `00` or next revision, stable sole association, actual revision actor and
  a new event for a revision. It verifies the exact revisioned response
  against the preview hash. The prior revision download must also match for
  a revision. Requests are checked for the expected `Accept` media type and
  explicit identity content encoding, and the response's media type, byte
  count and digest must agree. Validation does not depend on binding expiry.
- The fixtures reject malformed and inconsistent results, including
  duplicate keys, changed source, expired binding, wrong actor or link, and
  mismatched bytes. Neither a known refusal nor an uncertain result reopens
  attempt intent.

## Native integration dependency

The Datatracker owner needs to deliver authenticated state, non-mutating
preview and the opt-in guarded POST. The proposal requires the
native form and guarded path to participate in the same lock and reject
stale coordinates and sanitizer identity before any side effect. The mapper
then needs the implemented wire contract, disposable verification of the
preview-to-material bytes (including charset, extension and content
negotiation), and native stale-state, concurrent ordinary-form, and
storage/response failure tests. Use the exact implemented fork pin and
separate disposable mapper state. Build `dtmap` from its published commit and
run both HTML and HTM through initial and same-format revision command
sequences in the guide. Assert canonical identity, actual actor, the sole
link, old and normalized new bytes, rejected-state invariants, the one-attempt
marker, and GET-only recovery after losing a committed response. Include the
pinned native Markdown/PDF/TXT regression checks. Record pins, request counts,
and cleanup without retaining bindings or credentials.

TODO 030 adds the `guarded` mode of `scripts/run-pdf-minutes-django.sh`.
Use an explicit full Datatracker revision, the pinned app and Postgres images
from the status report, and Pandoc for the standalone DOCX-to-HTML fixture.

```sh
DTMAP_DATATRACKER_REVISION="$native_commit" \
  bash scripts/run-pdf-minutes-django.sh "$mapper_binary" guarded
```

The proof starts new network-disabled containers, archives the provided
Datatracker commit, and removes its disposable database and fixture bytes.
It compares the CLI preview and attempt evidence with Datatracker ORM and
storage observations and tests a stale guarded request overtaken by the
ordinary native form. The earlier pin without native guarded routes stopped
at HTTP 404 with no POST. Positive acceptance needs the implementation pin.

No mock test proves a deployed endpoint, sanitizer equivalence, or atomic
server behavior. The first proposal is standalone only. Authorization and
complete impact/state evidence for shared, replacement and format-changing
writes still require separate scope approval.
