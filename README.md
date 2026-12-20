# Datatracker Artifact Mapper

`workslides` creates slides, artifacts, and AI-generated metadata from the
team's presentation format. **This separate project maps those outputs to
Datatracker, including slides.** It also owns the planned MCP minutes mapping
workflow. It does not generate slides or modify Workslides.

## Offline submission plans

Requires Go 1.26 or newer; tested with the already-installed Go 1.26.9.
The form adapter uses the pinned `golang.org/x/net/html` parser.

```sh
make test
make build
./bin/dtmap plan \
  --manifest /path/to/presentation.json \
  --kind slides \
  --meeting mcp-503-cswg-workshop-status \
  --session 36233 \
  --output-dir /tmp/new-dtmap-plan
```

`plan` is also the default command. Inputs and targets must be explicit. The
output directory must be new, outside the artifact directory, and have an
existing parent. The tool refuses to replace an existing plan. It writes
`submission-plan.json` and `submission-plan.md` with mode 0600 in a mode-0700
directory. Each file is finalized atomically; wait for successful command exit
before reading the completed pair.

The default artifact is `artifacts.pdf`. `--artifact KEY` selects another
artifact explicitly; `--artifact-dir DIR` overrides the manifest's directory.
Every declared artifact path is confined to that root after symlink resolution.
All declared hashes are verified, including hashes for unselected artifacts.
Unknown metadata fields are retained and identified, not silently dropped.
Credential-like fields are rejected; credentials do not belong in manifests.

### Mapping and review

- A slide plan maps the title, selected file, and explicit meeting/session
  route. It never invents a `summary` field on the slide-upload form.
- The complete manifest remains in `retained_metadata` and the Markdown report,
  including summaries, presenters, dates, links, hashes, source context, and
  other artifacts. Summary-to-abstract updates need a separate verified adapter.
- Only exact `summary_status: human-approved` clears the summary-review gate.
  All unreviewed, rejected, missing, or unknown statuses remain blockers. The
  planner does not provide an approval command or verify who set that status.
- Speaker notes are not selected by default. Explicit `notes_pdf` selection
  retains a separate publication-review blocker.
- Only loopback origins are accepted. Planning makes no HTTP or DNS requests;
  it does not verify that the target exists or that the user has permission.
- `eligible_for_upload` describes file/review gates only. an explicit slide uploader is available and records `upload_implemented: true`
  for slide plans. It does not publish or approve the submission.

### Formats

The conservative extension profile comes from the recorded local Datatracker
inspection, not a network capability check. A future adapter must check target
compatibility before posting.

| Kind | Accepted artifact extensions | Current behavior |
|---|---|---|
| slides | .doc, .docx, .pdf, .ppt, .pptx, .txt | Plan the slide form's title/file/target fields |
| minutes | .txt, .html, .htm, .md, .pdf | Validate/retain input and report unsupported upload workflow |

This checks extensions and integrity; it does not convert files, certify their
MIME types, or claim they will be accepted by every Datatracker version.
Meeting identifiers can be numeric or safe lowercase slugs. Session identifiers
are canonical positive decimal IDs. A portable `meeting_context.source_name`
is preserved as source identity; it is never substituted for a target ID.

### Automation

```sh
./bin/dtmap plan ... --format json
./bin/dtmap version
```

Successful planning exits 0 even when the report has blockers; inspect
`eligible_for_upload`. Default stdout is a JSON object with output paths.
`--format json` emits the complete plan. Diagnostics are on stderr.

| Exit | Meaning |
|---|---|
| 0 | Plan/version/help completed; review blockers separately |
| 2 | Invalid invocation or input; no plan written |
| 3 | Output collision or write failure |
| 4 | Upload refused before POST |
| 5 | POST attempted; result uncertain or could not be safely recorded |

## Upload reviewed slides as pending proposals

```sh
./bin/dtmap upload \
  --plan /tmp/new-dtmap-plan/submission-plan.json \
  --cookie-jar /path/to/private-auth.cookies \
  --confirm-upload
```

Use a pre-existing authenticated Netscape-format cookie jar for the planned
loopback origin. It must be a private regular file with no group/other access
(mode 0600 recommended). No password or cookie value is accepted on the command
line. Cookies marked Secure are used only with HTTPS. The client ignores proxy
environment variables, disables automatic redirects, and pins connections to
verified loopback addresses, including when the name `localhost` is used.

The uploader rebuilds the plan from the unchanged manifest/artifacts and
compares the target, mapping, retained metadata, hashes, and review gates.
Schema-1 plans from the earlier plan-only build remain readable; capability
flags are not treated as approval evidence. Modified or unreviewed inputs must
be reviewed and replanned. Reviewing a plan does not itself change the source
manifest's summary-review status. Use the source metadata's normal human-review
workflow before making a new eligible plan; this tool never marks it approved.

The installed upload view does not enforce the meeting-number/session-ID
relationship itself. This client checks it using GET-only legacy resources for
the session, meeting, and group, then parses the authenticated upload form and
its CSRF token. Unsupported API/form shapes, login redirects, or identity
mismatches stop before POST. This is a tested form adapter, not a claimed
stable slide-upload API. These preflight reads are not a server transaction.

One multipart POST sends only `title`, `file`, and `csrfmiddlewaretoken`.
It deliberately omits `approved` and scope-expansion fields, even for a chair.
The expected session-page redirect is handled explicitly. The client locates
the new pending proposal, verifies its title/pending view, and downloads its
staged file to compare bytes. Uploads are limited to 64 MiB in this version.

`upload-result.json` and `upload-result.md` are saved beside the reviewed plan
with private permissions. Success is `proposal-pending`: the result names a
proposal URL/ID, not a published document or active revision. No abstract is
updated. A durable checkpoint is written before POST. An unknown result exits
5 and says to inspect the server without retrying; login/preflight failures
exit 4. Existing result files or an in-progress marker block a repeat attempt
for that plan directory. This is not global deduplication across new plans.
No response bodies, cookies, CSRF values, or authorization headers are saved.

## Not implemented yet

Abstract updates, approval/publication, explicit active revisions, MCP DOCX
inventory, conversion, and proposed `dtmap minutes plan/upload` commands remain
later milestones. No command creates meetings, groups, sessions, or people.
The default plan command remains offline. Vesta and other non-loopback origins
are refused by the uploader.

See [current design](docs/mapper-design.md), [user guide](docs/user-guide.md),
[TODO 005](TODO/005-presentation-artifact-planner.md), and
[TODO 006](TODO/006-slide-proposal-uploader.md). MCP source archives and
credentials must never be committed.
