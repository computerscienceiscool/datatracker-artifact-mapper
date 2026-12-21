# TODO 010 — Interactive login and saved sessions

**Status:** Complete for the bounded implementation/test scope: 47 top-level
tests/291 cases, race checks, vet/build and disposable CLI/Datatracker integration
passed. Evidence is recorded in the parent TODO 157 proof.
JJ subsequently supplied successful `dtmap login` and `dtmap auth-status`
output for the local `jj@example.test` account. This confirms personal
authentication use, not a full presentation workflow rerun.

- [x] Add terminal-only account/email and hidden-password `dtmap login`.
- [x] Verify the ordinary CSRF-protected local login without credential flags.
- [x] Save a private origin-specific session, preserving cookie attributes.
- [x] Add GET-only `dtmap auth-status`; preserve explicit cookie-file overrides.
- [x] Select the saved session for all seven authenticated presentation commands.
- [x] Keep source review, permission, explicit confirmation and scope gates.
- [x] Refuse unsupported forms/origins, unsafe files and expired sessions.
- [x] Test hidden input, interrupted/failed/successful renewal and terminal echo.
- [x] Exercise upload/publication/abstract/revision over real disposable HTTP.
- [x] Document storage, commands and limitations without publishing credentials.

[Authentication contract](../docs/authentication.md).
The saved cookie grants account access; the password is not stored. Only the
ordinary local password login is supported. No real account login, browser
cookie extraction, MCP 503 change or Vesta change was performed for these tests.
