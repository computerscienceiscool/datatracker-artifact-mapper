# 032 - Verify guarded Minutes removal ordering and schedule drift

The Datatracker owner is correcting native guarded v1/v2 lock and freshness
coverage. Qualify the corrected pin in the mapper's separate disposable
environment before adding a shared Minutes writer.

- [x] Identify the ordinary `remove_sessionpresentation` writer and review
  the existing native upload lock and preview state at `2af3623b6`.
- [x] Prepare a `guard-locks` fixture for v1 same-format and v2 standalone
  TXT-to-PDF. Verify authorized ordinary removal waits on the meeting lock,
  commits once, and invalidates an earlier guarded preview. Change the
  official assignment while leaving the session scheduled and check that the
  old binding does not authorize a write. A canceled session must still be
  denied by the existing native permission check.
- [x] Run the fixture against the owner's corrected native commit. Record
  status, no partial effects, old revision/material preservation and cleanup.

Existing mapper qualification describes observed behavior at its tested
pins. The shared PDF decision remains separate from this fix.
