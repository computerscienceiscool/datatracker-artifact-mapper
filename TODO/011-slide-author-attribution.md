# 011 — Add reviewed author attribution with a same-person default

**Status:** Implemented; unit suite and real disposable CLI/HTTP checks passed.

JJ clarified that authors and presenters coincide for the team's current
presentations, but JJ may handle GitHub/upload work for someone else. Default
the roles to one person while supporting explicit on-behalf-of credit. Keep
the real authenticated operation actor in Datatracker history.

- [x] Add separate GET-only attribution planning for an existing slide.
- [x] Preserve explicit source credit; do not infer from GitHub/commit identity.
- [x] Default to the signed-in person only when source credit agrees or is empty.
- [x] Support explicit existing Person IDs for on-behalf-of attribution.
- [x] Preserve existing authors and their optional fields; append rather than replace.
- [x] Add an explicitly confirmed existing-form update with private receipts.
- [x] Preserve server permissions and actual authenticated actor attribution.
- [x] Parse the installed Select2 person widget's declared initial state.
- [x] Exercise ordinary permission refusal, defaults, overrides, and server
  history with real CLI/HTTP requests in an isolated test database: 28 checks.
- [x] Document that presenter display, dates/links, and broader mapping remain separate.

See [adapter instructions and limits](../docs/attribution-adapter.md).

This does not grant Secretariat access, change the Datatracker fork, upload
real materials, approve source summaries, or adopt a universal author/presenter
equivalence.
