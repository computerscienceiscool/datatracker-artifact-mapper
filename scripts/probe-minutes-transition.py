"""Qualify the explicit standalone TXT-to-PDF change on native Datatracker."""
import json
import os
from pathlib import Path
import subprocess

from django.conf import settings
from ietf.doc.models import NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.models import SessionPresentation
from pyquery import PyQuery

from guarded_probe import affected_state, fingerprint, minutes_route


def qualify(report, check, traffic, signed_in, fixture_client, chair, session, loss):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    cookie = fixture_client.cookies[settings.SESSION_COOKIE_NAME].value
    with os.fdopen(os.open(root / "transition.cookies", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        stream.write("# Netscape HTTP Cookie File\n")
        stream.write(f"127.0.0.1\tFALSE\t/\tFALSE\t0\t{settings.SESSION_COOKIE_NAME}\t{cookie}\n")
    jar = root / "transition.cookies"
    runs = report["transition_cli"] = []

    def command(*args):
        return [str(root / "dtmap"), "minutes", *map(str, args)]

    def record(label, returncode, stdout, stderr, expected):
        runs.append({"label": label, "exit": returncode})
        check(label + " exit and no fixture credentials in output",
              returncode == expected and cookie not in stdout and cookie not in stderr)
        return json.loads(stdout) if stdout else None

    def run(label, expected, *args):
        completed = subprocess.run(command(*args), capture_output=True, text=True, timeout=40)
        return record(label, completed.returncode, completed.stdout, completed.stderr, expected)

    def download(route, media, content):
        response = signed_in.get(origin + route, headers={"Accept": media, "Accept-Encoding": "identity"},
                                 timeout=15, allow_redirects=False)
        return response.status_code == 200 and response.headers["Content-Type"].split(";")[0] == media and response.content == content

    txt = root / "prepared-transition-txt"
    old = (txt / "derivatives/text/minutes.txt").read_bytes()
    new = (root / "prepared/derivatives/pdf/minutes.pdf").read_bytes()
    initial_plan = run("plan initial TXT", 0, "upload-plan", "--minutes-plan", txt / "minutes-plan.json",
                       "--publish-minutes-format", "text", "--output-dir", root / "txt-plan")
    initial_checks = run("preflight initial TXT", 0, "preflight", "--plan", initial_plan["plan_json"],
                         "--cookie-jar", jar, "--output-dir", root / "txt-preflight")
    run("create initial TXT through established upload", 0, "upload", "--preflight", initial_checks["preflight_json"],
        "--cookie-jar", jar, "--confirm-upload")
    initial_link = session.presentations.get(document__type_id="minutes")
    document = initial_link.document
    old_filename = f"{document.name}-00.txt"
    new_filename = f"{document.name}-01.pdf"
    old_route = f"/meeting/{session.meeting.number}/materials/{old_filename}"
    new_route = f"/meeting/{session.meeting.number}/materials/{new_filename}"
    current_route = f"/meeting/{session.meeting.number}/materials/{document.name}"
    check("initial canonical TXT is active, current URL serves TXT, and BlobDB bytes match",
          document.rev == initial_link.rev == "00" and document.get_state_slug() == "active"
          and download(old_route, "text/plain", old) and download(current_route, "text/plain", old)
          and old == retrieve_bytes("minutes", old_filename))

    since = len(traffic)
    result = run("plan PDF change", 0, "upload-plan", "--minutes-plan", root / "prepared/minutes-plan.json",
                 "--publish-minutes-format", "pdf", "--output-dir", root / "transition-plan")
    plan = Path(result["plan_json"])
    run("default preflight refuses format switch", 2, "preflight", "--plan", plan, "--cookie-jar", jar,
        "--output-dir", root / "default-refusal")
    preflight = run("explicit TXT-to-PDF preflight", 0, "preflight", "--plan", plan, "--cookie-jar", jar,
                    "--output-dir", root / "transition-preflight", "--format-transition", "txt-to-pdf")
    check("planning and preflight stayed read-only", all(hit["method"] == "GET" for hit in traffic[since:]))
    before = affected_state(root)
    preview_start = len(traffic)
    preview = run("native v2 preview", 0, "guarded-preview", "--preflight", preflight["preflight_json"],
                  "--cookie-jar", jar, "--output-dir", root / "transition-preview", "--confirm-preview")
    preview_path = Path(preview["preview_json"])
    reviewed = json.loads(preview_path.read_text())
    effects = reviewed["effects"]
    check("v2 client saved exact canonical owner, old/new/current routes and unchanged PDF fingerprint",
          reviewed["review"]["operation"] == "txt_to_pdf" and effects["document_id"] == str(document.pk)
          and effects["link_id"] == str(initial_link.pk) and effects["actor_id"] == str(chair.pk)
          and effects["previous_download_route"] == old_route and effects["new_download_route"] == new_route
          and effects["current_download_route"] == current_route and effects["next_revision"] == "01"
          and effects["destination_absent"] and effects["session_status"] == "sched"
          and all(reviewed["review"]["normalized"][key] == value for key, value in fingerprint(new).items()))
    check("native preview made one v2 transfer and no durable changes",
          [hit["path"] for hit in traffic[preview_start:] if hit["method"] == "POST"] == [minutes_route(session) + "/transition/preview"]
          and before == affected_state(root))

    args = ("guarded-upload", "--preview", preview_path, "--cookie-jar", jar, "--confirm-upload", "--confirm-format-transition")
    since = len(traffic)
    run("missing transition confirmation", 2, *args[:-1])
    run("ordinary adapter refuses transition preflight", 2, "upload", "--preflight", preflight["preflight_json"],
        "--cookie-jar", jar, "--confirm-upload")
    check("both unconfirmed or wrong adapter attempts used no HTTP", since == len(traffic))

    route = origin + minutes_route(session)
    form = signed_in.get(route, timeout=15, allow_redirects=False)
    token = PyQuery(form.content)('form[enctype="multipart/form-data"] input[name="csrfmiddlewaretoken"]').val()
    check("separate fictional contender received CSRF form", form.status_code == 200 and bool(token))
    files = {"file": ("minutes.pdf", new, "application/pdf")}
    fields = {"csrfmiddlewaretoken": token}
    headers = {"Origin": origin, "Referer": route, "Accept": "application/json"}
    contender = signed_in.post(route + "/transition/preview", files=files, data=fields, headers=headers,
                               timeout=15, allow_redirects=False)
    check("separate v2 binding begins from the same reviewed state",
          contender.status_code == 200 and contender.json()["effects"] == effects)
    headers["Datatracker-Minutes-Preview"] = contender.json()["binding"]

    loss.armed = True
    with subprocess.Popen(command(*args), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True) as pending:
        try:
            check("native transition committed before 503 substitution", loss.committed.wait(timeout=20))
            marker = json.loads((plan.parent / "minutes-upload-attempt.json").read_text())
            check("durable attempt was already uncertain at native commit", marker["state"] == "uncertain"
                  and marker["post_may_have_occurred"])
            since = len(traffic)
            run("same-plan concurrent transition", 2, *args)
            check("same-plan repeat issued no additional HTTP", since == len(traffic))
        finally:
            loss.release.set()
        stdout, stderr = pending.communicate(timeout=40)
        uncertain = record("committed response loss", pending.returncode, stdout, stderr, 4)
    check("wire 503 retained the same uncertain attempt", uncertain["state"] == "uncertain" and loss.native_status == 200)

    loss.block_state = False
    snapshot = affected_state(root)
    refusal = signed_in.post(route + "/transition", files=files, data=fields, headers=headers,
                             timeout=15, allow_redirects=False)
    check("independent stale native binding left document, links, storage and events unchanged",
          refusal.status_code == 409 and refusal.json() == {"schema_version": 2, "code": "state_changed"}
          and snapshot == affected_state(root))
    since = len(traffic)
    recovered = run("authenticated GET reconciliation", 0, "guarded-reconcile", "--plan", plan, "--cookie-jar", jar)
    check("native recovery verified exact old TXT, revisioned PDF, and current PDF via GET only",
          recovered["verified"] and recovered["attempt_json"] == uncertain["attempt_json"]
          and len(traffic) > since and all(hit["method"] == "GET" for hit in traffic[since:])
          and {old_route, new_route, current_route} <= {hit["path"] for hit in traffic[since:]})
    link = session.presentations.get(document__type_id="minutes")
    latest = link.document
    event = NewRevisionDocEvent.objects.get(doc=latest, rev="01")
    check("same active canonical Document, owner and sole link at 01, with actual actor",
          (latest.pk, latest.name, latest.group_id, link.pk) == (document.pk, document.name, document.group_id, initial_link.pk)
          and latest.rev == link.rev == "01" and latest.uploaded_filename == new_filename
          and latest.get_state_slug() == "active" and event.by_id == chair.pk
          and list(SessionPresentation.objects.filter(document=latest).values_list("pk", "session_id")) == [(link.pk, session.pk)])
    check("storage and downloads retain exact old TXT and new/current PDF",
          old == retrieve_bytes("minutes", old_filename) and new == retrieve_bytes("minutes", new_filename)
          and download(old_route, "text/plain", old) and download(new_route, "application/pdf", new)
          and download(current_route, "application/pdf", new))
    report["transition"] = {"document": latest.pk, "link": link.pk, "actor": event.by_id, "event": event.pk,
                            "old": fingerprint(old), "new": fingerprint(new), "http_status_after_commit": 503}
    report["outcome"] = "transition-adapter-verified"
