# TODO 018 — GET-only recording target verification

**Status:** Complete — 22 actual-API checks / 33 anonymous GETs, full
Go/race/vet/build and the 59-check offline regression passed. Separate from completed mapper local TODO 017's offline
intent plan and from central TODO 124's wider recording workflow.

- [x] Revalidate the saved plan and source; use only the existing anonymous,
  loopback-only, no-proxy/no-redirect GET client.
- [x] Check exact session/meeting/group agreement and complete recording
  associations without selecting a replacement or following media links.
- [x] Preserve distinct IDs, null revisions and foreign ownership; reject
  incomplete/malformed/changed API data without a success report.
- [x] Save private JSON/Markdown separately, leaving the offline plan unchanged
  and account/lifecycle/media/publication/creation flags unverified.
- [x] Add native refusal/ownership/rendering/source-binding tests.
- [x] Qualify actual Datatracker API responses with fictional data and prove
  credential-free GET traffic and unchanged records.
- [x] Run full Go/race/vet/build and the offline-plan CLI regression.
- [x] Install the tested binary, save proof and remove private runtimes/caches.

This is an observation, not an atomic snapshot, write gate, user permission or
publication approval. It does not infer active/deleted visibility, media identity
or a team recording policy. Assistant qualification does not claim JJ review.
