# 029 - Integrate the guarded Minutes CLI against provisional v1

Implement the standalone guarded flow against the Datatracker owner's draft
wire contract. Native qualification follows once the owner supplies an
implemented pin.

- [x] Bind prepared HTML to an explicit `.html` or `.htm` upload plan.
- [x] Add separate confirmed preview, confirmed upload and GET reconciliation
  commands. Reuse preflight, local authentication, target checks and one
  durable attempt journal across legacy and guarded commands.
- [x] Require an unchanged recorded source and fresh equivalent preview. Keep
  CSRF, cookies, expiry and binding out of receipts and logs.
- [x] Exercise creation, revisions, stale inputs, drift, concurrency, old and
  new bytes and lost response recovery through local HTTP fixtures.
- [x] Document the opt-in commands and native acceptance steps.

MAP-08 still requires an implemented state/preview/conditional write
contract with shared ordinary-form locking and independent native proof.
MAP-07 broader writes still need a separate authority and effects contract.
