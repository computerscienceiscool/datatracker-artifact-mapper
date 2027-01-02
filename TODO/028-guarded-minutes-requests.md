# 028 - Prepare guarded Minutes preview and recovery requests

MAP-07/08 continue under the Datatracker owner's provisional Minutes contract.
Build and test the state and exact revision GETs and the separate multipart
preview request in `internal/minutesguard`. Keep these helpers outside the CLI
until native qualification. Reuse TODO 027's validated target, state, source
and representation contracts.

- [x] Use the exact local meeting/session route for state and preview.
- [x] Verify the original bytes against the reviewed source before packaging
  the preview. Carry the CSRF token, filename, declared MIME and source bytes
  in the native form layout. Preview contains no publication binding.
- [x] Prepare recovery GETs for the exact revision and extension with the
  native media type and identity encoding for current and previous bytes.
- [x] Exercise the multipart layout, routes and refusal cases offline.

The live integration still requires the Datatracker owner's implemented and
qualified wire contract. The preview sends bytes and will require its own
explicit user action. Confirmed submission and GET-only recovery still need
the native integration and existing durable attempt guard.
