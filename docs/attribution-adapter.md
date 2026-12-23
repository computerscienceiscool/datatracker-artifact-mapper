# Reviewed slide author attribution

`dtmap attribution-plan` and `dtmap attribution-update` add reviewed content
authors to an existing slide document using Datatracker's author-edit form.
They are separate from file upload, publication, abstract editing, and revision.

The team's current authors also present their decks. The person who puts the
files on GitHub or uploads them may be someone else. This adapter never derives
content authorship from a GitHub owner or commit identity, and never sends a
submitter or history-actor field to impersonate the content author.

## Default and on-behalf-of selection

With no override, the authenticated account defaults to the content author.
The account's profile name must resolve to exactly one Person. Explicit source
presenters must be empty or name that same person; different or multiple source
presenters require explicit target Person IDs. Ambiguity is refused.

```sh
dtmap attribution-plan \
  --plan /work/submission-plan.json \
  --document slides-existing-canonical-name \
  --output-dir /work/new-attribution-plan
```

For someone else's presentation, add `--on-behalf-of PERSON-ID`. Repeat the
flag in source presenter order for multiple presenters. If the source supplies
presenters, the explicit selection must cover all of them. Names and IDs are
shown alongside source credit in the review plan; no Person or account is
created and the source manifest is not modified.

```sh
dtmap attribution-plan \
  --plan /work/submission-plan.json \
  --document slides-existing-canonical-name \
  --on-behalf-of 123 \
  --output-dir /work/new-attribution-plan

# Review attribution-plan.md before applying it.
dtmap attribution-update \
  --plan /work/new-attribution-plan/attribution-plan.json \
  --confirm-attribution
```

Commands use the saved session for the source plan's loopback origin, or an
explicit `--cookie-jar`. The existing author editor requires **Secretariat**
permission. Ordinary material-management/chair access is insufficient. This
adapter does not broaden that policy or grant anyone the role.

## What changes and what stays separate

- Existing authors, their order, email selection, affiliation, and country
  are preserved. Selected missing authors are appended; deletion/replacement
  is not supported. If everyone selected is already present, planning reports
  that no update is needed.
- Defaults are proposed values, not human proof of authorship. Review them,
  especially when the source presenters array is empty.
- Planning performs authenticated GET requests only. Updating requires a
  separate explicit confirmation and sends at most one POST.
- The signed-in account remains the operation actor recorded by Datatracker.
  Author credit does not rewrite the original upload/publishing history.
- The source plan and artifacts must remain valid. Identity, title, revision,
  group/session association, abstract, PDF bytes, account, selected people, and
  existing authors are checked before the operation. Saved authors and the
  unchanged slide context are checked afterwards.
- The current renderer's person selector stores initial values in Select2
  `data-pre` JSON. The adapter reads this declared state without executing
  JavaScript, and rejects incompatible or conflicting form shapes.
- JSON/Markdown plans and receipts are private. They include actor/author
  attribution and before/after credit, never cookies or CSRF values.
- A result checkpoint and per-directory lock prevent silent reuse. After a
  POST whose result cannot be verified, classification is `outcome-unknown`
  (exit 5); inspect the server before retrying. Preflight refusal exits 4.
- Datatracker's form has no atomic compare-and-swap. Coordinate concurrent
  author edits; preflight checks do not eliminate that race.

## Current limits

The adapter saves **authors** according to the team's author/presenter
convention. It does not implement a separate presenter role or add an author
list to the slide page. Author search can find slides when the slide document
type is included. Dates, links, MCP target resolution, and presenter display
remain separate mapping/interface work. No Workslides changes are required for
this adapter: its existing `presenters` array supplies source credit.

## Validation

Unit coverage exercises defaults/overrides, preserved authors and email
selection, ambiguous/mismatched identities, source-credit mismatch, form
permissions/shapes, Select2 initial values, stale/tampered plans, actor changes,
confirmation, private/redacted outputs, repeat refusal, and uncertain POSTs.

A real CLI/HTTP test against two fictional slides in a disposable Datatracker
database passed 28 checks: self default, on-behalf-of override, real author
associations, server events naming the actual account, unchanged files/context,
read-only planning, permission refusal, and no duplicate writes. Shared records
were not modified and the temporary database was removed. Browser UI rendering
and production deployment were not exercised by that test.
