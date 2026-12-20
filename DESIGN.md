# Datatracker mapper and collaboration-editor design

JJ clarified on December 19 that this mapper owns mapping slides, artifacts,
and metadata to Datatracker. Workslides generates those inputs. The current
mapper scope is documented in [docs/mapper-design.md](docs/mapper-design.md),
including the initial offline presentation-manifest planner.

This file also tracks the generic capabilities to propose to the separate
collaboration-editor project. It is a draft for that project's maintainers;
it does not authorize this repository to modify the editor.

The current actionable draft is
[docs/collab-editor-requirements.md](docs/collab-editor-requirements.md).
It specifies generic Markdown/text document import, opening by stable ID,
immutable snapshots, and snapshot export. It intentionally contains no MCP,
Datatracker, meeting, or other client-specific fields.

The mapper-only design is separate at
[docs/mapper-design.md](docs/mapper-design.md).

The remainder of this file is a rejected historical draft retained only to
show earlier assumptions that were superseded. Do not use it for design or
implementation.

## Rejected historical draft

## Command contract

Use the standard-library `flag` package rather than a CLI framework.  This
keeps the binary easy to audit, has no transitive runtime dependencies, and is
sufficient for the small stable command surface.

```
dtmap [plan] --manifest PATH --kind slides|minutes --meeting NUMBER \
  --session ID --output-dir DIR [--artifact KEY] [--artifact-dir DIR] \
  [--datatracker-url URL] [--format files|json]

dtmap upload --plan PATH --cookie-jar PATH --confirm-upload
dtmap version
```

`plan` is the default command.  `--manifest`, `--kind`, `--meeting`,
`--session`, and `--output-dir` are always explicit; there is no working-
directory discovery, stdin manifest mode, implicit meeting, or inferred
material kind.

For pipe-and-filter use:

```
dtmap plan ... --format json | jq -e '.eligible_for_upload'
```

`--format files` (the default) writes the two required review files and emits
only their paths as one JSON object on stdout.  `--format json` writes the
same files and emits the full canonical `submission-plan.json` on stdout.
Human diagnostics, progress, and errors always go to stderr.  No command
prints logs, cookies, HTML, or other non-JSON data to stdout.

Exit statuses are stable and documented:

| Code | Meaning |
|---:|---|
| 0 | Command completed; a plan may contain policy blockers. |
| 2 | Invocation, manifest, path, or input validation failure; no plan was written. |
| 3 | Output could not be written atomically. |
| 4 | Upload was refused before a POST (ineligible/tampered plan, missing confirmation, or incompatible target). |
| 5 | An upload POST was attempted but its result could not be safely verified. |

The distinction between an invalid input (exit 2) and a valid plan with
blockers (exit 0, `eligible_for_upload: false`) is important to automation:
the latter is a useful review artifact.  Consumers must test the JSON
`eligible_for_upload` field before scheduling upload.

## Package layout

```
cmd/dtmap/main.go                 process boundary, flags, exit statuses
internal/manifest/                strict manifest decode and artifact resolution
internal/plan/                    pure mapping, blockers, canonical plan schema
internal/report/                  deterministic Markdown rendering
internal/output/                  atomic, permission-conscious plan writes
internal/target/                  URL and route validation
internal/upload/                  Milestone 2 only: form compatibility and POST
internal/testdata/                tiny deterministic fixtures
```

The `manifest`, `plan`, `report`, and `target` packages are pure Go and accept
paths, readers, and values through explicit interfaces.  Only `main`,
`output`, and future `upload` touch process state, the filesystem, or HTTP.
This makes all mapping rules offline-testable.

## Planning data flow

```
flags -> validate target -> decode manifest -> resolve + hash artifact
      -> map fields + blockers -> canonical plan -> Markdown report + atomic files
```

All phases run before creating output files.  The output writer creates the
specified directory only when the plan is valid enough to report, writes each
file as a mode-0600 temporary file in that directory, fsyncs it, then renames
it.  Existing `submission-plan.json` or `.md` causes a failure unless an
explicit future `--overwrite` option is approved; an automation run must not
silently replace a reviewed plan.

Path resolution uses the manifest directory as its root, or the explicitly
provided `--artifact-dir`.  Resolve symlinks for both root and artifact, then
require `filepath.Rel(root, artifact)` not to be `..` or begin `..` plus a
separator.  Absolute artifact values are rejected.  This closes both lexical
`../` and symlink-escape paths.

Hashes are lowercase SHA-256 hex.  When `artifact_sha256` declares a selected
artifact, the byte stream is checked while it is hashed; a mismatch is an
input error.  The computed byte count and hash are always recorded in the
plan, including when the manifest declared no hash.

## Canonical plan schema

`submission-plan.json` is the API.  It is formatted by `encoding/json` with a
newline, contains no timestamps, host environment, credentials, or unstable
map order, and begins with `schema_version: 1`.  File paths are absolute,
cleaned paths because the plan must be executable from another directory.

The essential shape is:

```
{
  "schema_version": 1,
  "operation": "slides-upload" | "minutes-unsupported",
  "eligible_for_upload": false,
  "blockers": ["..."],
  "warnings": ["..."],
  "target": {
    "base_url": "http://127.0.0.1:8000",
    "meeting": "990",
    "session": "36229",
    "form_route": "/meeting/990/session/36229/slides"
  },
  "artifact": {
    "manifest_key": "pdf",
    "path": "/absolute/path/presentation.pdf",
    "extension": ".pdf",
    "bytes": 123,
    "sha256": "..."
  },
  "mapping": { "title": "..." },
  "sidecar": { "presenters": [], "summary": "..." }
}
```

Structs, not `map[string]any`, define this schema.  A plan reader rejects an
unknown schema version, unknown operation, malformed hash, non-loopback URL,
route that does not exactly match the structured target, and path outside the
recorded artifact root.  Upload also re-hashes the artifact before constructing
its request, preventing a planned file from being swapped later.

`summary_status: generated-unreviewed` is a blocker.  A reviewed value has no
such blocker.  Presenters, date, summary, links, source, tool version, all
non-selected artifacts, and declared hashes remain in `sidecar`; none is
invented as a Datatracker form field.  Minutes produces a valid plan whose
operation says the upload workflow is unsupported and whose blocker names that
fact.  It is never routed to slides.

## Target safety

Parse the base URL with `net/url`, require `http`, no userinfo, no path/query/
fragment, and an explicit hostname.  Accept only `localhost`, `127.0.0.1`, or
`::1`; resolve `localhost` and reject it if any result is non-loopback.  The
default is exactly `http://127.0.0.1:8000`.  The normalized URL and derived
route are recorded separately so URL escaping cannot change routing.

Meeting and session are decimal identifiers validated before route creation.
They are stored as strings to preserve the external API form and avoid integer
width assumptions, but leading zeroes are rejected for a canonical route.

## Milestone 2 form adapter

Do not include a network implementation in the first release.  When Milestone
1 output has been reviewed, `internal/upload` should do this sequence:

1. Read and revalidate the plan, require an eligible `slides-upload` plan,
   re-hash the artifact, and require `--confirm-upload` in that invocation.
2. Load the Netscape cookie jar from its explicit mode-0600 path.  Never accept
   a password, cookie value, bearer token, or `Cookie` header as a flag or in
   environment-derived configuration.
3. GET the exact recorded route with redirects disabled.  Reject a redirect,
   non-200 response, login page, unexpected final URL, missing CSRF token, or
   page that does not identify the requested meeting and session.
4. Parse the form with `golang.org/x/net/html` (a deliberately small,
   explicitly pinned build dependency).  Require `method=post`, multipart
   encoding, `file`, and `title` fields.  Only accept known optional fields
   after they have source-backed semantics.
5. POST multipart only to the recorded route, carrying the CSRF form field and
   the matching cookie jar.  By default send `title` and `file` only.  Never
   send the Datatracker `approved` field: for a manager it would auto-approve;
   without it the current form creates a proposal.  An active-revision mode is
   a separate future reviewed option with explicit form evidence and test
   coverage.
6. Treat redirects, HTML error forms, unknown success shape, and target
   identity changes as failures.  On a recognized success, record the result
   classification (`proposal-pending` or `active-revision`), material URL or
   submission URL, revision if present, and redacted HTTP metadata in
   `upload-result.json` and `.md` beside the plan.

The installed source supports the route and fields used for compatibility
checking: `ietf/meeting/urls.py` registers
`/meeting/<num>/session/<session_id>/slides`; `UploadSlidesForm` declares
`file`, `title`, and role-dependent `approved` / `apply_to_all`; the view
creates a pending `SlideSubmission` when `approved` is false.  The browser GET
is therefore a compatibility check, not a claim that the HTML form is a
stable public API.

## Test strategy

Use only the Go standard `testing` package for Milestone 1.  Table-driven
tests cover every required acceptance case, canonical JSON/Markdown golden
files, stable exit codes, symlink escape, output collision, and no-output-on-
invalid-input.  Fixtures contain short fake PDFs and no credentials.

Milestone 2 uses `httptest.Server` bound to `127.0.0.1` to exercise CSRF GET
then multipart POST, title/file field selection, missing confirmation, login
redirect, target mismatch, artifact replacement, unsupported form shape, and
redaction.  A test against JJ's installed Datatracker remains opt-in and is
not part of `go test ./...`.

## Delivery order

1. Implement and test the pure plan engine plus the two required output files.
2. Run it manually against one real artifact directory and review its JSON and
   Markdown before adding any HTTP package.
3. Add the default-safe proposal adapter, test it against an `httptest` form,
   then perform one explicitly reviewed local upload.
4. Consider active revision uploads and minutes only after source-backed form
   contracts and separate review.
