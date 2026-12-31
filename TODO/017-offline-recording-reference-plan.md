# TODO 017 — Offline recording-reference plans

**Status:** Complete — explicit offline planning qualified with 59 compiled-CLI
checks, zero observed requests and full Go/race/vet/build checks. Separate from
central TODO 124 and from an actual recording creator/uploader.

- [x] Define one explicit title/URL/group/meeting/session input and distinguish
  its JSON hash from media identity or publication approval.
- [x] Implement strict bounded local input, preliminary URL/target validation,
  private output, source revalidation and conservative readiness flags.
- [x] Keep saved login, network access, media fetch and all writes to services
  outside the command. Refuse unsupported write flags/subcommands.
- [x] Add native planner/CLI coverage, including report rendering safety.
- [x] Run full Go tests, race tests, vet and build with installed dependencies.
- [x] Qualify the compiled CLI with fictional input and local HTTP traps.
- [x] Install the tested binary and save documentation/proof.

The source is standalone recording intent JSON, not inferred slide metadata.
No source deck, real recording, Datatracker record, media setting or role changes.
An actual recording creation/preflight/recovery adapter and exact-record
correction remain separate future work. Team policy, hosting and capture are
not completion criteria for this bounded software slice. Assistant checks do
not claim JJ review, reproduction or publication approval.
