# TODO 027 – Draft guarded Minutes client

Coordinator assigned independent mapper contract work while the native
interface at Datatracker proposal `88631afdb` awaits approval. Draft JSON
field names are a candidate for agreement with Datatracker. The documented
HTTP statuses and codes guide the tests.

Decision: implement response validation only. The code consumes supplied
responses and sends no HTTP, adds no CLI or upload path, and never persists
the transient preview binding. Test exact response bindings, stale previews,
strict pre-mutation classification, and independent state/representation
checks for one single-session creation or same-format revision. Validate
the server-reported normalized representation without running a sanitizer.
Unknown or inconsistent responses after an attempted write require
reconciliation and never authorize a repeat.

- [x] Exercise draft state, preview, submission and material response
  contracts with in-memory fixtures.
- [x] Record mocked evidence and the precise native approval/integration
  dependencies without changing existing adapter behavior.
