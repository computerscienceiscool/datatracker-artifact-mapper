# Minutes operations beyond a single-session same-format write

TODO 025 qualified the native effects below on Datatracker
`7b52f70b85dc63c152f861873ed7317323885f90`. The mapper implements creation
and same-format revision for standalone Markdown, PDF and TXT, and guarded
HTML and HTM creation and same-extension revision. The following proposals
require separate review.
The [coordination report](coordination-26-09-status.md) records the observed
native requests, identity changes and hashes.

## Read-only impact planning

TODO 026 adds an authenticated GET-only command. Start with the private
JSON from `minutes upload-plan`. A broader proposal can carry an upload
blocker and still serve as evidence for impact planning.

```sh
dtmap minutes impact-plan \
  --plan /work/proposed/minutes-upload-plan.json \
  --operation shared-revise \
  --output-dir /work/new-minutes-impact
```

Select exactly one operation for the report:

| Operation | Accepted observed input |
| --- | --- |
| `shared-revise` | Same-format proposal for an existing document with at least two verified associations. |
| `replace` | Same-format proposal for an existing shared document. Lists existing canonical-name candidates and observed links. |
| `format-change` | Different prepared extension and one existing unshared document. |

Use the saved login for the exact loopback origin or pass
`--cookie-jar PRIVATE-FILE`. The mapper rechecks source bytes, target,
current document, complete link set, and actual Person. It checks the actual
form for each known same-meeting session and records whether a supported form
was readable. An inaccessible or incompatible form is recorded as
`not_verified`. Readability is evidence of a GET, with no inference of
permission to write. The planner repeats its observations and refuses to
save a snapshot if the visible state changes.

The private output pair is `minutes-impact-plan.json` and
`minutes-impact-plan.md`, with the original plan SHA-256, canonical IDs,
revisions, owner-group resources, current/selected hashes, associations,
actor and blockers. The report contains no session cookie, raw form or
CSRF token. The receipt type is separate from submission preflight.

For replacement, the read-only namespace inventory is bounded to 20
existing documents and 100 total candidate associations. Truncation,
ambiguity and contradictory observations cause refusal. This is an
inventory of observed candidates, including unlinked ones, with no
prediction of new identities or the complete native cascade.
`complete_native_effects_verified` and `eligible_for_upload` remain false.

## HTML and HTM normalization

The native form validates UTF-8 and may remove a BOM. The save path sends
HTML and HTM through Datatracker's `ietf.utils.html.clean_html`. The
qualified image used Bleach 6.4.0 with the Datatracker-configured allowlists.
The benign 89-byte test document became 29 bytes for either extension.
The native material response returned those exact transformed bytes.
Reimplementing this sanitizer approximately in Go would leave a gap in
post-write verification.

Proposed contract for Datatracker and the mapper:

1. Datatracker provides a read-only validation/preview operation using the
   same upload form rules and the same sanitizer as material storage. The
   operation accepts the exact selected file bytes, extension and submitted
   MIME type. It returns the matchable sanitizer/validation identity, input
   SHA-256 and byte count, and normalized output SHA-256 and byte count.
   It makes no material record, file or association changes. The target
   installation owns this capability and its authorization.
2. The mapper saves those fields and the exact target in private plan
   evidence. The reviewed proposal shows clearly that source and stored
   representations differ. If the preview can provide the exact result for
   content review, it stays in a private output bundle.
3. Authenticated preflight and submission recheck the bound input, native
   version and expected normalized hash. If the preview is unavailable,
   changed, or unable to validate the exact input, refuse before POST.
4. Once confirmed, submit the original bound bytes once. Check storage and
   download against the independently previewed expected hash and size,
   along with the native document, revision, association and actor checks.
   A mismatch remains unresolved and blocks automatic retry.

TODO 030 qualified this contract for standalone HTML and HTM on native
Datatracker `608c56add`. The mapper uses the native preview and conditional
writer and verifies the result against the reviewed normalized digest. Shared,
replacement and format-changing operations retain the separate effects and
authority dependency below. [Guarded workflow](user-guide.md#guarded-minutes-commands).

## Shared revision, replacement and format changes

The native form can advance every already-linked session when revising one
document, even with additional session controls left blank. A replacement
can reuse the owner's interim document name and create or revise separate
documents for other sessions, relinking them while retaining their old
content. The native reclaim function can recurse when a copy target already
exists and is shared. A TXT-to-PDF transition changes the selected file type
while advancing the same document and retaining old TXT bytes.

Proposed guards and required ownership decisions:

| Operation | Reviewed plan before any write | Required after-write evidence |
| --- | --- | --- |
| Shared same-format revision | Explicit shared-revision intent. Enumerate the complete affected association set with session/meeting/group, association ID, current revision, canonical document and old file hash. Recheck the actual actor and applicable authority for every affected session. No new associations are implied. | Same document and exact approved links at the new revision, new bytes, older bytes and actual actor. |
| Replacement | Explicit replacement intent. Enumerate each expected unlink/relink, the known canonical name and prior history for the owner and every peer, and all collision/reclaim targets. Refuse when the complete cascade cannot be established through supported reads. | Verify every old/new link, document identity or planned creation, file/history preservation for each peer, owner bytes and actor. |
| Format transition | Explicit transition intent and approved old and new format. Begin with one unshared document if authorized. Bind canonical identity, old file extension/hash, new artifact hash and exactly one association. HTML normalization would also require the contract above. | Same identity, verified old download, expected new kind/extension and bytes, new revision, link and actor. |

## Decision request

JJ assigned the Datatracker owner and mapper one opt-in guarded **TXT-to-PDF
revision** of an existing unshared Minutes document. The approved scope is one scheduled,
active session where the Document and association belong to the route
session's group. Preserve the Document ID, canonical name, existing
association ID and the revisioned TXT download. Advance exactly one
revision, point the current unversioned Minutes link at the PDF, and record
the authenticated Person for the new PDF. Require
explicit format-transition intent in review and confirmation. Keep the
standalone same-extension v1 contract and existing browser form behavior.

This increment uses the existing group material-manager or Secretariat
permission, cutoff handling and storage profile. It needs no new role,
cross-group approval rule or replacement cascade. The native TXT-to-PDF
effect was already observed in the TODO 025 fictional fixture. This proposal
adds native conditional execution and independent recovery in that same
bounded scope. Other format pairs can be considered with their own
normalization and exact download evidence.

After that proof, consider a same-format shared PDF revision within one
meeting and one owning group. Require native permission for every affected
session and explicitly review every link. Consider replacement separately
because the native operation can create copies and relink peers. For any
cross-group case the owners must decide whether it stays unavailable or an
existing actor with authority for every affected owner may execute it. Any
delegated or separate group approval workflow is a team policy decision. No
new role or approval workflow is needed for the first increment.

## Native effects and permission boundary at `608c56add`

The guarded v1 `minutes_guard.permitted_session` requires an authenticated
Person, the matching meeting/session and configured origin,
`Session.can_manage_materials`, the material cutoff with its Secretariat
exception, and a session that is neither cancelled nor rescheduled.
`Session.can_manage_materials` delegates to the session group's existing
`GroupFeatures.matman_roles` or Secretariat permission. Require scheduled
target state and existing document/association authority as part of the
review. Reevaluate these checks for each affected session in any broader
operation and compare each document's actual owning group. Keep the more
restrictive same-group requirement for the initial shared and replacement
proposals.

| Operation | Native mutation and complete effect set |
| --- | --- |
| Single-session format change | `save_session_minutes_revision` reuses the linked document and its name when `replace=False`, increments the revision, writes the file with the selected extension and adds the actual Person's revision event. `link_material_to_sessions` advances the existing association. Require the target's sole association and an absent next revision file/blob. The old revision and its URL remain available. |
| Shared same-format revision | `link_material_to_sessions` advances every non-deleted, already-linked session in the meeting even with `apply_to_sessions` empty. Explicit extra sessions can displace another Minutes link. The guarded proposal must enumerate all associations, including rows native code would skip, then refuse if any is deleted, inactive, stale, duplicated, foreign to the group/meeting, or would require unlinking another document. For an eligible shared revision, every existing association ID advances to the same new revision. |
| Replacement | `save_session_minutes_revision` may allocate the selected session's canonical document or reuse an existing canonical name. `reclaim_material_name` can copy the old bytes into peer canonical documents, increment their revisions, add copy/history events, advance their existing links and relink or remove redundant source associations. A candidate already shared may trigger recursive reclamation. The routine can also leave peers linked if the old bytes are missing, and can include inactive peers. A guarded operation must refuse such partial or out-of-scope outcomes. |

The ordinary `upload_session_minutes` POST checks authority on the route
session. Form readability and the submitted checkbox list therefore do not
establish authority over every affected owner or session. Use the existing
native authorization checks for the complete effects set, with deterministic
locking, both at preview and immediately before mutation. Reuse
`lock_minutes_meeting` on both guarded and ordinary writes. Audit additional
writers of the affected rows and material namespace, and keep scope closed
where a competing writer can bypass the expected-state check. The guarded
v1 code and ordinary Minutes POST share this lock already. The bounded
proposal retains the qualified local material-serving and storage profile.
Cross-meeting effects would require a wider lock and authority design.

## Decision request for a shared PDF revision

JJ authorized one explicitly guarded PDF-to-PDF revision of an existing shared
Minutes document. Limit the first increment to two or more existing links
within one meeting and one owning group, with the route session in that set.
Require each linked session to be scheduled and eligible for Minutes changes.
Keep v1 standalone and v2 TXT-to-PDF behavior and negotiate a distinct
shared-PDF operation with the Datatracker owner. No new role is needed for
this scope: the native actor must satisfy `Session.can_manage_materials`,
the existing cutoff and Secretariat exception, and the active-session
check for every affected session. Require the document owner to be that
same group. Whether cross-group changes may use an actor with authority
across all groups remains a separate policy decision.

Bind the authenticated Person, origin, native validator/storage profile,
canonical document/name/owner, prior revision/publication event, old PDF
route and fingerprint, and the complete ID-sorted association set in private
review evidence. Record each association's ID, document, session,
meeting/group ownership, revision and eligibility. Preview the new PDF
fingerprint and revisioned URL, the new revision, one new revision event by
the authenticated Person, and the same association IDs at the new revision.
Reject missing, paginated, foreign, inactive, or ambiguous effects. Supplying
even one extra, removed or relinked association is outside this increment.

Under the native meeting lock shared with the ordinary upload form, recheck
the complete reviewed graph, all permissions, source and old bytes, and
absence of the next file/blob destination. Lock affected rows in a stable
order and retain staged exclusive writes in the qualified local-serving
storage profile. Confirm one submission using the mapper's original-plan
lock and durable attempt journal. After a reported commit or response loss,
use authenticated GETs to verify the same document, exact approved link set,
new revision event, prior PDF, current revisioned PDF and versionless PDF.
A mismatched after-state leaves the attempt uncertain.

Before this shared scope, qualify TODO 032 on the corrected native pin.
The ordinary removal path at `2af3623b6` can delete a Minutes association and
record a removal event outside the upload meeting lock. The independent
fixture must observe ordinary removal waiting on the corrected lock and
verify that stale v1/v2 bindings after removal or changes to the official
timeslot do not publish a revision or material.

Disposable acceptance should cover two eligible links and a successful
update reaching both, denial for an affected session, concurrently added
or changed links, a stale ordinary-form race, storage failure, and committed
response loss. A refusal must leave document, links, events and files
unchanged, and reconciliation must use GETs only. Repeat protection must
prevent a second guarded submission. Preserve existing v1 and v2 results.

## Authorized TXT-to-PDF implementation

JJ authorized the standalone increment. The mapper reuses GET
`/minutes/state` v1 and opts in through POST `/minutes/transition/preview`
and `/minutes/transition`. V2 binds the exact prior TXT, PDF source and
PDF output bytes, canonical document and link, actor, next revision,
destination absence, session status, storage profile and the three material
routes. A v2 receipt must match the reviewed effects. The mapper requires
`--format-transition txt-to-pdf` at preflight and
`--confirm-format-transition` with `--confirm-upload`, and verifies the
current unversioned PDF as well as both explicit revisioned downloads.
[Command sequence](user-guide.md#guarded-txt-to-pdf-revision).

The mapper uses the dedicated native v3 `/minutes/shared-revision/preview`
and `/minutes/shared-revision` POST routes. Read-only `/minutes/state` retains
its v1 representation. V3 reviewed effects carry the complete prior and
next association arrays in numeric association order and a digest of the
scheduled coordinates of every affected session. The mapper compares both
arrays and the digest when renewing the preview. The server rechecks the
opaque binding and full effects under locks before committing.
[Shared command sequence](user-guide.md#guarded-shared-pdf-revision).

## Reviewed effects and recovery contract

Use a versioned extension with an explicit operation discriminator. A
current v1 client continues using its current strict response shapes. An
extension-aware client requires a matching operation and supported response
version before using a preview. Agree on the route/version negotiation with
the Datatracker owner. Retain the existing origin, loopback client, CSRF,
authentication and confirmation boundaries.

1. **Immutable before evidence.** Bind the original private upload and
   impact-plan hashes, input filename, declared MIME, byte count and digest,
   actual Person, configured origin, stable meeting ID/number, and explicit
   operation. For each affected document bind type, canonical ID and name,
   active state, owning group, revision, revision-event ID and actor, old
   representation media type/extension/digest/size and revisioned download
   route. Include all associations ordered by ID with document ID, link ID,
   linked revision, session ID, meeting and group IDs, and scheduled state.
   Identify affected canonical destinations and prove their current identity
   or absence, including the next file/blob path. Record the validator and
   native storage profile used. Use explicit absence and fail on truncated
   or contradictory inventories. The existing GET-only `impact-plan` remains
   observational evidence and cannot authorize a POST.
2. **Expected effects.** Return deterministic document and link changes in
   the explicit preview. Bind expected revisions, destination routes,
   preserved identity or planned creation, expected event type and actual
   actor, old file/history preservation, and original and native-produced
   artifact fingerprints separately. For the TXT-to-PDF increment two rows
   change in the reviewed document/link graph. The document advances
   to the PDF revision and the existing link advances with it. Include the
   expected PDF revision event. For a shared revision each enumerated link
   must advance and none may be added, deleted, or relinked. A bounded
   replacement should describe the exact peer link moves, destination
   documents and original content for each copy. Bind newly allocated IDs
   in the eventual receipt and verify them against previewed, previously
   absent names and owner/session keys. Keep the binding and expiry out of
   the saved review and journal.
3. **Conditional execution.** The mapper requires separate explicit preview
   and upload confirmation. Renew the preview and compare all non-secret
   review fields. Durably arm the existing one-attempt guard. Datatracker
   independently rechecks the full graph, affected owners and permissions,
   destinations, old bytes, source bytes and expected normalized output
   under the shared lock. Apply only the reviewed changes. Mismatches are
   versioned pre-mutation refusals. File/blob/row failures need the existing
   exclusive staged publication and rollback guarantees in the supported
   profile. A replacement implementation must extend that protection to
   each copy before enabling it. Ambiguous transport or storage outcomes
   keep the durable attempt uncertain.
4. **GET-only reconciliation.** Read the complete authorized after-state
   and revision events, verify preserved identities or approved new IDs,
   compare every link and owner, and fetch the old and new revisioned bytes
   with explicit media and identity encoding. For replacement also verify
   every peer's preserved content and the intended unlink/relink. Require
   the same actor and reviewed output. Verify current unversioned resolution
   selects the new PDF on the format-transition path. Unavailable state,
   changed association, wrong bytes or a second writer leaves the
   historical attempt unresolved. There is no automatic retry. Keep earlier
   verified evidence if a later observation differs.

For replacement, the smallest reviewable experiment is one owner session and
one active same-group peer, an unambiguous source document named for the
owner, and a peer copy name that is absent. Preview the peer name, owner,
source bytes and destination revision `00`, and preserve the owner's original
document and link while moving the peer's existing association to that copy.
Refuse another canonical collision, missing old bytes, inactive peer,
recursion or any unexpected owner, document or link. A later recursive version
would require tracing and locking the complete transitive set and proving
recovery of every file, event and association. The current bounded
GET-only namespace candidates do not provide that guarantee.

[TODO 034's bounded one-peer replacement decision](minutes-one-peer-replacement.md)
specifies the exact native effects, authority, transaction and recovery contract.

## Disposable acceptance

Run the authorized native increment and mapper against pinned Git archives
and separate local `jjparallel-map` database, material and container state.
Record actor, native request status, exact document/link IDs and old/new
download fingerprints, native storage hashes and cleanup. Retain the
existing standalone proof and exercise compatibility of the versioned CLI
and native browser form without repeating unrelated passing gates.

- **Format change first.** Start with one fictional TXT revision and one
  link. Preview and upload PDF with explicit transition confirmation. Verify
  canonical ID/name, owner and association unchanged, exact TXT download,
   exact PDF in storage and on GET including current unversioned resolution,
   and a single revision event by the actual Person. Include an unconfirmed
   operation, wrong extension/source, expired
  binding, stale revision/association, occupied next destination and missing
  upload authority. A trusted native refusal must preserve rows and bytes.
- **Concurrency and recovery.** Race an ordinary write and the guarded
  submission with the same reviewed before-state. Verify that a competing
  mutation causes stale refusal before side effects. Test another guarded
  attempt, an obstruction or storage failure, and a committed response lost
  after native success. Confirm the mapper can reconcile via authenticated
  GETs with the old and new bytes and never issues a second write.
- **Shared and replacement follow-through.** If separately assigned, test
  an authorized two-link shared PDF update and a denied peer, a link added
  after preview, an inactive/deleted or foreign peer, duplicate or competing
  Minutes links, and a complete no-partial-effects refusal. For replacement
  test the bounded absent peer destination, a competing allocation,
  unavailable original content, a recursive collision refused, and a
  failed copy preserving every original link and file. After a committed
  response loss verify each peer and owner using only GETs.
