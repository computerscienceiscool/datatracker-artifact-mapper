"""Exercise the compiled PDF adapter against the actual disposable Django app."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading

from django.conf import settings
from django.urls import reverse
from ietf.doc.models import NewRevisionDocEvent
from ietf.meeting.models import SessionPresentation


class LostResponse:
    """Hold one committed native POST, then replace its redirect with HTTP 503."""

    def __init__(self, application, session, traffic):
        self.application = application
        self.traffic = traffic
        self.route = reverse("ietf.meeting.views.upload_session_minutes", kwargs={
            "num": session.meeting.number, "session_id": session.pk,
        })
        self.committed = threading.Event()
        self.release = threading.Event()
        self.native_status = None
        self.armed = False

    def __call__(self, environ, start_response):
        if not self.armed or environ["REQUEST_METHOD"] != "POST" or environ["PATH_INFO"] != self.route:
            return self.application(environ, start_response)
        saved = {}

        def capture(status, headers, exc_info=None):
            saved["status"] = status
            return lambda data: None

        output = self.application(environ, capture)
        try:
            b"".join(output)
        finally:
            output.close()
        self.native_status = saved["status"]
        if not self.native_status.startswith("302 "):
            raise AssertionError("native application did not commit and redirect")
        self.traffic[-1]["native_status"] = 302
        self.committed.set()
        if not self.release.wait(timeout=20):
            raise AssertionError("test did not release the committed response")
        start_response("503 Service Unavailable", [("Content-Length", "0")])
        return [b""]


def qualify(report, check, traffic, public, fixture_client, chair, session, second_session, loss, text_session):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    jar = root / "fictional.cookies"
    with os.fdopen(os.open(jar, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        value = fixture_client.cookies[settings.SESSION_COOKIE_NAME].value
        stream.write(f"# Netscape HTTP Cookie File\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t{value}\n")
    runs = report["cli"] = []

    def command(*args):
        return [str(root / "dtmap"), "minutes", *map(str, args)]

    def result(label, completed, code):
        runs.append({"label": label, "exit": completed.returncode})
        if completed.returncode != code:
            raise AssertionError(f"{label}: expected exit {code}, observed {completed.returncode}: {completed.stderr.strip()}")
        return json.loads(completed.stdout) if completed.stdout else None

    def run(label, code, *args):
        return result(label, subprocess.run(
            command(*args), capture_output=True, text=True, timeout=35
        ), code)

    def posts():
        return sum(item["method"] == "POST" for item in traffic)

    def plan(label, prepared, format_name="pdf"):
        start = len(traffic)
        response = run(label + " upload-plan", 0, "upload-plan", "--minutes-plan",
                       prepared / "minutes-plan.json", "--publish-minutes-format",
                       format_name, "--output-dir", root / label)
        check(label + " plan used GET only", len(traffic) > start
              and all(item["method"] == "GET" for item in traffic[start:]))
        file = Path(response["plan_json"])
        return file, json.loads(file.read_text())

    def preflight(label, file, code=0):
        start = len(traffic)
        response = run(label + " preflight", code, "preflight", "--plan", file,
                       "--cookie-jar", jar, "--output-dir", root / (label + "-checks"))
        check(label + " preflight made no POST", all(item["method"] == "GET" for item in traffic[start:]))
        if response is not None:
            return Path(response["preflight_json"])

    def upload_args(preflight_file):
        return ("upload", "--preflight", preflight_file, "--cookie-jar", jar, "--confirm-upload")

    def verified(label, fixture, receipt, payload, expected_status, format_name="pdf", previous=None):
        record = json.loads(Path(receipt["attempt_json"]).read_text())
        observed = record["verified_outcome"]
        link = fixture.presentations.get(document__type_id="minutes")
        doc = link.document
        revision = "00" if previous is None else "01"
        event = NewRevisionDocEvent.objects.get(doc=doc, rev=revision)
        extension, mime = ("pdf", "application/pdf") if format_name == "pdf" else ("txt", "text/plain")
        filename = f"{doc.name}-{revision}.{extension}"
        download = f"/meeting/{fixture.meeting.number}/materials/{filename}"
        download_response = public.get(origin + download, timeout=15, allow_redirects=False)
        check(label + " identity, active revision and actual actor match database",
              record["before"]["publish_minutes_format"] == format_name
              and record["state"] == "verified" and record["http_status"] == expected_status
              and observed["active_state_verified"] and observed["current_minutes"]["id"] == doc.pk
              and observed["current_minutes"]["name"] == doc.name
              and observed["current_minutes"]["document_url"] == doc.get_absolute_url()
              and doc.get_state_slug() == "active" and doc.rev == link.rev == revision
              and doc.uploaded_filename == filename and observed["revision_event"]["id"] == event.pk
              and event.by_id == chair.pk == record["actor"]["person_id"])
        check(label + " exact sole session link and anonymous download verified",
              list(SessionPresentation.objects.filter(document=doc).values_list("session_id", flat=True)) == [fixture.pk]
              and [row["id"] for row in observed["current_minutes"]["linked_sessions"]] == [link.pk]
              and download_response.status_code == 200
              and download_response.headers["Content-Type"].split(";")[0] == mime
              and download_response.content == payload)
        sha = hashlib.sha256(payload).hexdigest()
        check(label + " selected and observed artifact hashes match",
              record["before"]["input"]["artifact"]["sha256"] == sha
              and observed["current_minutes"]["sha256"] == sha)
        report[label] = {"id": doc.pk, "name": doc.name, "revision": doc.rev,
                         "session_id": fixture.pk, "association_id": link.pk,
                         "actor_person_id": event.by_id, "event_id": event.pk,
                         "sha256": sha, "bytes": len(payload), "download_status": 200,
                         "http_status": expected_status}
        if previous is not None:
            old_url = f"{origin}/meeting/{fixture.meeting.number}/materials/{doc.name}-00.{extension}"
            old = public.get(old_url, timeout=15, allow_redirects=False)
            check(label + " original identity, link, and exact file bytes are preserved",
                  report[previous]["id"] == doc.pk and report[previous]["name"] == doc.name
                  and report[previous]["association_id"] == link.pk
                  and old.status_code == 200 and hashlib.sha256(old.content).hexdigest() == report[previous]["sha256"]
                  and observed["old_file_verified"])
        for output in ("attempt_json", "receipt_json", "receipt_markdown"):
            check(label + " receipt has no fixture cookie", value.encode() not in Path(receipt[output]).read_bytes())

    first = root / "prepared"
    second = root / "prepared-lost"
    first_plan, first_data = plan("initial", first)
    check("initial plan binds PDF and expects creation at 00",
          first_data["publish_minutes_format"] == "pdf" and first_data["current_minutes"] is None
          and first_data["proposed_action"] == "create" and first_data["expected_next_revision"] == "00")
    first_before = first_plan.read_bytes()
    first_pref = preflight("initial", first_plan)
    check("preflight binds upload plan hash and exact actor",
          (pre := json.loads(first_pref.read_text()))["plan"]["sha256"] == hashlib.sha256(first_before).hexdigest()
          and pre["actor"]["person_id"] == chair.pk)
    run("missing confirmation", 2, *upload_args(first_pref)[:-1])
    file = first / "derivatives/pdf/minutes.pdf"
    original = file.read_bytes()
    file.write_bytes(original + b"\n% changed fixture")
    try:
        run("changed prepared PDF", 2, *upload_args(first_pref))
    finally:
        file.write_bytes(original)
    check("confirmation and stale PDF guards refused before POST or attempt",
          posts() == 0 and not (first_plan.parent / "minutes-upload-attempt.json").exists())
    initial = run("initial confirmed PDF creation", 0, *upload_args(first_pref))
    verified("initial", session, initial, original, 302)
    check("initial plan remains byte-identical", first_plan.read_bytes() == first_before)

    first_revision = root / "prepared-revised-first"
    revised_plan, revised_data = plan("revise", first_revision)
    check("same-format PDF plan binds existing identity at 00 and expects revision 01",
          revised_data["proposed_action"] == "revise" and revised_data["expected_next_revision"] == "01"
          and revised_data["current_minutes"]["id"] == report["initial"]["id"])
    revised_pref = preflight("revise", revised_plan)
    revised = run("confirmed PDF revision", 0, *upload_args(revised_pref))
    verified("revised", session, revised, (first_revision / "derivatives/pdf/minutes.pdf").read_bytes(),
             302, previous="initial")

    second_initial_plan, _ = plan("second-initial", second)
    second_initial = run("second PDF creation", 0, *upload_args(preflight("second-initial", second_initial_plan)))
    verified("second_initial", second_session, second_initial,
             (second / "derivatives/pdf/minutes.pdf").read_bytes(), 302)
    second_revision = root / "prepared-revised-lost"
    pending_plan, _ = plan("lost", second_revision)
    alternate_plan, _ = plan("stale-revision", second_revision)
    pending_pref = preflight("lost", pending_plan)
    alternate_pref = preflight("stale-revision", alternate_plan)
    loss.armed = True
    with subprocess.Popen(command(*upload_args(pending_pref)), stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, text=True) as pending:
        try:
            check("native application committed while the confirmation process waited for its response",
                  loss.committed.wait(timeout=15))
            marker = json.loads((pending_plan.parent / "minutes-upload-attempt.json").read_text())
            check("uncertain attempt was durable before the response",
                  marker["state"] == "uncertain" and marker["post_may_have_occurred"]
                  and marker["before"]["publish_minutes_format"] == "pdf")
            run("concurrent repeat", 2, *upload_args(pending_pref))
            check("concurrent repeat made no second POST", posts() == 4)
        finally:
            loss.release.set()
        stdout, stderr = pending.communicate(timeout=35)
        uncertain = result("lost committed response", subprocess.CompletedProcess(
            pending.args, pending.returncode, stdout, stderr
        ), 4)
    check("committed response failure remains uncertain", uncertain["state"] == "uncertain"
          and loss.native_status.startswith("302 "))
    run("repeat after uncertain response", 2, *upload_args(pending_pref))
    run("stale revision plan after another intent committed", 2, *upload_args(alternate_pref))
    check("stale revision stopped before arming another attempt", posts() == 4
          and not (alternate_plan.parent / "minutes-upload-attempt.json").exists())
    start = len(traffic)
    recovered = run("reconcile committed PDF", 0, "reconcile", "--plan", pending_plan)
    check("reconciliation used GET only", len(traffic) > start
          and all(item["method"] == "GET" for item in traffic[start:]))
    verified("recovered", second_session, recovered,
             (second_revision / "derivatives/pdf/minutes.pdf").read_bytes(), 503,
             previous="second_initial")
    if text_session is not None:
        for variant, previous in (("original", None), ("revised", "text_original")):
            prepared = root / ("prepared-text-" + variant)
            label = "text_" + variant
            text_plan, _ = plan(label, prepared, format_name="text")
            text_receipt = run(label + " confirmed upload", 0, *upload_args(preflight(label, text_plan)))
            verified(label, text_session, text_receipt, (prepared / "derivatives/text/minutes.txt").read_bytes(),
                     302, format_name="text", previous=previous)
        check("exactly four PDF and two TXT native POSTs", posts() == 6)
    else:
        check("exactly four native PDF POSTs across two disposable sessions", posts() == 4)
    report["outcome"] = "adapter-verified"
