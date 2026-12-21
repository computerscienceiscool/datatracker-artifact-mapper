# Interactive login and saved sessions

## CLI contract

- `dtmap login [--datatracker-url ORIGIN] [--cookie-jar PATH]`: terminal-only
  account/email and hidden password; JSON result includes origin/path/status.
- `dtmap auth-status` accepts the same options and performs a profile GET only.
  Exit 0 means signed in, exit 4 means not signed in or unable to verify.
- All seven existing authenticated presentation operations select the default
  session when `--cookie-jar` is omitted. They revalidate the source plan before
  selecting its exact origin. Explicit cookie files retain their old behavior.
- Upload/publication/abstract/revision confirmation flags and summary review
  gates remain required. Authentication and authorization are separate.

## Implementation

`cmd/dtmap/auth.go` handles the terminal and CLI selection; `internal/upload/auth.go`
handles HTTP, login form validation, cookie persistence, and status verification.
`planner.LocalOrigin` shares the existing loopback-only origin validator.
Password input uses pinned `golang.org/x/term` v0.49.0 `ReadPassword` (local echo
suppression; [upstream documentation](https://pkg.go.dev/golang.org/x/term)).
The returned password slice is cleared best effort; Go strings/HTTP buffers are
not a guarantee of complete secret erasure from process memory.

The client GETs `/accounts/login/`, checks the ordinary `dt-login-form` fields,
and sends one CSRF-protected POST with username/password/next. It accepts only
the same-origin `/accounts/profile/` redirect. Redirect following, proxies,
non-loopback connections and automatic application retries are disabled.
Unsupported extra controls or SSO/MFA flows stop the operation.

Cookie attributes are retained separately from Go's standard cookie jar;
serialization preserves Secure/HttpOnly/expiry and only saves active,
exact-host root-path cookies. A candidate Netscape file is created privately,
synced/closed, then reread through the existing cookie reader. Its profile GET
must return 200 and `X-Datatracker-Is-Authenticated: yes` before atomic rename.
Failed verification leaves the old named file unchanged. File modes are checked;
unknown files and symlinks are not overwritten. The origin marker is metadata,
not tamper-proof authentication. Local filesystem permissions protect the file.

The default location uses `os.UserConfigDir()/dtmap/sessions/<SHA256(origin)>.cookies`.
The complete origin hash separates sessions by host spelling, scheme and port;
it does not encrypt cookies. dtmap directories are 0700 and files 0600. Explicit
login output needs an existing parent and only renews recognized dtmap files.
Temporary candidates are removed. Session files are ignored by Git.

## Verified scope and limits

Unit tests use mock HTTP servers and temporary directories. The disposable
Datatracker integration additionally uses a fictional account, a PTY and a
separate database. It verifies hidden entry, terminal restoration on success
and SIGINT, failed/cancelled renewal preserving the old file, successful renewal,
origin separation, all seven real CLI operations without cookie flags, expired
session refusal, unchanged controls, and cleanup. Evidence is linked from the
parent TODO 157 in the notes repository. No actual user account or MCP 503 write
is implied by those fixture tests.

This is not browser integration, a credential vault, SSO/MFA support, remote
login, account creation, role assignment, logout/revocation, or automatic session
refresh. `auth-status` checks authentication only. Use login again after expiry;
normal Datatracker permissions decide which operations the account can perform.
