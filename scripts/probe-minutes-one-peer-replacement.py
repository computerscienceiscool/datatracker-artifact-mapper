"""Verify native PDF document split, recovery and independent later edits."""
import datetime
import json
import os
from pathlib import Path
import subprocess

from django.conf import settings
from ietf.doc.models import DocEvent, NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.models import SessionPresentation
from pyquery import PyQuery

from guarded_probe import affected_state, fingerprint, minutes_route


def qualify(report, check, traffic, signed_in, fixture_client, chair, owner, peer, loss):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    cookie = fixture_client.cookies[settings.SESSION_COOKIE_NAME].value
    jar = root / "one-peer-replacement.cookies"
    with os.fdopen(os.open(jar, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        stream.write("# Netscape HTTP Cookie File\n")
        stream.write(f"127.0.0.1\tFALSE\t/\tFALSE\t0\t{settings.SESSION_COOKIE_NAME}\t{cookie}\n")
    runs = report["replacement_cli"] = []

    def command(*args):
        return [str(root / "dtmap"), "minutes", *map(str, args)]

    def record(label, returncode, stdout, stderr, expected):
        runs.append({"label": label, "exit": returncode})
        check(label + " expected exit without credentials in output", returncode == expected
              and cookie not in stdout and cookie not in stderr)
        return json.loads(stdout) if stdout else None

    def run(label, expected, *args):
        result = subprocess.run(command(*args), capture_output=True, text=True, timeout=45)
        return record(label, result.returncode, result.stdout, result.stderr, expected)

    def prepare(label, bundle, *scope):
        since = len(traffic)
        plan = run(label + " upload plan", 0, "upload-plan", "--minutes-plan", bundle / "minutes-plan.json",
                   "--publish-minutes-format", "pdf", "--output-dir", root / (label + "-plan"))
        path = Path(plan["plan_json"])
        checks = run(label + " authenticated preflight", 0, "preflight", "--plan", path, "--cookie-jar", jar,
                     "--output-dir", root / (label + "-preflight"), *scope)
        check(label + " planning and preflight are GET-only", all(item["method"] == "GET" for item in traffic[since:]))
        return path, Path(checks["preflight_json"])

    def preview(label, preflight):
        result = run(label + " preview", 0, "guarded-preview", "--preflight", preflight, "--cookie-jar", jar,
                     "--output-dir", root / (label + "-preview"), "--confirm-preview")
        return Path(result["preview_json"])

    def download(route):
        response = signed_in.get(origin + route, headers={"Accept": "application/pdf", "Accept-Encoding": "identity"},
                                 timeout=15, allow_redirects=False)
        check("expected HTTP 200 PDF at the bound material route", response.status_code == 200
              and response.headers["Content-Type"] == "application/pdf")
        return response.content

    def snapshot(session):
        link = SessionPresentation.objects.select_related("document").get(session=session, document__type_id="minutes")
        doc = link.document
        route = f"/meeting/{session.meeting.number}/materials/{doc.name}"
        filename = f"{doc.name}-{doc.rev}.pdf"
        versioned = f"{route}-{doc.rev}.pdf"
        current_bytes, versioned_bytes = download(route), download(versioned)
        local_bytes = (Path(session.meeting.get_materials_path()) / "minutes" / filename).read_bytes()
        check("current, revisioned and filesystem PDF match", current_bytes == versioned_bytes == local_bytes)
        if settings.ENABLE_BLOBSTORAGE:
            check("native BlobDB PDF matches the exact material", current_bytes == retrieve_bytes("minutes", filename))
        return {"id": doc.pk, "name": doc.name, "group": doc.group_id, "link": link.pk, "revision": doc.rev,
                "linked_revision": link.rev, "links": list(doc.presentations.order_by("pk").values_list("id", "session_id", "rev")),
                "events": list(DocEvent.objects.filter(doc=doc).order_by("pk").values_list("id", "type", "rev", "by_id", "desc")),
                "current": fingerprint(current_bytes), "versioned": fingerprint(versioned_bytes)}

    original_bundle, new_bundle = root / "prepared", root / "prepared-revised-first"
    peer_bundle = root / "prepared-replacement-peer"
    old = (original_bundle / "derivatives/pdf/minutes.pdf").read_bytes()
    new = (new_bundle / "derivatives/pdf/minutes.pdf").read_bytes()
    peer_edit = (peer_bundle / "derivatives/pdf/minutes.pdf").read_bytes()
    check("fixture uses distinct initial and replacement PDF content", old != new and peer_edit != old)
    route = origin + minutes_route(owner)
    form = signed_in.get(route, timeout=15, allow_redirects=False)
    token = PyQuery(form.content)('form[enctype="multipart/form-data"] input[name="csrfmiddlewaretoken"]').val()
    check("ordinary origin form and CSRF are available", form.status_code == 200 and bool(token))
    fields = {"csrfmiddlewaretoken": token}
    headers = {"Origin": origin, "Referer": route, "Accept": "application/json"}
    seed = signed_in.post(route, data={**fields, "apply_to_sessions": str(peer.pk)}, headers=headers,
                          files={"file": ("minutes.pdf", old, "application/pdf")}, timeout=15, allow_redirects=False)
    check("fictional baseline shared PDF was created by ordinary upload", seed.status_code == 302)
    before_owner, before_peer = snapshot(owner), snapshot(peer)
    check("before split exactly two association IDs point to one Document", before_owner["id"] == before_peer["id"]
          and before_owner["link"] != before_peer["link"] and len(before_owner["links"]) == 2
          and before_owner["revision"] == before_peer["revision"] == "00" and before_owner["current"] == fingerprint(old))

    before = affected_state(root)
    identical = signed_in.post(route + "/replacement/preview", data=fields, headers=headers,
                               files={"file": ("minutes.pdf", old, "application/pdf")},
                               timeout=15, allow_redirects=False)
    check("native identical PDF preview refuses with unsupported_scope", identical.status_code == 409
          and identical.json() == {"schema_version": 4, "code": "unsupported_scope"})
    same_plan, same_preflight = prepare("identical replacement", original_bundle, "--replace-peer", str(peer.pk))
    same_preview = root / "identical-replacement-preview"
    since = len(traffic)
    run("identical PDF replacement preview", 2, "guarded-preview", "--preflight", same_preflight,
        "--cookie-jar", jar, "--output-dir", same_preview, "--confirm-preview")
    check("identical PDF preview saves no receipt or attempt and emits no submission",
          not (same_preview / "minutes-guarded-preview.json").exists()
          and not (same_plan.parent / "minutes-upload-attempt.json").exists()
          and [hit for hit in traffic[since:] if hit["method"] == "POST"]
          == [{"method": "POST", "path": minutes_route(owner) + "/replacement/preview", "status": 409}])
    check("identical PDF refusal preserves the one shared document, both links, exact bytes and history",
          affected_state(root) == before and snapshot(owner) == before_owner and snapshot(peer) == before_peer)

    plan, preflight = prepare("replacement", new_bundle, "--replace-peer", str(peer.pk))
    receipt = preview("replacement", preflight)
    review = json.loads(receipt.read_text())
    effects = review["replacement_effects"]
    check("v4 review binds exact shared baseline and both destination effects", review["review"]["operation"] == "pdf_one_peer_replacement"
          and review["replacement_peer_state"]["target"]["session_id"] == str(peer.pk)
          and effects["document_id"] == str(before_owner["id"]) and effects["actor_id"] == str(chair.pk)
          and effects["destination_absent"] and effects["owner_link"]["id"] == str(before_owner["link"])
          and effects["peer_link"]["id"] == str(before_peer["link"]) and effects["peer_link"]["revision"] == "00"
          and effects["peer_name"] != before_owner["name"] and affected_state(root) == before)
    args = ("guarded-upload", "--preview", receipt, "--cookie-jar", jar, "--confirm-upload", "--confirm-replacement")
    since = len(traffic)
    run("missing replacement confirmation", 2, *args[:-1])
    run("shared confirmation differs from replacement", 2, *args[:-1], "--confirm-shared-revision")
    check("wrong confirmation sent no requests", len(traffic) == since)

    files = {"file": ("minutes.pdf", new, "application/pdf")}
    contender = signed_in.post(route + "/replacement/preview", data=fields, headers=headers, files=files,
                               timeout=15, allow_redirects=False)
    check("separate v4 binding has identical effects before commit", contender.status_code == 200
          and contender.json()["effects"] == effects)
    contender_headers = {**headers, "Datatracker-Minutes-Preview": contender.json()["binding"]}
    peer_slot = peer.official_timeslotassignment().timeslot
    reviewed_time = peer_slot.time
    try:
        peer_slot.time += datetime.timedelta(minutes=1)
        peer_slot.save(update_fields=["time"])
        since = len(traffic)
        run("changed peer schedule", 2, *args)
        check("changed schedule sends no native submission and creates no journal",
              not any(hit["method"] == "POST" and hit["path"].endswith("/minutes/replacement") for hit in traffic[since:])
              and not (plan.parent / "minutes-upload-attempt.json").exists() and affected_state(root) == before)
    finally:
        peer_slot.time = reviewed_time
        peer_slot.save(update_fields=["time"])

    peer_path = Path(peer.meeting.get_materials_path()) / "minutes" / Path(effects["peer_download_route"]).name
    with peer_path.open("xb") as occupied:
        occupied.write(old)
    try:
        occupied_state = affected_state(root)
        collision = signed_in.post(route + "/replacement", data=fields, headers=contender_headers, files=files,
                                   timeout=15, allow_redirects=False)
        check("occupied peer material refused with no partial effects", collision.status_code == 409
              and collision.json() == {"schema_version": 4, "code": "state_changed"}
              and occupied_state == affected_state(root))
    finally:
        peer_path.unlink()

    loss.armed = True
    with subprocess.Popen(command(*args), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True) as pending:
        try:
            check("native split committed before response loss", loss.committed.wait(timeout=20))
            marker = json.loads((plan.parent / "minutes-upload-attempt.json").read_text())
            check("uncertain attempt was durable before response loss", marker["state"] == "uncertain" and marker["post_may_have_occurred"])
            since = len(traffic)
            run("concurrent same-plan replacement", 2, *args)
            check("concurrent repeat emitted no HTTP", len(traffic) == since)
        finally:
            loss.release.set()
        stdout, stderr = pending.communicate(timeout=45)
        uncertain = record("native committed response lost", pending.returncode, stdout, stderr, 4)
    check("wire 503 preserved uncertainty after native 200", uncertain["state"] == "uncertain" and loss.native_status == 200)
    loss.block_state = False
    native_before = affected_state(root)
    stale = signed_in.post(route + "/replacement", data=fields, headers=contender_headers, files=files,
                           timeout=15, allow_redirects=False)
    check("stale contender refused without changing the two-document result", stale.status_code == 409
          and stale.json() == {"schema_version": 4, "code": "state_changed"} and native_before == affected_state(root))
    since = len(traffic)
    recovered = run("replacement GET-only recovery", 0, "guarded-reconcile", "--plan", plan, "--cookie-jar", jar)
    verified_routes = {effects[key] for key in ("previous_download_route", "new_download_route", "current_download_route",
                                                "peer_download_route", "peer_current_download_route")}
    recovery = traffic[since:]
    check("recovery used only GETs and checked both documents and five PDF routes", recovered["verified"]
          and recovered["attempt_json"] == uncertain["attempt_json"] and all(hit["method"] == "GET" for hit in recovery)
          and verified_routes <= {hit["path"] for hit in recovery}
          and sum(hit["path"].endswith("/minutes/replacement/state") for hit in recovery) == 2)
    result = json.loads(Path(recovered["attempt_json"]).read_text())["replacement_verified"]
    split_owner, split_peer = snapshot(owner), snapshot(peer)
    copy = result["copy"]
    copy_event = DocEvent.objects.get(pk=copy["event_id"])
    check("split preserves both link IDs and creates one separate peer Document", split_owner["id"] == before_owner["id"]
          and split_owner["link"] == before_owner["link"] and split_peer["link"] == before_peer["link"]
          and split_peer["id"] != split_owner["id"] and split_peer["name"] == effects["peer_name"]
          and split_owner["links"] == [(before_owner["link"], owner.pk, "01")]
          and split_peer["links"] == [(before_peer["link"], peer.pk, "00")])
    check("split preserves lineage and exact old/new material", split_owner["current"] == fingerprint(new)
          and split_peer["current"] == fingerprint(old) and download(effects["previous_download_route"]) == old
          and copy["source_document_id"] == str(before_owner["id"]) and copy["source_revision"] == "00"
          and copy_event.doc_id == split_peer["id"] and copy_event.by_id == chair.pk and copy_event.type == "added_comment"
          and NewRevisionDocEvent.objects.get(doc_id=split_owner["id"], rev="01").by_id == chair.pk
          and NewRevisionDocEvent.objects.get(doc_id=split_peer["id"], rev="00").by_id == chair.pk)

    def edit(label, bundle):
        _, preflight = prepare(label, bundle)
        reviewed = preview(label, preflight)
        result = run(label + " standalone guarded revision", 0, "guarded-upload", "--preview", reviewed, "--cookie-jar", jar, "--confirm-upload")
        check(label + " standalone revision verified", result["verified"])

    edit("independent owner", original_bundle)
    owner_edit = snapshot(owner)
    check("later owner edit leaves peer identity, events and bytes unchanged", owner_edit["id"] == split_owner["id"]
          and owner_edit["link"] == split_owner["link"] and owner_edit["revision"] == "02" and owner_edit["current"] == fingerprint(old)
          and owner_edit["events"][:-1] == split_owner["events"] and owner_edit["events"][-1][3] == chair.pk
          and snapshot(peer) == split_peer)
    edit("independent peer", peer_bundle)
    later_peer = snapshot(peer)
    check("later peer edit leaves owner identity, events and bytes unchanged", later_peer["id"] == split_peer["id"]
          and later_peer["link"] == split_peer["link"] and later_peer["revision"] == "01" and later_peer["current"] == fingerprint(peer_edit)
          and later_peer["events"][:-1] == split_peer["events"] and later_peer["events"][-1][3] == chair.pk
          and snapshot(owner) == owner_edit)
    check("original owner and peer copy revision survive both independent edits",
          download(effects["previous_download_route"]) == download(effects["peer_download_route"]) == old
          and DocEvent.objects.filter(pk=copy_event.pk, doc_id=split_peer["id"], by=chair).exists()
          and owner_edit["links"] == [(before_owner["link"], owner.pk, "02")]
          and later_peer["links"] == [(before_peer["link"], peer.pk, "01")])
    report["replacement"] = {"owner_document": split_owner["id"], "peer_document": split_peer["id"],
                             "owner_link": split_owner["link"], "peer_link": split_peer["link"], "actor": chair.pk,
                             "copied_from": copy, "prior_pdf": fingerprint(old), "new_pdf": fingerprint(new),
                             "later_revisions": {"owner": owner_edit["revision"], "peer": later_peer["revision"]}}
    report["outcome"] = "one-peer-replacement-verified"
