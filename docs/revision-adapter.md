# Explicit slide-file revision adapter

`dtmap revision-plan` and `dtmap revise --confirm-revision` replace the file of
one explicitly named existing slide Document. This is separate from new-deck
publication, pending proposal upload, and summary-to-abstract editing.

## Commands

First use ordinary offline `dtmap plan` to validate the replacement artifact
and metadata for the existing owner meeting/session. Do not upload a new pending
proposal. Then:

```sh
dtmap revision-plan \
  --plan /tmp/replacement/submission-plan.json \
  --document slides-existing-canonical-name \
  --cookie-jar /path/to/private-manager.cookies \
  --output-dir /tmp/new-revision-plan

# Review current/replacement hashes and every affected session in revision-plan.md.
dtmap revise \
  --plan /tmp/new-revision-plan/revision-plan.json \
  --cookie-jar /path/to/private-manager.cookies \
  --confirm-revision
```

Only unchanged eligible slide plans with exact `human-approved` summary status
can proceed. The commands do not set that status, infer who approved it, or
copy the source summary into the Document abstract. The existing title, name,
owner, abstract, and association identities/orders are preserved.

## GET-only review plan

The planner reads the owner session, meeting, current active Document, and
current file. Document/session/association/status lists are read through the
installed uncached list-resource implementation rather than trusting cached
revision detail objects. Current document JSON corroborates title, revision,
abstract, owner, and active state.

The private plan records Document ID/name, unchanged canonical URL, current and
expected next revision, old/new hashes and sizes, and every existing affected
session with its group, name, association ID/order/revision, and status event.
It queries all associations, not only the owner's. Existing links in other
meetings, deleted links, stale/mixed revisions, incomplete pagination,
malformed responses, and lists over 100 records are refused. Status histories
must use the supported timestamp and resource format; unrecognized input is
not treated as an empty history.

The existing deck must be attached to the explicit owning session. The named
route `/meeting/<meeting>/session/<session-id>/slides/<document-name>` must offer
the supported manager form: title, file, CSRF, and the `approved` checkbox.
Participant forms and forms offering extra session/scope controls are refused.
The replacement must use the current canonical filename extension and contain
different bytes. Current and replacement files are limited to 64 MiB. Supported
revision numbering is canonical `00` through `999998`, advancing by one.

The output directory must be new and outside source artifacts. JSON/Markdown
files use private permissions. Planning makes GET requests only; source files
remain unchanged and no new Document, association, or proposal is requested.

## Explicit publication and verification

`revise --confirm-revision` revalidates the original source and exact current
snapshot. File, revision, abstract, title, owner, session, status-history, or
scope changes require a new plan. It freezes the replacement bytes before one
multipart POST to the named existing-deck route, sending only unchanged title,
file, CSRF, and `approved=on`. This is immediate manager publication, not a
pending revision proposal. No extra session fields are sent.

The client checks the expected session redirect, fresh next revision, unchanged
Document identity/title/abstract/owner, and the exact same associations/orders
with updated revisions. Separate cookie-free downloads must match both the
new file and preserved prior revision. Success is `revision-published`.

Private `revision-result.json` and `.md` checkpoint before POST and record old,
requested, and observed revisions, both hashes, affected sessions, HTTP status,
and verification. Existing results or an in-progress marker block repeat use
of the same plan directory. After a POST, any unexpected result is
`outcome-unknown`, exit 5: inspect current revision, history, associations, and
both files before any retry. There is no automatic retry or global deduplication
across newly generated plans. Credentials and raw responses are not recorded.

## Limits

The server has no atomic expected-revision precondition. Another editor can
change a record after preflight and before POST. These checks cannot prevent
or undo every concurrent change; coordinate edits and inspect uncertain results.
Ordinary platform notifications, material resolution, and post-processing can
run. Cross-meeting updates, format/title/ownership changes, additional-session
selection, and participant revision proposals are outside this initial adapter.
The actual integration exercises PDFs and anonymous file access on the local
fork; this does not promise compatibility with every version or private host.

[Implementation evidence](https://github.com/computerscienceiscool/26-09/blob/main/reports/research/datatracker-artifact-revision-proof.md)
· [TODO 009](../TODO/009-explicit-slide-file-revisions.md).
