# TODO 009 — Explicit slide-file revision workflow

**Status:** Done for the bounded same-meeting file-revision implementation and
verification. Work resumed after JJ's stopping point; no real MCP summary
approval, shared update, or JJ independent rerun is inferred.

Related: notes-repository TODO 157. Preserve the existing deck's canonical
identity, show the current/replacement file and every affected session, and
verify both new and historical bytes. Keep this separate from new-deck
publication (TODO 008) and summary/abstract edits (TODO 007).

## Initial source checkpoint — retained from the stopping point

- [x] Inspect the named existing-deck route:
  `/meeting/<meeting>/session/<session-id>/slides/<document-name>`.
  It selects that session's existing slide association, not a title lookup.
- [x] Inspect the manager upload form: `title`, `file`, CSRF, and `approved`;
  a participant form omits `approved`. Extra session choices are conditional.
- [x] Inspect `link_slides_to_sessions()` and `sessions_linked_to()` in the
  installed fork: existing links in the selected meeting follow a revision.
  Do not assume links in other meetings are updated by that helper.
- [x] Inspect installed Tastypie source: `get_list()` calls `obj_get_list()`
  without the detail cache; `get_detail()` uses `cached_obj_get()`. Plan for
  current document/list and form checks rather than trusting cached revision
  details. The first import-based inspection needed Django settings; direct
  AST/source reading established this without configuring or changing Django.

The observations above predate implementation. Completed implementation and
actual CLI verification are linked below.
Source checkout: `/tmp/datatracker-t158-reference-prototype`; isolated runtime
reference: `/tmp/t158-reference-test-source`. Do not change shared MCP 503,
Datatracker source/settings, Vesta, or Workslides for this task.

## Implemented sequence and verification

- [x] Define `dtmap revision-plan` and `dtmap revise --confirm-revision`.
  Both commands are implemented with separate confirmation.
- [x] Accept an unchanged eligible replacement-artifact submission plan and
  explicit existing slide document. Preserve title/name/owner initially.
- [x] Verify owner session/meeting/group, active document/current revision,
  current bytes/hash, abstract, and all existing associations. Show IDs, group,
  session names, old revisions, and expected affected set. Refuse incomplete
  pagination and unsupported cross-meeting links in the initial scope.
- [x] Write a private GET-only before/after plan showing old/new file hashes,
  expected next revision, unchanged canonical URL, and publication effects.
- [x] Revalidate source and current snapshot immediately before a single
  explicitly confirmed manager-form POST. Do not add session associations or
  turn a participant attempt into an unnoticed pending proposal.
- [x] Save a pre-POST checkpoint and private result. Verify unchanged identity,
  title/abstract/owner, expected next revision, exact affected associations,
  new public bytes, and preserved old revision bytes. Refuse repeated use of
  the same result directory and preserve uncertainty without automatic retry.
- [x] Test changed files/revisions/scope, permissions, form/CSRF compatibility,
  unsupported links, old-file retention, unexpected POST results, and retries.
- [x] Run the real CLI against disposable records, including a shared deck,
  control deck/minutes, and verified database/listener/file/cookie cleanup.
- [x] Attach inspectable proof to TODO 157; update docs/indexes, commit, and push.

The server has no atomic expected-revision precondition. Client preflight does
not create a transaction; coordinate edits and report unexpected results.
No actual source summary approval, live revision, or JJ rerun is inferred.


## Completed proof

[Implementation and real CLI evidence](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-artifact-revision-proof.md).

- Forty top-level tests/263 cases, race checks, vet/build, and final diff checks
  passed. Strict list-shape checks reject malformed empty status responses.
- The real CLI advanced a fictional shared deck 00 → 01 → 02, updating both
  existing same-meeting links while preserving document identity, title,
  abstract, owner, association IDs/orders, and all three historical files.
- Participant, changed-scope, intervening-revision, deleted-link, and repeat
  checks passed. Control deck/minutes and record counts stayed unchanged.
- Actual nonempty status histories and cookie-free old/new bytes were verified;
  temporary database/listener/inputs/plans/cookies were removed.
- Both actual MCP 503 plans remain blocked by unreviewed summaries before
  authentication/network. No live revision was performed.
