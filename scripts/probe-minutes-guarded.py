"""Qualify the guarded mapper against a pinned disposable Django checkout."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading

from django.conf import settings
from django.urls import reverse
from ietf.doc.models import Document, NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.models import SessionPresentation
from ietf.utils.html import clean_html
from pyquery import PyQuery
import requests


def minutes_route(session):
    return reverse("ietf.meeting.views.upload_session_minutes", kwargs={
        "num": session.meeting.number, "session_id": session.pk,
    })


def fingerprint(content):
    return {"sha256": hashlib.sha256(content).hexdigest(), "bytes": len(content)}


class GuardedLoss:
    """Control independent HTTP clients' arrival and one post-commit response."""

    def __init__(self, application, session, submit_suffix="", state_suffix="/state"):
        self.application = application
        self.route = minutes_route(session)
        self.submit_route = self.route + submit_suffix
        self.state_route = self.route + state_suffix
        self.armed = False
        self.block_state = False
        self.committed = threading.Event()
        self.release = threading.Event()
        self.native_status = None
        self.hold_guarded = False
        self.arrived = threading.Event()
        self.resume = threading.Event()

    def __call__(self, environ, start_response):
        method, path = environ["REQUEST_METHOD"], environ["PATH_INFO"]
        if self.block_state and method == "GET" and path == self.state_route:
            start_response("503 Service Unavailable", [("Content-Length", "0")])
            return [b""]
        if method != "POST" or path != self.submit_route or not environ.get("HTTP_DATATRACKER_MINUTES_PREVIEW"):
            return self.application(environ, start_response)
        if self.hold_guarded:
            self.hold_guarded = False
            self.arrived.set()
            if not self.resume.wait(timeout=20):
                raise AssertionError("fixture did not release the waiting guarded submission")
        if not self.armed:
            return self.application(environ, start_response)
        self.armed = False
        context = {}

        def capture(status, headers, exc_info=None):
            context.update(status=status)
            return lambda data: None

        response = self.application(environ, capture)
        try:
            b"".join(response)
        finally:
            response.close()
        self.native_status = int(context["status"].split()[0])
        if self.native_status != 200:
            raise AssertionError("native guarded revision did not commit with HTTP 200")
        self.block_state = True
        self.committed.set()
        if not self.release.wait(timeout=20):
            raise AssertionError("fixture did not release the committed response")
        start_response("503 Service Unavailable", [("Content-Length", "0")])
        return [b""]


def affected_state(root):
    """Independent DB and material snapshot for pre-mutation refusal checks."""
    return {
        "documents": list(Document.objects.order_by("pk").values_list("id", "name", "rev", "uploaded_filename")),
        "associations": list(SessionPresentation.objects.order_by("pk").values_list("id", "session_id", "document_id", "rev")),
        "events": list(NewRevisionDocEvent.objects.order_by("pk").values_list("id", "doc_id", "by_id", "rev")),
        "materials": {str(path.relative_to(root)): fingerprint(path.read_bytes())
                      for path in (root / "materials").rglob("*") if path.is_file()},
    }


def qualify(report, check, traffic, signed_in, fixture_client, chair, first, second, loss):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    cookie = fixture_client.cookies[settings.SESSION_COOKIE_NAME].value
    jar = root / "guarded.cookies"
    with os.fdopen(os.open(jar, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        stream.write("# Netscape HTTP Cookie File\n")
        stream.write(f"127.0.0.1\tFALSE\t/\tFALSE\t0\t{settings.SESSION_COOKIE_NAME}\t{cookie}\n")
    runs = report["guarded_cli"] = []

    def command(*args):
        return [str(root / "dtmap"), "minutes", *map(str, args)]

    def record(label, completed, expect):
        runs.append({"label": label, "exit": completed.returncode})
        if completed.returncode != expect:
            # Keep raw process output and credentials out of these reports.
            raise AssertionError(f"{label}: expected mapper exit {expect}, got {completed.returncode}")
        check(label + " CLI output does not contain the fixture login",
              cookie not in completed.stdout and cookie not in completed.stderr)
        return json.loads(completed.stdout) if completed.stdout else None

    def run(label, expect, *args):
        completed = subprocess.run(command(*args), capture_output=True, text=True, timeout=40)
        return record(label, completed, expect)

    def prepare(label, prepared, format_name):
        since = len(traffic)
        result = run(label + " plan", 0, "upload-plan", "--minutes-plan", prepared / "minutes-plan.json",
                     "--publish-minutes-format", format_name, "--output-dir", root / label)
        plan = Path(result["plan_json"])
        preflight = run(label + " preflight", 0, "preflight", "--plan", plan, "--cookie-jar", jar,
                        "--output-dir", root / (label + "-preflight"))
        check(label + " planning and authenticated preflight used GET only",
              len(traffic) > since and all(hit["method"] == "GET" for hit in traffic[since:]))
        return plan, Path(preflight["preflight_json"])

    def preview(label, fixture, preflight):
        before = affected_state(root)
        since = len(traffic)
        result = run(label + " explicit preview", 0, "guarded-preview", "--preflight", preflight,
                     "--cookie-jar", jar, "--output-dir", root / (label + "-preview"), "--confirm-preview")
        path = Path(result["preview_json"])
        saved = path.read_text()
        review = json.loads(saved)["review"]
        check(label + " native preview sends one POST and leaves state unchanged",
              [hit["path"] for hit in traffic[since:] if hit["method"] == "POST"] == [minutes_route(fixture) + "/preview"]
              and affected_state(root) == before)
        check(label + " review retains fingerprints, not a binding or login",
              len(review["source"]["sha256"]) == len(review["normalized"]["sha256"]) == 64
              and '"binding"' not in saved and '"expires_at"' not in saved and cookie not in saved)
        return path, review

    def upload_args(preview_path):
        return "guarded-upload", "--preview", preview_path, "--cookie-jar", jar, "--confirm-upload"

    def assert_verified(label, fixture, receipt, review, raw, expected_http, previous=None):
        journal_text = Path(receipt["attempt_json"]).read_text()
        journal = json.loads(journal_text)
        observed = journal["verified_state"]
        link = fixture.presentations.get(document__type_id="minutes")
        doc = link.document
        revision = "00" if previous is None else "01"
        event = NewRevisionDocEvent.objects.get(doc=doc, rev=revision)
        output = review["normalized"]
        filename = f"{doc.name}-{revision}{output['extension']}"
        route = f"/meeting/{fixture.meeting.number}/materials/{filename}"
        expected = clean_html(raw.decode("utf-8")).encode("utf-8")
        download = signed_in.get(origin + route, headers={"Accept": "text/html", "Accept-Encoding": "identity"},
                                 timeout=15, allow_redirects=False)
        check(label + " exact source and separate native normalized representation",
              all(review["source"][key] == value for key, value in fingerprint(raw).items())
              and all(output[key] == value for key, value in fingerprint(expected).items())
              and expected != raw)
        check(label + " native download and storage match the independently normalized bytes",
              download.status_code == 200 and download.headers["Content-Type"] == output["media_type"]
              and download.content == retrieve_bytes("minutes", filename) == expected)
        check(label + " canonical identity, active revision, actual actor, event and sole link",
              receipt["verified"] and journal["state"] == "verified" and journal["http_status"] == expected_http
              and doc.get_state_slug() == "active" and doc.rev == link.rev == revision
              and doc.uploaded_filename == filename and doc.group_id == fixture.group_id
              and observed["document"]["download_route"] == route
              and observed["document"]["id"] == str(doc.pk) and observed["document"]["name"] == doc.name
              and observed["document"]["revision"] == revision and observed["document"]["output"] == output
              and observed["document"]["revision_event_id"] == str(event.pk)
              and observed["actor_id"] == observed["document"]["revision_actor_id"] == str(event.by_id) == str(chair.pk)
              and list(SessionPresentation.objects.filter(document=doc).values_list("pk", "session_id")) == [(link.pk, fixture.pk)]
              and [item["id"] for item in observed["links"]] == [str(link.pk)])
        check(label + " attempt journal retains no binding or fixture credential",
              '"binding"' not in journal_text and cookie not in journal_text)
        if previous:
            old_url = origin + previous["route"]
            old = signed_in.get(old_url, headers={"Accept": "text/html", "Accept-Encoding": "identity"},
                                timeout=15, allow_redirects=False)
            check(label + " old revision and canonical linkage preserved",
                  (doc.pk, link.pk) == (previous["document"], previous["link"])
                  and old.status_code == 200 and fingerprint(old.content) == previous["fingerprint"]
                  and old.content == retrieve_bytes("minutes", previous["filename"]))
        observation = {"document": doc.pk, "link": link.pk, "actor": event.by_id, "event": event.pk,
                       "route": route, "filename": filename, "fingerprint": fingerprint(download.content)}
        report[label] = observation
        return observation

    def native_stale_preview(fixture, raw, filename):
        route = origin + minutes_route(fixture)
        page = signed_in.get(route, timeout=15, allow_redirects=False)
        forms = PyQuery(page.content)('form[enctype="multipart/form-data"]').filter(
            lambda _, element: bool(PyQuery(element)('input[type="file"][name="file"]')))
        token = forms('input[name="csrfmiddlewaretoken"]').val()
        check("native fixture reads one authorized CSRF-protected upload form",
              page.status_code == 200 and len(forms) == 1 and bool(token))
        form = {"csrfmiddlewaretoken": token}
        files = {"file": (filename, raw, "text/html")}
        headers = {"Origin": origin, "Referer": route, "Accept": "application/json"}
        response = signed_in.post(route + "/preview", data=form, files=files, headers=headers,
                                  timeout=15, allow_redirects=False)
        check("native stale fixture began with an accepted fresh preview",
              response.status_code == 200 and response.json().get("code") == "preview_ready")
        headers["Datatracker-Minutes-Preview"] = response.json()["binding"]
        return route, form, files, headers

    for ext, fixture in (("html", first), ("htm", second)):
        prepared = root / ("prepared" if ext == "html" else "prepared-guarded-htm-original")
        plan, preflight = prepare(ext + "-initial", prepared, ext)
        raw = (prepared / "derivatives/html/minutes.html").read_bytes()
        preview_path, initial_review = preview(ext + "-initial", fixture, preflight)
        if ext == "html":
            since = len(traffic)
            run("guarded missing confirmation", 2, *upload_args(preview_path)[:-1])
            artifact = prepared / "derivatives/html/minutes.html"
            artifact.write_bytes(raw + b"\n<!-- changed fixture -->\n")
            try:
                run("guarded stale local input", 2, *upload_args(preview_path))
            finally:
                artifact.write_bytes(raw)
            check("missing confirmation and stale source fail before request and attempt",
                  since == len(traffic) and not (plan.parent / "minutes-upload-attempt.json").exists())
        initial = run(ext + " initial upload", 0, *upload_args(preview_path))
        previous = assert_verified(ext + "_initial", fixture, initial, initial_review, raw, 201)

        revised = root / f"prepared-guarded-{ext}-revised"
        raw = (revised / "derivatives/html/minutes.html").read_bytes()
        plan, preflight = prepare(ext + "-revision", revised, ext)
        preview_path, revised_review = preview(ext + "-revision", fixture, preflight)
        if ext == "html":
            stale = native_stale_preview(fixture, raw, "minutes.html")
            receipt = run("html same-format revision", 0, *upload_args(preview_path))
            assert_verified("html_revision", fixture, receipt, revised_review, raw, 200, previous)
            before = affected_state(root)
            route, form, files, headers = stale
            response = signed_in.post(route, data=form, files=files, headers=headers, timeout=15, allow_redirects=False)
            check("stale native binding refused without partial documents, links, history or files",
                  response.status_code == 409 and response.json().get("code") == "state_changed"
                  and affected_state(root) == before)
            continue

        loss.armed = True
        with subprocess.Popen(command(*upload_args(preview_path)), stdout=subprocess.PIPE,
                              stderr=subprocess.PIPE, text=True) as pending:
            try:
                check("native guarded revision committed while original CLI waits for its response",
                      loss.committed.wait(timeout=20))
                marker = json.loads((plan.parent / "minutes-upload-attempt.json").read_text())
                check("guarded intent journal was already durable when native revision committed",
                      marker["state"] == "uncertain" and marker["post_may_have_occurred"])
                since = len(traffic)
                run("concurrent duplicate guarded upload", 2, *upload_args(preview_path))
                check("same-plan concurrent duplicate sent no request", len(traffic) == since)
            finally:
                loss.release.set()
            stdout, stderr = pending.communicate(timeout=40)
            lost = record("guarded committed response loss", subprocess.CompletedProcess(
                pending.args, pending.returncode, stdout, stderr), 4)
        check("503 left a durable uncertain attempt after native HTTP 200",
              lost["state"] == "uncertain" and loss.native_status == 200)
        loss.block_state = False
        since = len(traffic)
        recovered = run("guarded authenticated reconciliation", 0, "guarded-reconcile", "--plan", plan,
                        "--cookie-jar", jar)
        check("guarded reconciliation uses only authenticated GET requests",
              len(traffic) > since and all(hit["method"] == "GET" for hit in traffic[since:])
              and recovered["attempt_json"] == lost["attempt_json"])
        assert_verified("htm_revision", fixture, recovered, revised_review, raw, 503, previous)

    # Start a guarded request while its binding is current and hold it before
    # entering the app. The normal browser form changes the target before the
    # guarded request executes, so it must refuse that now-stale binding.
    route, form, files, headers = native_stale_preview(second, raw, "minutes.htm")
    observed = {}
    loss.hold_guarded = True

    def send_waiting_guarded():
        with requests.Session() as independent:
            independent.trust_env = False
            independent.cookies.update(signed_in.cookies)
            try:
                response = independent.post(route, data=form, files=files, headers=headers,
                                            timeout=30, allow_redirects=False)
                observed.update(status=response.status_code, code=response.json().get("code"))
            except (requests.RequestException, ValueError):
                observed["failed"] = True

    pending = threading.Thread(target=send_waiting_guarded)
    pending.start()
    try:
        check("guarded request reached fixture before concurrent ordinary writer", loss.arrived.wait(timeout=10))
        ordinary = signed_in.post(route, data=form, files=files,
                                  headers={"Origin": origin, "Referer": route},
                                  timeout=15, allow_redirects=False)
        ordinary_link = second.presentations.get(document__type_id="minutes")
        check("ordinary native form still advances the same document and association",
              ordinary.status_code == 302 and ordinary_link.document_id == report["htm_revision"]["document"]
              and ordinary_link.pk == report["htm_revision"]["link"] and ordinary_link.rev == "02")
        ordinary_state = affected_state(root)
    finally:
        loss.resume.set()
        pending.join(timeout=35)
    check("ordinary form wins and the resumed guarded writer refuses without partial effects",
          not pending.is_alive() and observed == {"status": 409, "code": "state_changed"}
          and affected_state(root) == ordinary_state)

    submits = [hit for hit in traffic if hit["method"] == "POST" and not hit["path"].endswith("/preview")]
    check("four guarded writes, one ordinary write and two stale refusals, with no extra submit",
          sorted(hit["status"] for hit in submits) == [200, 201, 201, 302, 409, 409, 503])
    report["outcome"] = "guarded-adapter-verified"
