# TODO 007 — Map reviewed presentation summaries to slide abstracts

**Status:** Done for the bounded existing-slide abstract implementation and
verification. JJ personal rerun/review and actual MCP 503 summary approval are
not claimed.

- [x] Keep the operation separate from pending-proposal upload.
- [x] Add `dtmap abstract-plan` using an eligible unchanged submission plan,
  explicit canonical slide document name, private authentication, and a new
  output directory. Perform GET requests only and show exact old/new text.
- [x] Reuse loopback-only transport, cookie handling, input confinement,
  duplicate-key rejection, and review/hash checks.
- [x] Verify document type, name/ID, owning group, title, revision, session link,
  meeting, and served artifact bytes. Compare legacy identities to the current
  document JSON view and read current abstract/CSRF from the edit form.
- [x] Add `dtmap abstract-update --confirm-abstract`: revalidate the source and
  snapshot, then post only abstract and CSRF to the authenticated material form.
- [x] Verify saved text, observed identity/revision, session link, and served
  artifact bytes. Write private receipts before POST and after verification.
- [x] Block stale/tampered plans, unsupported forms, permissions/login redirects,
  mismatched files, and repeated attempts. Never retry uncertain saves.
- [x] Verify two separate fictional decks against a disposable Datatracker,
  including unchanged control minutes, other deck, revisions, and files.
- [x] Record 26 top-level tests/136 cases, race checks, vet/build, two real
  fictional abstract edits, private receipts, and complete fixture cleanup.

[Technical proof and evidence](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-artifact-abstract-proof.md).

This does not approve summaries, publish/approve pending proposals, revise
slide files, modify minutes, or create records. It updates the one existing
slide document's abstract; all views of that same document can show the update.
The installed Django form has no atomic compare-and-swap. Preflight comparisons
reduce stale edits but cannot prevent an edit occurring between GET and POST.
The initial adapter requires the owning group and selected session's group to
match. It refuses unsupported source/form/API versions rather than guessing.
