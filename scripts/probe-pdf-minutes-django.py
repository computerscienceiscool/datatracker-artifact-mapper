"""Send one PDF through the native form in the private TODO 022 runtime."""
import datetime
import hashlib
import json
import os
from pathlib import Path
from socketserver import ThreadingMixIn
import threading
from urllib.parse import urljoin
from wsgiref.simple_server import WSGIRequestHandler, WSGIServer, make_server

import django
from pyquery import PyQuery
import requests

assert os.environ.get("DTMAP_PDF_MINUTES_PROOF") == "1"
assert os.environ.get("DJANGO_SETTINGS_MODULE") == "settings_pdf_minutes"
django.setup()

from django.conf import settings
from django.core.management import call_command
from django.core.wsgi import get_wsgi_application
from django.db import connection
from django.test import Client
from django.test.utils import setup_databases, teardown_databases
from django.urls import reverse
from ietf.doc.models import Document, NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.group.factories import GroupFactory, RoleFactory
from ietf.meeting.factories import SessionFactory, TimeSlotFactory
from ietf.meeting.models import SessionPresentation
from ietf.person.factories import PersonFactory
from ietf.utils.test_data import make_immutable_base_data
from ietf.utils.timezone import date_today


ROOT = Path("/proof")
ORIGIN = "http://127.0.0.1:18746"
CHECKS = []
TRAFFIC = []


def check(label, condition):
    if not condition:
        raise AssertionError(label)
    CHECKS.append(label)


def digest(content):
    return hashlib.sha256(content).hexdigest()


def objects(response):
    check("native API returned HTTP 200", response.status_code == 200)
    return response.json()["objects"]


def upload_state():
    return {
        "documents": list(Document.objects.order_by("pk").values_list("pk", flat=True)),
        "associations": list(SessionPresentation.objects.order_by("pk").values_list("pk", flat=True)),
        "revision_events": list(NewRevisionDocEvent.objects.order_by("pk").values_list("pk", flat=True)),
        "materials": sorted(str(path.relative_to(ROOT)) for path in (ROOT / "materials").rglob("*") if path.is_file()),
    }


class QuietHandler(WSGIRequestHandler):
    def log_message(self, *args):
        pass


class ConcurrentFixtureServer(ThreadingMixIn, WSGIServer):
    pass


def observe(application):
    def wrapper(environ, start_response):
        item = {"method": environ["REQUEST_METHOD"], "path": environ["PATH_INFO"]}
        TRAFFIC.append(item)

        def capture(status, headers, exc_info=None):
            item["status"] = int(status.split()[0])
            return start_response(status, headers, exc_info)

        return application(environ, capture)

    return wrapper


def probe(report, public, signed_in, session, chair, target, payload):
    path = reverse("ietf.meeting.views.upload_session_minutes", kwargs={
        "num": session.meeting.number, "session_id": session.pk,
    })
    check("prepared target matches the fictional session and origin", target == {
        "base_url": ORIGIN, "group": session.group.acronym,
        "meeting": session.meeting.number, "session": str(session.pk),
    })
    session_rows = objects(public.get(ORIGIN + "/api/v1/meeting/session/",
                                      params={"id": session.pk, "limit": 2}, timeout=15))
    meeting_path = f"/api/v1/meeting/meeting/{session.meeting_id}/"
    group_path = f"/api/v1/group/group/{session.group_id}/"
    check("public session API confirms exact session and target references",
          len(session_rows) == 1 and str(session_rows[0]["id"]) == str(session.pk)
          and session_rows[0]["meeting"] == meeting_path and session_rows[0]["group"] == group_path)
    meeting_response = public.get(ORIGIN + meeting_path, timeout=15)
    group_response = public.get(ORIGIN + group_path, timeout=15)
    check("public meeting and group keys match the offline mapping",
          meeting_response.status_code == group_response.status_code == 200
          and meeting_response.json()["number"] == target["meeting"]
          and group_response.json()["acronym"] == target["group"])
    associations = "/api/v1/meeting/sessionpresentation/"
    params = {"session": session.pk, "document__type": "minutes", "limit": 2}
    check("sole fictional session starts without Minutes",
          not session.presentations.filter(document__type_id="minutes").exists()
          and not objects(public.get(ORIGIN + associations, params=params, timeout=15)))

    profile = signed_in.get(ORIGIN + "/accounts/profile/", timeout=15, allow_redirects=False)
    profile_page = PyQuery(profile.content)
    check("authenticated profile identifies the fictional account",
          profile.status_code == 200
          and profile.headers.get("X-Datatracker-Is-Authenticated") == "yes"
          and profile_page('input[name="name"]').val() == chair.name
          and chair.user.username in [node.text() for node in profile_page("p.form-control-plaintext").items()])
    persons = objects(public.get(ORIGIN + "/api/v1/person/person/",
                                 params={"name": chair.name, "limit": 2}, timeout=15))
    check("exact profile name resolves to the fixture Person",
          len(persons) == 1 and persons[0]["id"] == chair.pk and persons[0]["name"] == chair.name)
    form = signed_in.get(ORIGIN + path, timeout=15, allow_redirects=False)
    controls = PyQuery(form.content)('form[enctype="multipart/form-data"]').filter(
        lambda _, element: bool(PyQuery(element)('input[type="file"][name="file"]')))
    token = controls('input[name="csrfmiddlewaretoken"]').val() if len(controls) == 1 else None
    check("authenticated native multipart form identifies the file and CSRF controls",
          form.status_code == 200 and form.headers.get("X-Datatracker-Is-Authenticated") == "yes"
          and controls.attr("method").lower() == "post"
          and urljoin(form.url, controls.attr("action") or "") == ORIGIN + path and bool(token))
    report["form"] = {"path": path, "get_status": form.status_code,
                      "fields_sent": ["csrfmiddlewaretoken", "file"],
                      "filename_sent": "minutes.pdf", "content_type_sent": "application/pdf"}
    before = upload_state()
    response = signed_in.post(ORIGIN + path, timeout=20, allow_redirects=False,
                              data={"csrfmiddlewaretoken": token},
                              files={"file": ("minutes.pdf", payload, "application/pdf")},
                              headers={"Origin": ORIGIN})
    report["submission"] = {"status": response.status_code}
    check("exactly one native POST", sum(item["method"] == "POST" for item in TRAFFIC) == 1)
    links = list(session.presentations.filter(document__type_id="minutes"))
    report["record_deltas"] = {
        name: len(value) - len(before[name]) for name, value in upload_state().items()
    }
    if response.status_code != 302:
        rejection = [item.text() for item in PyQuery(response.content)(".errorlist li").items()]
        if response.headers.get("Content-Type", "").startswith("text/plain"):
            rejection = [response.text]
        report["submission"]["native_errors"] = rejection
        check("rejection leaves no partial document, association, event or material",
              not links and upload_state() == before)
        check("native rejection is explicit", response.status_code in (200, 400, 410, 422) and bool(rejection))
        report["outcome"] = "native-rejected"
        return

    location = response.headers["Location"]
    report["submission"]["location"] = location
    session_path = reverse("ietf.meeting.views.session_details",
                           kwargs={"num": session.meeting.number, "acronym": session.group.acronym})
    check("native POST redirects to the intended session", location == session_path)
    check("one new Minutes document and one new association",
          len(links) == 1 and report["record_deltas"]["documents"] == 1
          and report["record_deltas"]["associations"] == 1)
    link = links[0]
    doc = link.document
    filename = doc.name + "-00.pdf"
    check("active revision 00 retains the group, owner and canonical PDF filename",
          doc.rev == link.rev == "00" and doc.group_id == session.group_id
          and doc.get_state_slug() == "active" and doc.uploaded_filename == filename)
    check("sole association globally matches the exact session and document",
          list(SessionPresentation.objects.filter(document=doc).values_list("session_id", flat=True)) == [session.pk])
    [event] = NewRevisionDocEvent.objects.filter(doc=doc, rev="00")
    check("revision event records the actual authenticated Person", event.by_id == chair.pk)
    api_path = "/api/v1/doc/document/" + doc.name + "/"
    document_page = public.get(ORIGIN + api_path, timeout=15)
    check("canonical Document API confirms identity and revision",
          document_page.status_code == 200
          and (document_page.json()["id"], document_page.json()["name"], document_page.json()["rev"])
          == (doc.pk, doc.name, "00"))
    document_path = doc.get_absolute_url()
    check("canonical document page resolves",
          document_path == "/doc/" + doc.name + "/"
          and public.get(ORIGIN + document_path, timeout=15, allow_redirects=False).status_code == 200)
    [api_link] = objects(public.get(ORIGIN + associations, params=params, timeout=15))
    check("native association API returns the exact Document at revision 00",
          api_link["id"] == link.pk and api_link["document"] == api_path and api_link["rev"] == "00")
    download_path = "/meeting/" + session.meeting.number + "/materials/" + filename
    page = public.get(ORIGIN + session_path, timeout=15)
    check("session page links to the canonical Minutes document", page.status_code == 200
          and any(urljoin(page.url, item.attr("href")) == ORIGIN + document_path
                  for item in PyQuery(page.content)("a[href]").items()))
    downloaded = public.get(ORIGIN + download_path, timeout=15, allow_redirects=False)
    check("public PDF download and stored material exactly match the selected derivative",
          downloaded.status_code == 200 and downloaded.headers["Content-Type"].startswith("application/pdf")
          and downloaded.content == payload == retrieve_bytes("minutes", filename))
    report["document"] = {
        "id": doc.pk, "name": doc.name, "api_path": api_path, "document_path": document_path,
        "revision": doc.rev, "state": doc.get_state_slug(), "group_id": doc.group_id,
        "association_id": link.pk, "session_id": session.pk, "event_id": event.pk,
        "event_person_id": event.by_id, "event_time": event.time.isoformat(),
        "download_path": download_path, "download_status": downloaded.status_code,
        "download_content_type": downloaded.headers["Content-Type"],
        "download_bytes": len(downloaded.content), "download_sha256": digest(downloaded.content),
    }
    report["outcome"] = "accepted"


def main():
    assert settings.DATABASES["default"]["HOST"] == "/proof/socket"
    assert settings.DATABASES["default"]["TEST"]["NAME"] == "test_jjparallel_map_pdf"
    assert settings.SERVER_MODE == "test" and settings.BLOBDB_DATABASE == "default"
    assert not settings.DATABASE_ROUTERS and not settings.BLOBDB_REPLICATION["ENABLED"]
    report = {"outcome": "incomplete", "checks": CHECKS, "traffic": TRAFFIC,
              "django": django.get_version(), "database_removed": False}
    mode = os.environ.get("DTMAP_PDF_MODE")
    selected = "html" if mode == "guarded" else "pdf"
    database = None
    try:
        plan = json.loads((ROOT / "prepared/minutes-plan.json").read_text())
        [derivative] = plan["derivatives"]
        [file] = derivative["files"]
        payload = (ROOT / "prepared" / file["path"]).read_bytes()
        check("review input is the actual derivative bound by the offline plan",
              plan["publish_minutes_format"] == selected and derivative["format"] == selected
              and derivative["status"] == "prepared" and payload
              and (selected != "pdf" or payload.startswith(b"%PDF-"))
              and digest(payload) == file["sha256"] and len(payload) == file["bytes"]
              and digest((ROOT / "MCP/mcp-fictional.docx").read_bytes()) == plan["source"]["sha256"])
        report["artifact"] = {"path": file["path"], "sha256": file["sha256"],
                              "bytes": file["bytes"], "converter": derivative["converter"]["version"],
                              "source_sha256": plan["source"]["sha256"]}
        target = plan["target"]
        check("offline plan retained the reviewed mapping target",
              target == json.loads((ROOT / "map.jsonl").read_text())["target"])
        report["target"] = target
        database = setup_databases(verbosity=0, interactive=False, aliases={"default"}, serialized_aliases=set())
        assert connection.settings_dict["NAME"] == "test_jjparallel_map_pdf"
        call_command("loaddata", "names", verbosity=0)
        make_immutable_base_data()
        group = GroupFactory(type_id="wg", state_id="active", acronym=target["group"])
        chair = PersonFactory(name="Fictional PDF Minutes chair")
        RoleFactory(name_id="chair", group=group, person=chair)
        def make_session(target):
            return SessionFactory(id=int(target["session"]), group=group, meeting__type_id="interim",
                                  meeting__number=target["meeting"], meeting__time_zone="UTC",
                                  meeting__date=date_today(datetime.UTC) - datetime.timedelta(days=1))

        session = make_session(target)
        adapter = mode in ("adapter", "adapter-formats")
        application = get_wsgi_application()
        if adapter:
            import pdf_adapter_probe
            second_target = json.loads((ROOT / "map-lost.jsonl").read_text())["target"]
            second_session = make_session(second_target)
            text_session = None
            if mode == "adapter-formats":
                text_target = json.loads((ROOT / "map-text.jsonl").read_text())["target"]
                text_session = make_session(text_target)
            loss = pdf_adapter_probe.LostResponse(application, second_session, TRAFFIC)
            application = loss
        elif mode == "guarded":
            import guarded_probe
            second_target = json.loads((ROOT / "map-guarded-htm.jsonl").read_text())["target"]
            second_session = make_session(second_target)
            loss = guarded_probe.GuardedLoss(application, second_session)
            application = loss
        elif mode == "transition":
            import guarded_probe
            import transition_probe
            loss = guarded_probe.GuardedLoss(application, session, submit_suffix="/transition")
            application = loss
        elif mode == "guard-locks":
            import guard_locks_probe
            second_session = make_session({"session": "260923", "meeting": "interim-2027-map-lock-v2"})
        elif mode == "shared-pdf":
            import guarded_probe
            import shared_pdf_probe
            second_session = SessionFactory(id=260923, group=group, meeting=session.meeting)
            loss = guarded_probe.GuardedLoss(application, session, submit_suffix="/shared-revision")
            application = loss
        elif mode == "one-peer-replacement":
            import guarded_probe
            import replacement_probe
            second_session = SessionFactory(id=260923, group=group, meeting=session.meeting)
            owner_time = session.official_timeslotassignment().timeslot.time
            assignment = second_session.official_timeslotassignment()
            assignment.timeslot = TimeSlotFactory(meeting=session.meeting, time=owner_time + datetime.timedelta(hours=3))
            assignment.save(update_fields=["timeslot"])
            loss = guarded_probe.GuardedLoss(application, session, submit_suffix="/replacement",
                                             state_suffix="/replacement/state")
            application = loss
        report["actor"] = {"person_id": chair.pk, "name": chair.name, "fixture_role": "chair"}
        fixture_client = Client()
        fixture_client.force_login(chair.user)
        with requests.Session() as public, requests.Session() as signed_in:
            public.trust_env = signed_in.trust_env = False
            signed_in.cookies.set(settings.SESSION_COOKIE_NAME,
                                  fixture_client.cookies[settings.SESSION_COOKIE_NAME].value,
                                  domain="127.0.0.1", path="/")
            server_class = ConcurrentFixtureServer if mode in ("guarded", "transition", "guard-locks", "shared-pdf", "one-peer-replacement") else WSGIServer
            with make_server("127.0.0.1", 18746, observe(application), server_class=server_class,
                             handler_class=QuietHandler) as server:
                worker = threading.Thread(target=server.serve_forever)
                worker.start()
                try:
                    if adapter:
                        pdf_adapter_probe.qualify(
                            report, check, TRAFFIC, public, fixture_client, chair, session, second_session, loss,
                            text_session,
                        )
                    elif mode in ("native-formats", "impact"):
                        import native_formats_probe
                        native_formats_probe.qualify(
                            report, check, public, signed_in, chair, group, session, payload
                        )
                    elif mode == "guarded":
                        guarded_probe.qualify(
                            report, check, TRAFFIC, signed_in, fixture_client,
                            chair, session, second_session, loss,
                        )
                    elif mode == "transition":
                        transition_probe.qualify(
                            report, check, TRAFFIC, signed_in, fixture_client, chair, session, loss,
                        )
                    elif mode == "guard-locks":
                        guard_locks_probe.qualify(report, check, signed_in, chair, session, second_session)
                    elif mode == "shared-pdf":
                        shared_pdf_probe.qualify(
                            report, check, TRAFFIC, signed_in, fixture_client, chair, session, second_session, loss,
                        )
                    elif mode == "one-peer-replacement":
                        replacement_probe.qualify(
                            report, check, TRAFFIC, signed_in, fixture_client, chair, session, second_session, loss,
                        )
                    else:
                        probe(report, public, signed_in, session, chair, target, payload)
                finally:
                    server.shutdown()
                    worker.join()
    finally:
        try:
            if database is not None:
                teardown_databases(database, verbosity=0)
                report["database_removed"] = True
        finally:
            print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
