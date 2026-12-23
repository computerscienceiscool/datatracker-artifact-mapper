# TODO 012 — Read-only presentation-date comparison

- [x] Add `dtmap date-check --plan SUBMISSION-PLAN` without changing offline
  planning or existing upload/publication commands.
- [x] Revalidate source/plan integrity and report missing/invalid source dates.
- [x] Use the official agenda for current/base schedule selection; verify the
  session, meeting, assignment, timeslot, and explicit timezone.
- [x] Report match, mismatch, unresolved/ambiguous schedule, and timezone issues
  without substituting conference start dates or upload timestamps.
- [x] Test timezone boundaries, inherited schedules, invalid/missing values,
  changed inputs/schedule reads, identity failures, and GET-only/no-cookie use.
- [x] Pass `go test ./...`, `go test -race ./...`, `go vet ./...`, and `make build`.
- [x] Exercise the real CLI against both existing MCP 503 decks and fictional
  date cases: 13 checks passed without source or server mutations.

Completed December 23, 2026. [Command contract and limits](../docs/presentation-date-check.md).

This is mapper TODO 012, separate from personal TODOs 122 and 157. It completes
the date-comparison component only. External-link mapping/display and broader
workshop discovery remain separate.
