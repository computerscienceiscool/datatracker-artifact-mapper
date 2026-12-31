# TODO 021 — Exact-ID recording-reference corrections

**Status:** Complete — 26 native tests, 46 actual CLI/HTTP assertions, full Go/race/vet/build and 59 offline checks passed. Separate from completed mapper local TODO 020.

- [x] Inspect native capability; add a small explicit-ID correction form where none existed.
- [x] Preserve native permissions/lifecycle; refuse foreign or shared references.
- [x] Atomically compare expected metadata/history, preserve IDs/revisions and record old/new values and actual corrector.
- [x] Add separate correction input, reviewed GET-only plan, confirmed one-attempt write and GET-only recovery.
- [x] Add input, form, CLI and native history/stale-write regressions.
- [x] Qualify native tests and actual compiled CLI corrections/recovery with fictional records.
- [x] Finish full Go/race/vet/build and regression checks, save evidence, install tested binary and clean private resources.

No real recordings, media capture/upload, shared-site deployment or team policy changes.

[Workflow and proof](../docs/recording-corrections.md). The exact qualified
binary is installed; private containers/runtimes/cache were removed and the
shared app remains stopped. Native environment/fixture setup failures are
retained separately. Assistant tests do not claim JJ review or reproduction.
