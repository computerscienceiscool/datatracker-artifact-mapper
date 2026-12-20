# TODO 009 — Explicit slide-file revision workflow

**Status:** Open — initial source inspection only. Paused at JJ's requested
stopping point before implementation. No revision command or test is complete.

Related: notes-repository TODO 157. Preserve the existing deck's canonical
identity, show the current/replacement file and every affected session, and
verify both new and historical bytes. Keep this separate from new-deck
publication (TODO 008) and summary/abstract edits (TODO 007).

## Verified source checkpoint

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

These are source observations, not an implemented or tested revision adapter.
Source checkout: `/tmp/datatracker-t158-reference-prototype`; isolated runtime
reference: `/tmp/t158-reference-test-source`. Do not change shared MCP 503,
Datatracker source/settings, Vesta, or Workslides for this task.

## Proposed implementation sequence

- [ ] Define `dtmap revision-plan` and `dtmap revise --confirm-revision`.
  Names are proposed and unavailable until implemented/tested.
- [ ] Accept an unchanged eligible replacement-artifact submission plan and
  explicit existing slide document. Preserve title/name/owner initially.
- [ ] Verify owner session/meeting/group, active document/current revision,
  current bytes/hash, abstract, and all existing associations. Show IDs, group,
  session names, old revisions, and expected affected set. Refuse incomplete
  pagination and unsupported cross-meeting links in the initial scope.
- [ ] Write a private GET-only before/after plan showing old/new file hashes,
  expected next revision, unchanged canonical URL, and publication effects.
- [ ] Revalidate source and current snapshot immediately before a single
  explicitly confirmed manager-form POST. Do not add session associations or
  turn a participant attempt into an unnoticed pending proposal.
- [ ] Save a pre-POST checkpoint and private result. Verify unchanged identity,
  title/abstract/owner, expected next revision, exact affected associations,
  new public bytes, and preserved old revision bytes. Refuse repeated use of
  the same result directory and preserve uncertainty without automatic retry.
- [ ] Test changed files/revisions/scope, permissions, form/CSRF compatibility,
  unsupported links, old-file retention, unexpected POST results, and retries.
- [ ] Run the real CLI against disposable records, including a shared deck,
  control deck/minutes, and verified database/listener/file/cookie cleanup.
- [ ] Attach inspectable proof to TODO 157; update docs/indexes, commit, and push.

The server has no atomic expected-revision precondition. Client preflight does
not create a transaction; coordinate edits and report unexpected results.
No actual source summary approval, live revision, or JJ rerun is inferred.
