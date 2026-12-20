# TODO 006 - Explicit local slide-proposal uploader

JJ reviewed the two presentation plans and requested `dtmap upload`.

- [x] Add explicit plan/cookie-jar/confirmation flags and private result files.
- [x] Revalidate source, file bytes, target, mapping, and summary-review gates.
- [x] Verify session-to-meeting identity through GET-only resources and parse
  the real authenticated form/CSRF fields.
- [x] Submit one pending proposal without approval or scope expansion.
- [x] Verify its title, pending view, staged-file hash, and proposal URL/ID.
- [x] Preserve uncertain outcomes and refuse repeat attempts for the same plan.
- [x] Test local compatibility failures, changed inputs, cookie handling,
  no-secret output, no-retry behavior, and old plan capability flags.
- [x] Exercise the real CLI against two fictional decks in a disposable
  Datatracker; both proposals and bytes verified, active/control records kept.
- [x] Remove the temporary database, listener, inputs, plans, and cookies.

Done for this bounded implementation/test scope. It is not evidence of a
shared upload, JJ CLI rerun, summary approval, published slides, abstract update,
or active revision workflow. Those remain separate work under parent TODO 157.
