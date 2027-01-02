# TODO index

- [x] 034 - Implement and qualify bounded one-peer PDF replacement in MAP-07. See [034-guarded-one-peer-pdf-replacement.md](034-guarded-one-peer-pdf-replacement.md).

- [x] 033 - Qualify the guarded same-group shared PDF revision on native `7ef65eb38`. See [033-guarded-shared-pdf-revisions.md](033-guarded-shared-pdf-revisions.md).

- [x] 032 - Verify guarded v1/v2 Minutes removal ordering and schedule drift on native `89db75436`. See [032-guarded-minutes-writer-ordering.md](032-guarded-minutes-writer-ordering.md).

- [ ] 031 - Decide the next guarded Minutes write scope for MAP-07. Start with a standalone TXT-to-PDF revision proposal. See [031-guarded-minutes-broader-scope.md](031-guarded-minutes-broader-scope.md).

- [x] 030 - Qualify the guarded Minutes CLI on native Datatracker for standalone HTML/HTM. See [030-native-guarded-minutes-acceptance.md](030-native-guarded-minutes-acceptance.md).

- [x] 029 - Integrate and test standalone guarded Minutes CLI against provisional v1 HTTP fixtures. Native acceptance remains MAP-08. See [029-guarded-minutes-cli-fixture.md](029-guarded-minutes-cli-fixture.md).

- [x] 028 - Prepare and test guarded Minutes state, preview and exact revision requests. See [028-guarded-minutes-requests.md](028-guarded-minutes-requests.md).

- [x] 027 - Test the draft guarded Minutes response contract without live requests. Native integration remains gated. See [027-guarded-minutes-client.md](027-guarded-minutes-client.md).

- [x] 026 - Build and qualify read-only Minutes impact plans. Broader execution requires a native state contract. See [026-read-only-minutes-impact.md](026-read-only-minutes-impact.md).

- [x] 025 - Qualify and implement single-session PDF revisions and TXT Minutes submission, and document broader native effects (MAP-07/08). Broader adapters remain gated. See [025-minutes-formats-and-scope.md](025-minutes-formats-and-scope.md).

- [x] 024 - Implement and qualify initial PDF Minutes creation (MAP-06). The isolated native proof passed 35 checks and confirmed GET-only recovery. See [024-initial-pdf-minutes-adapter.md](024-initial-pdf-minutes-adapter.md).

- [x] 023 - Reconcile capability contracts and qualify Workslides/current-fork interoperability. See [023-coordination-follow-through.md](023-coordination-follow-through.md).

- [x] 022 - Qualify native PDF Minutes creation in an isolated Datatracker. One native POST and 24 checks confirmed revision 00, attribution and exact PDF bytes. See [022-native-pdf-minutes-qualification.md](022-native-pdf-minutes-qualification.md).

- [x] 021 - Complete exact-ID recording corrections: 26 native tests, 46 end-to-end assertions, full Go/race/vet/build and 59 offline checks passed. See [021-exact-id-recording-corrections.md](021-exact-id-recording-corrections.md).

- [x] 020 - Complete confirmed recording-reference creation and GET-only recovery: 61 native assertions, full Go/race/vet/build and 59 offline checks passed. See [020-confirmed-recording-creation-and-recovery.md](020-confirmed-recording-creation-and-recovery.md).

- [x] 019 - Complete authenticated GET-only recording preflight: 21 native-form checks / 90 GETs, full Go/race/vet/build and 59 offline checks passed; no creation or media fetch. See [019-authenticated-recording-preflight.md](019-authenticated-recording-preflight.md).

- [x] 018 - Complete GET-only recording target verification: 22 actual-API checks / 33 anonymous GETs, full Go/race/vet/build and 59 offline regression checks passed. Separate private observation; no media/creation. See [018-get-only-recording-target-verification.md](018-get-only-recording-target-verification.md).

- [x] 017 - Complete offline recording-reference plans: explicit title/URL/target, private output and no network/auth/creation. Full Go/race/vet/build and 59 compiled-CLI checks passed; zero observed requests. See [017-offline-recording-reference-plan.md](017-offline-recording-reference-plan.md).

- [x] 016 - Complete initial Linux/unshared-Markdown Minutes upload adapter: explicit plan/preflight/confirmation, creation/revision, actual uploader evidence, durable one-attempt guard and GET-only recovery. Actual Datatracker proof passed 52 checks with three fictional POSTs; other upload formats/shared execution remain outside scope. See [016-reviewed-minutes-uploader.md](016-reviewed-minutes-uploader.md).

- [x] 015 - Complete for Markdown/local-editor round trip: offline plan, confirmed retry-safe import/private associations and selected immutable snapshot intake. Full Go/race/vet/build and 51 real-editor round-trip checks passed. See [015-editor-import-and-reviewed-snapshot.md](015-editor-import-and-reviewed-snapshot.md).

- [x] 014 - Resolve portable MCP context through reviewed JSONL targets; input binding and live group checks implemented; 22 real CLI checks and full Go checks passed. See [014-mcp-context-target-resolution.md](014-mcp-context-target-resolution.md).

- [x] 013 - Add reviewed related-link planning/update and saved-login support, preserving existing resources; 34 real CLI checks and corresponding slide display passed. See [013-reviewed-slide-related-links.md](013-reviewed-slide-related-links.md).

- [x] 012 - Add GET-only official-session date comparison; timezone/base schedule handling, full Go checks, and 13 real CLI checks passed. See [012-presentation-date-check.md](012-presentation-date-check.md).

- [x] 011 - Add reviewed slide author attribution with same-person default, explicit on-behalf-of selection, and actual actor history; unit and 28 real disposable CLI/HTTP checks passed. See [011-slide-author-attribution.md](011-slide-author-attribution.md).

- [x] 010 - Add terminal login, status and automatic private saved sessions; disposable login and all seven authenticated CLI operations passed. See [010-interactive-login-and-saved-sessions.md](010-interactive-login-and-saved-sessions.md).

- [x] 009 - Implement/test explicit same-meeting slide-file revisions; two actual disposable CLI revisions preserved shared links and old files. See [009-explicit-slide-file-revisions.md](009-explicit-slide-file-revisions.md).

- [x] 008 - Implement/test separately planned and confirmed new-deck publication; two disposable CLI publications passed. See [008-explicit-slide-approval-adapter.md](008-explicit-slide-approval-adapter.md).

- [x] 007 - Implement/test reviewed summary-to-slide-abstract planning and confirmed edits; two disposable real updates passed. See [007-slide-abstract-updater.md](007-slide-abstract-updater.md).

- [x] 006 - Implement and test the reviewed explicit local slide-proposal uploader. See [006-slide-proposal-uploader.md](006-slide-proposal-uploader.md).

- [x] 005 - Presentation planner implemented/tested; JJ confirmed plan review. See [005-presentation-artifact-planner.md](005-presentation-artifact-planner.md).

- [x] 001 - Implement offline DOCX inventory with deterministic JSONL and private review evidence; Go/race/vet/build and 27 real CLI checks passed. See [001-plan-engine.md](001-plan-engine.md).
- [x] 002 - Implement one-source offline Minutes mapping plans with source/evidence revalidation and private sidecars; Go/race/vet/build and 35 real CLI checks passed. See [002-cli-contract-tests.md](002-cli-contract-tests.md).
- [x] 003 - Implement local PDF/Markdown/HTML/text Minutes derivatives, hash-bound assets and converter blockers; explicit publication selection, Go/race/vet/build and 39 real CLI checks passed. See [003-upload-adapter.md](003-upload-adapter.md).
- [x] 004 - Refresh the generic editor handoff against qualified e4acdc4; document actual interfaces and remaining mapper adapter boundaries. Documentation checkpoint only. See [004-collab-editor-handoff.md](004-collab-editor-handoff.md).
