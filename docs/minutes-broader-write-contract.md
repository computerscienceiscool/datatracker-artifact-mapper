# Minutes operations beyond a single-session same-format write

TODO 025 qualified the native effects below on Datatracker
`7b52f70b85dc63c152f861873ed7317323885f90`. The mapper implements creation
and same-format revision for standalone Markdown, PDF and TXT in its
single-session scope. The following proposals require separate review.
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

Dependency: agree with Datatracker on the preview contract and expose a
supported way to obtain the expected result from the actual target. The
inspected Minutes upload/download interfaces provide no pre-write normalized
hash bound to exact input. A post-write hash alone cannot establish what
the user reviewed. A pinned offline sanitizer could be considered separately
if its equivalence to the target and trust/upgrade contract can be verified.
Until then HTML and HTM remain preparation/native evidence only.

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

Dependency: obtain an explicit decision on allowable shared/replacement and
format-transition scopes and authority. A supported preview of replacement
side effects is needed where the mapper cannot enumerate the native cascade
from public observations. Existing GETs are observations without an atomic
expected-state guard. The owning teams must decide whether a reviewed,
bounded write may use that race-prone native form or requires a native
conditional write. Qualification on fictional fixtures does not settle that
decision. The existing mapper keeps all three paths outside its write scope.
