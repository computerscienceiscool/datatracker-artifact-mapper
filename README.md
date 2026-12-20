# Datatracker Artifact Mapper

`workslides` creates slides, artifacts, and AI-generated metadata from the
team's presentation format. **This separate project maps those outputs to
Datatracker, including slides.** It also owns the planned MCP minutes mapping
workflow. It does not generate slides or modify Workslides.

## Implemented: offline submission plans

Requires Go 1.24 or newer; tested with the already-installed Go 1.24.13.
No third-party Go dependency is needed.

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
- `eligible_for_upload` describes file/review gates only. **This build has no
  upload adapter**, and always records `upload_implemented: false`.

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
| 4 | Upload command unavailable in this plan-only build |

## Not implemented yet

Authenticated upload, abstract updates, revisions, MCP DOCX inventory,
conversion, and the proposed `dtmap minutes plan/upload` commands are later
milestones. No command creates Datatracker meetings, groups, sessions, or people.
Planning does not contact or change Datatracker, including Vesta.

See [current design](docs/mapper-design.md), [user guide](docs/user-guide.md),
and [TODO 005](TODO/005-presentation-artifact-planner.md). The MCP source archive
is read-only input and is excluded from Git.
