"""Qualify one all-linked shared PDF revision on native Datatracker."""
from datetime import timedelta
import json
import os
from pathlib import Path
import subprocess

from django.conf import settings
from ietf.doc.models import NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.factories import TimeSlotFactory
from ietf.meeting.models import SchedulingEvent, SessionPresentation
from pyquery import PyQuery

from guarded_probe import affected_state, fingerprint, minutes_route


def qualify(report, check, traffic, signed_in, fixture_client, chair, session, peer, loss):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    cookie = fixture_client.cookies[settings.SESSION_COOKIE_NAME].value
    jar = root / "shared.cookies"
    with os.fdopen(os.open(jar, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        stream.write("# Netscape HTTP Cookie File\n")
        stream.write(f"127.0.0.1\tFALSE\t/\tFALSE\t0\t{settings.SESSION_COOKIE_NAME}\t{cookie}\n")
    runs = report["shared_cli"] = []

    def command(*args):
        return [str(root / "dtmap"), "minutes", *map(str, args)]

    def record(label, returncode, stdout, stderr, expected):
        runs.append({"label": label, "exit": returncode})
        check(label + " expected exit and private credentials", returncode == expected and cookie not in stdout and cookie not in stderr)
        return json.loads(stdout) if stdout else None

    def run(label, expected, *args):
        completed = subprocess.run(command(*args), capture_output=True, text=True, timeout=45)
        return record(label, completed.returncode, completed.stdout, completed.stderr, expected)

    def download(route, expected):
        response = signed_in.get(origin + route, headers={"Accept": "application/pdf", "Accept-Encoding": "identity"},
                                 timeout=15, allow_redirects=False)
        return response.status_code == 200 and response.headers["Content-Type"] == "application/pdf" and response.content == expected

    old = (root / "prepared/derivatives/pdf/minutes.pdf").read_bytes()
    revised = root / "prepared-revised-first"
    new = (revised / "derivatives/pdf/minutes.pdf").read_bytes()
    route = origin + minutes_route(session)
    form = signed_in.get(route, timeout=15, allow_redirects=False)
    token = PyQuery(form.content)('form[enctype="multipart/form-data"] input[name="csrfmiddlewaretoken"]').val()
    check("ordinary source form is available with CSRF", form.status_code == 200 and bool(token))
    fields = {"csrfmiddlewaretoken": token}
    headers = {"Origin": origin, "Referer": route, "Accept": "application/json"}
    initial = signed_in.post(route, data={**fields, "apply_to_sessions": str(peer.pk)}, headers=headers,
                             files={"file": ("minutes.pdf", old, "application/pdf")}, timeout=15, allow_redirects=False)
    check("ordinary fixture created one shared PDF", initial.status_code == 302)
    initial_link = session.presentations.get(document__type_id="minutes")
    doc = initial_link.document
    links = list(SessionPresentation.objects.filter(document=doc).order_by("pk").values_list("pk", "session_id", "rev"))
    check("initial PDF has exactly two approved associations in the same meeting and group",
          len(links) == 2 and {row[1] for row in links} == {session.pk, peer.pk}
          and all(row[2] == "00" for row in links) and doc.get_state_slug() == "active"
          and peer.group_id == session.group_id == doc.group_id and peer.meeting_id == session.meeting_id)
    old_name, new_name = f"{doc.name}-00.pdf", f"{doc.name}-01.pdf"
    current_route = f"/meeting/{session.meeting.number}/materials/{doc.name}"
    old_route, new_route = current_route + "-00.pdf", current_route + "-01.pdf"
    check("original PDF storage and current download match seed bytes",
          download(old_route, old) and download(current_route, old) and retrieve_bytes("minutes", old_name) == old)

    since = len(traffic)
    plan_result = run("shared upload plan", 0, "upload-plan", "--minutes-plan", revised / "minutes-plan.json",
                      "--publish-minutes-format", "pdf", "--output-dir", root / "shared-plan")
    plan = Path(plan_result["plan_json"])
    run("ordinary preflight refuses shared write", 2, "preflight", "--plan", plan, "--cookie-jar", jar,
        "--output-dir", root / "ordinary-refusal")
    pref = run("explicit shared preflight", 0, "preflight", "--plan", plan, "--cookie-jar", jar,
               "--output-dir", root / "shared-preflight", "--shared-revision")
    check("shared plan and preflight made GETs only", all(hit["method"] == "GET" for hit in traffic[since:]))

    def preview(label):
        result = run(label, 0, "guarded-preview", "--preflight", pref["preflight_json"], "--cookie-jar", jar,
                     "--output-dir", root / label, "--confirm-preview")
        path = Path(result["preview_json"])
        return path, json.loads(path.read_text())

    files = {"file": ("minutes.pdf", new, "application/pdf")}
    path, saved = preview("shared-v3-preview")
    effects = saved["shared_effects"]
    expected_links = [{"id": str(pk), "session_id": str(session_id), "owner_group_id": str(session.group_id),
                       "revision": rev} for pk, session_id, rev in links]
    check("v3 preview lists all links exactly and pins document, actor, three routes and PDF fingerprint",
          saved["review"]["operation"] == "shared_pdf_revision" and effects["document_id"] == str(doc.pk)
          and effects["actor_id"] == str(chair.pk) and effects["next_revision"] == "01"
          and effects["previous_download_route"] == old_route and effects["new_download_route"] == new_route
          and effects["current_download_route"] == current_route and effects["destination_absent"]
          and effects["previous_links"] == expected_links
          and effects["next_links"] == [{**item, "revision": "01"} for item in expected_links]
          and all(saved["review"]["normalized"][key] == value for key, value in fingerprint(new).items()))

    def upload_args(path):
        return ("guarded-upload", "--preview", path, "--cookie-jar", jar, "--confirm-upload", "--confirm-shared-revision")

    since = len(traffic)
    run("missing explicit shared confirmation", 2, *upload_args(path)[:-1])
    run("legacy upload rejects shared preflight", 2, "upload", "--preflight", pref["preflight_json"],
        "--cookie-jar", jar, "--confirm-upload")
    check("unconfirmed or legacy attempts reached no HTTP", len(traffic) == since)

    assignment = peer.official_timeslotassignment()
    assignment.timeslot = TimeSlotFactory(meeting=peer.meeting, time=assignment.timeslot.time + timedelta(hours=3))
    assignment.save(update_fields=["timeslot"])
    before = affected_state(root)
    run("slot drift since shared review", 2, *upload_args(path))
    check("changed peer schedule blocks before attempt or mutation",
          affected_state(root) == before and not (plan.parent / "minutes-upload-attempt.json").exists())
    SchedulingEvent.objects.create(session=peer, by=chair, status_id="canceled")
    denied = signed_in.post(route + "/shared-revision/preview", data=fields, headers=headers, files=files,
                            timeout=15, allow_redirects=False)
    check("another linked session is ineligible and native v3 preview refuses without effects",
          denied.status_code == 403 and denied.json() == {"schema_version": 3, "code": "forbidden"}
          and affected_state(root) == before)
    SchedulingEvent.objects.create(session=peer, by=chair, status_id="sched")

    path, fresh = preview("shared-v3-revised-preview")
    check("re-reviewed schedule digest changed while the association set stayed exact",
          effects["schedule_fingerprint"] != fresh["shared_effects"]["schedule_fingerprint"]
          and effects["previous_links"] == fresh["shared_effects"]["previous_links"])
    peer_route = origin + minutes_route(peer)
    peer_form = signed_in.get(peer_route, timeout=15, allow_redirects=False)
    peer_token = PyQuery(peer_form.content)('form[enctype="multipart/form-data"] input[name="csrfmiddlewaretoken"]').val()
    check("opposite linked session exposes its own authorized form", peer_form.status_code == 200 and bool(peer_token))
    peer_fields = {"csrfmiddlewaretoken": peer_token}
    peer_headers = {**headers, "Referer": peer_route}
    contender = signed_in.post(peer_route + "/shared-revision/preview", data=peer_fields, headers=peer_headers, files=files,
                              timeout=15, allow_redirects=False)
    check("independent opposite-session contender binds the same full association effects",
          contender.status_code == 200 and contender.json()["effects"] == fresh["shared_effects"])
    contender_headers = {**peer_headers, "Datatracker-Minutes-Preview": contender.json()["binding"]}

    loss.armed = True
    with subprocess.Popen(command(*upload_args(path)), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True) as pending:
        try:
            check("native v3 committed before simulated lost response", loss.committed.wait(timeout=20))
            marker = json.loads((plan.parent / "minutes-upload-attempt.json").read_text())
            check("uncertain attempt already durable", marker["state"] == "uncertain" and marker["post_may_have_occurred"])
            since = len(traffic)
            run("concurrent same-plan shared repeat", 2, *upload_args(path))
            check("one shared attempt reached the submit endpoint", len(traffic) == since)
        finally:
            loss.release.set()
        stdout, stderr = pending.communicate(timeout=45)
        uncertain = record("committed response loss", pending.returncode, stdout, stderr, 4)
    check("503 retained committed outcome as uncertain", uncertain["state"] == "uncertain" and loss.native_status == 200)
    loss.block_state = False
    committed = affected_state(root)
    stale = signed_in.post(peer_route + "/shared-revision", data=peer_fields, headers=contender_headers, files=files,
                           timeout=15, allow_redirects=False)
    check("independent stale native contender refused without partial effects",
          stale.status_code == 409 and stale.json() == {"schema_version": 3, "code": "state_changed"}
          and committed == affected_state(root))

    since = len(traffic)
    recovered = run("authenticated shared recovery", 0, "guarded-reconcile", "--plan", plan, "--cookie-jar", jar)
    check("recovery used GET only and verified both explicit revisions and current PDF",
          recovered["verified"] and recovered["attempt_json"] == uncertain["attempt_json"]
          and all(hit["method"] == "GET" for hit in traffic[since:])
          and {old_route, new_route, current_route} <= {hit["path"] for hit in traffic[since:]})
    doc.refresh_from_db()
    current = list(SessionPresentation.objects.filter(document=doc).order_by("pk").values_list("pk", "session_id", "rev"))
    event = NewRevisionDocEvent.objects.get(doc=doc, rev="01")
    check("canonical shared PDF revision advanced all and only existing links with one actual actor",
          doc.rev == "01" and doc.uploaded_filename == new_name and doc.get_state_slug() == "active"
          and doc.group_id == session.group_id and current == [(pk, sid, "01") for pk, sid, _ in links]
          and NewRevisionDocEvent.objects.filter(doc=doc).count() == 2 and event.by_id == chair.pk)
    check("native storage and both exact revision downloads preserve old and new PDF bytes",
          retrieve_bytes("minutes", old_name) == old and retrieve_bytes("minutes", new_name) == new
          and download(old_route, old) and download(new_route, new) and download(current_route, new))
    report["shared_revision"] = {"document": doc.pk, "links": [row[0] for row in current], "actor": event.by_id,
                                 "event": event.pk, "old": fingerprint(old), "new": fingerprint(new)}
    report["outcome"] = "shared-pdf-adapter-verified"
