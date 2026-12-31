# TODO 019 — Authenticated GET-only recording preflight

**Status:** Complete — 21 actual-form checks / 90 GETs; full Go/race/vet/build and the 59-check offline regression passed. Separate from mapper local TODOs 017 (offline plan)
and 018 (anonymous observation), and central TODO 124's wider recording work.

- [x] Revalidate the source/plan and use only the selected loopback-origin login.
- [x] Identify the signed-in Person without inferring presenter credit.
- [x] Recheck exact target, complete recording associations/metadata and native
  add-form access, preserving existing role/lifecycle rules.
- [x] Observe supported controls without retaining CSRF values or raw forms.
- [x] Save a private non-atomic receipt; keep the offline plan unchanged and
  creation/media/approval/eligibility false.
- [x] Add native authenticated, form, changed-state and CLI refusal regressions.
- [x] Qualify the compiled CLI against the actual disposable Datatracker form,
  including chair/outsider/revoked/expired and native lifecycle cases.
- [x] Finish final full Go/race/vet/build checks, install the tested binary,
  save evidence and remove private runtimes/caches.

See [the command contract](../docs/recording-preflight.md). Completion does not
approve publication, decide team recording policy or claim JJ reviewed a test.

The tested binary is installed. Private runtimes, containers and cache were
removed; the shared app remains stopped. The two earlier native-default
refusals are recorded in [verification evidence](../docs/evidence/recording-preflight-verification.json).
