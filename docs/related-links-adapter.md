# Reviewed slide related links

The mapper reads Workslides' `links` string array and adds those URLs to an
existing slide's additional resources as generic `webpage` entries. It does not
infer repository, audience-page, or recording roles from hosts or URL order.
Workslides remains separate; no generator change is required.

```sh
./bin/dtmap links-plan \
  --plan /work/deck-plan/submission-plan.json \
  --document slides-existing-canonical-name \
  --output-dir /work/new-related-links-plan

# Read links-plan.md before confirming the exact before/after collection.
./bin/dtmap links-update \
  --plan /work/new-related-links-plan/links-plan.json \
  --confirm-links
```

The existing private saved session is selected automatically. Both commands
also accept `--cookie-jar PRIVATE-FILE`. No password or API key belongs in a
manifest, command argument, or generated plan.

## Mapping and review

- `links-plan` performs GET requests only, verifies the existing slide and served
  file bytes, reads its existing resources, and creates a private JSON/Markdown
  plan outside the input artifact root. It refuses an existing output directory.
- Source URLs must be HTTP(S), without credentials or whitespace; a plan accepts
  1–50 source URLs. Empty links or already-present generic links are a no-op
  refusal, not a resource-clearing operation.
- Existing tags, values, descriptions, duplicate entries, and non-URL resources
  are retained. New generic links are appended in source order, skipping exact
  duplicates among source links or existing `webpage` entries. A different tag
  is preserved as a distinct resource even when its value is the same URL.
- The mapper corroborates the form against the bounded resource-list API. If
  an existing description/value cannot round-trip through the installed text
  editor without change, planning refuses rather than normalizing it silently.
- The adapter checks the `webpage` tag is an available URL type during planning
  and again before submitting the update.

## Existing server workflow and permission boundary

The actual write is the authenticated Django form at
`/doc/<slide-name>/edit/resources/`. This is not a newly claimed slide-upload API.
The editor replaces the entire resource collection, records an actual-account
history event, and updates the document's normal modification time. Resource
row IDs can change; preserved content does not imply preserved resource PKs.

This initial conservative adapter reuses the author-state and slide/abstract
snapshot helpers. It therefore requires the existing Secretariat author-editor
access as well as access to the resource/material editors. The server resource
route itself permits some other roles, but supporting every such role through
this adapter has not been implemented. No role is granted or bypassed.

Before POST, the tool revalidates source hashes and the reviewed mapping,
rechecks the account, title, summary, revision, author list, every session
association, and resource collection. A stale or tampered plan is refused.
The tool sends one confirmed POST and verifies the resulting resource content
plus surrounding metadata and slide bytes. It does not publish a slide, change
its abstract/author list, replace the PDF, or create a revision.

The Django form has no atomic compare-and-swap: concurrent edits between the
last check and POST can still race. Coordinate collection edits. Form state and
API disagreement is a refusal rather than proof of which side is fresh.

## Receipts and uncertain outcomes

`links-plan.json`, `links-plan.md`, `links-result.json`, and `links-result.md`
are private (0600 files under a private directory). Plans and receipts omit
session-cookie and CSRF-token values. The receipt identifies the account used.

Exit 0 means planning succeeded or an update was verified; 4 means a preflight
refusal; 5 means a POST may have reached the server but was not verified (or the
result could not be written). A checkpoint is saved before sending. Existing
receipts and an operation lock prevent accidental repeat submissions. After
`outcome-unknown`, inspect server resources/history rather than retrying blindly.
No new plan is created for an already-satisfied source list.

## Slide display in the Datatracker fork

The matching fork change adds a **Related links** section to slide document
pages, using existing resource records. Labels are escaped; only HTTP(S) URL
resources without embedded credentials are linked. Other resource types remain
stored and available in the existing editor. Users with existing resource-edit
permission receive the edit button; permissions are unchanged.

Resources are current-document metadata, not revision snapshots. Historical
slide pages point to the current document page and explicitly say links are not
recorded per revision. No current URLs are passed off as historical contents.

## Verification

The mapper's full Go suite, race checks, vet, and build passed. Tests cover
preserved resources, multiline descriptions, exact URL deduplication, private
outputs, no-op/repeat refusal, changed source/account/resources/tags, tampered
plans, unsafe URLs, permission errors, malformed forms, mismatched API data,
and uncertain POST responses. Saved-login selection covers both commands.

Real CLI testing against two fictional slides in a disposable Django database
passed 34 assertions. It verified GET-only planning, confirmation, actual-account
history, signed-out display, preserved content authors/PDFs/summaries/revisions/
all session links, private outputs, and no duplicate documents. The separate
Datatracker material test class passed all 14 tests. Shared development records
and the real MCP 503 sources were unchanged.
