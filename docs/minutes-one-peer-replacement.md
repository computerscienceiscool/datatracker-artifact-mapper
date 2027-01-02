# Decision on guarded one-peer PDF Minutes replacement

JJ authorized the Datatracker and mapper owners to implement one guarded
replacement of an existing shared PDF covering exactly two scheduled
sessions in one meeting and owning group. The initiating session must own
the session-specific canonical Minutes document. Its document and link
stay in place and advance to the new PDF revision. The second session
keeps its existing association ID and continues to see the exact prior
PDF through a newly created session-specific document at revision `00`.
This operation requires the second session's canonical copy name and
material namespace to be unused. Preview refuses a byte-identical PDF
with `409 unsupported_scope`. Keep the existing single document and both
links when the intended content stays shared.

Before replacement, two links point to one Document ID, so an ordinary
shared revision advances both sessions. After replacement, the links point
to two independent Document IDs with one association each. The peer's
copy provenance records where its first PDF came from. It is a historical
record. Later revisions follow the individual document and its own link.

Use the authenticated Person and the existing material-manager or
Secretariat authorization. Check permission, cutoff and activity for
both sessions. Both sessions must have an official assignment and exactly
one Minutes association. This uses existing authority within the same
group. Cross-group approval or delegated authority needs a separate
team decision.

## Native behavior and limits

In Datatracker `7ef65eb385d896a3f5a39a875a772364bbcf07d5`,
`save_session_minutes_revision` with replacement intent selects the
initiating session's `material_document_name(..., group_wide=False)`.
If that name identifies an existing document, `reclaim_material_name`
copies its current material for other linked sessions before the owner
advances. With exactly one peer and an absent peer name, the native
result is one new peer Document, the original peer association updated
in place, one peer `new_revision` event and a copy comment, one new owner
`new_revision` event, and the original owner association advanced. TODO
025 observed that effect in fictional fixtures. The ordinary helper can
also recurse into existing destinations or leave a peer on the new
content if old bytes are missing. The guarded operation requires an
exact bounded executor with neither behavior.

| Required before state | Proposed effect |
| --- | --- |
| Existing active owner PDF at revision `N`, with a supported next revision and a canonical name derived from the initiating session's current official assignment. | Preserve owner ID, name, group, canonical URL, prior events and PDF at `N`. The owner gains revision `N+1` with the reviewed PDF and one event by the authenticated Person. |
| Exactly two existing association IDs, both at `N`, one for the owner and one for the eligible peer in the same meeting and group. | The owner association stays on the original document and advances to `N+1`. The peer association keeps its ID and session and points to the peer copy at `00`. The association count stays two. |
| Peer session-specific canonical name is distinct and completely absent. Its revision `00` destination and the owner's next revision destination are unoccupied. | Create one active peer Minutes document with the expected canonical name and group. Store the exact prior owner PDF at `00` and identify its source document and revision in copy history. Both peer events name the actual actor. |
| Reviewed old owner bytes available and consistent in local material serving and BlobDB when enabled. Prepared new PDF has an exact source fingerprint. | Owner current URL serves the new PDF and peer current URL serves the old PDF copy. The old owner revisioned URL continues to serve its exact PDF. |

Refuse an owner source named for the group or another session, a third or
duplicate association, a distinct competing Minutes link on either session,
an inactive peer, cross-group or cross-meeting identity, any existing
peer document or name alias, pre-existing destination material, missing
or inconsistent old bytes, unsupported storage, and either destination
being identical to the other canonical name. Compute both names with
`material_document_name(..., group_wide=False)` from the respective
official assignments. Distinct timeslots can still collide because the
names use the scheduled minute. Check destination absence in Document
and tombstone names, revision files, BlobDB, StoredObject names including
deletions, and versionless or revisioned ResolvedMaterial aliases.
Recursion, a reused peer document, repairs to conflicting state, and
unreviewed extra effects stay outside the decision.

## Preview, execution and recovery

Use a dedicated v4 replacement operation with separate routes and signing
salt. The agreed operation is `pdf_one_peer_replacement`. The owner session
provides `/minutes/replacement/preview` and `/minutes/replacement` for
multipart POSTs, and `/minutes/replacement/state?peer_session_id=ID` for
the joint GET. Only the guarded submit carries the preview binding.
Keep guarded v1, v2 and v3 wire behavior unchanged. An authenticated
explicit file preview binds the operating Person, target origin, source
bytes, complete old owner/peer state, the schedule fingerprints of both
sessions, the exact routes and expected effects in the table, and the
absence of both destinations. The absent peer name is the reviewed
identity for the new allocation. The native receipt supplies its allocated
ID and actual events. A renewed preview must match the complete reviewed
intent before a separately confirmed write. The binding stays transient
and the mapper uses the original plan's durable one-attempt journal.

Both ordinary Minutes upload and ordinary removal participate in the
meeting lock qualified under TODO 032. Use the same lock and lock both
sessions, their schedule data, the existing document and exact link rows
in consistent order. Recheck the complete graph and authority before
changing anything. Create exactly the reviewed peer copy and update only
the reviewed association. Do not fall through to recursive reclaim.

Stage the two exact PDFs with exclusive, no-overwrite destinations. In
the proposed storage profile, use one PostgreSQL database alias for the
application rows, Blob, StoredObject and ResolvedMaterial, with replication
disabled. The two filesystem publications require checked cleanup under
the lock. Clean up only files produced by this attempt if
it fails while holding the lock. Preserve the original files and URLs.
Test a failure after staging each file and during database commit. A known
refusal must happen before mutation. If storage or response failure leaves
commit or cleanup ambiguous, keep the journal uncertain and require
reconciliation. There is no automatic repeat authorization.

Provide a single authenticated GET observation under the meeting lock to
verify the two affected documents, links and exact events together after
the attempt, including
the copy's source document and revision. Confirm every expected owner and
peer identity and that only the two reviewed links remain. Fetch five exact
material responses using the pinned native serving contract: prior owner
revision, new owner revision, owner current, peer revision `00` and peer
current. Three serve the prior bytes and two serve the new bytes. Recover
against the same reviewed actor and effect set after a lost response. An
unavailable copy, history mismatch or changed link leaves the attempt
uncertain.

## Disposable acceptance

See the [compiled mapper results](coordination-26-09-status.md#todo-034-exact-native-one-peer-replacement-proof).
The Datatracker owner measured storage and database rollback separately.

- Seed exactly the owner and peer in a fictional meeting. Qualify one
  positive native replacement with stable link IDs, two Documents, three
  expected new events, correct copy provenance, native actor and exact
  storage and HTTP bytes at all five URLs.
- After verifying the split, create a fresh standalone same-format PDF
  revision for the owner with a distinct reviewed payload. Verify the
  owner document and link advance and one actual-actor event is recorded.
  The peer Document ID, association ID, revision `00`, events, current
  PDF digest and revisioned PDF digest must all match their post-split
  values.
- Create a fresh standalone same-format PDF revision for the peer with a
  different payload. Verify the peer document and link advance with one
  actual-actor revision event. The owner's IDs, revision, events, current
  PDF and revisioned PDF must remain at their verified pre-edit values.
  After both edits, read back the original owner revision, the peer's
  revision `00` and its copy event with the original source document and
  revision. Each Document must still have exactly its one original link.
- Verify default and shared-revision confirmation cannot authorize
  replacement. Require explicit replacement preview and confirmation.
- Test an existing peer name, alias or orphan material, an occupied owner
  revision, changed schedule or association, competing allocation, denied
  or inactive peer, missing original bytes, and a collision that ordinary
  reclaim would recurse into. Confirm no partial effects for each refusal.
- Interleave an ordinary write or removal with the guarded operation.
  Test storage and row failures after the first and second staged files,
  including a failure while updating the existing peer link.
  Verify original material, links and history survive. Test concurrent
  repeat blocking, committed-response loss and authenticated GET-only
  recovery of the two document effects without another submission.

Other format pairs and cross-group authority are unselected future scope.
MAP-09 needs owner-reviewed archive mappings, privacy and
publication decisions, and adoption authority. MAP-10 needs the selected
capture provider and hosting destination plus authorization for restricted
media. The existing recording-reference workflow is complete for its scope.
