"""Verify native Minutes removal ordering and schedule drift in guarded uploads."""
from datetime import timedelta
import os
from pathlib import Path
import threading
import time

from django.conf import settings
from django.db import connection, transaction
from django.urls import reverse
from ietf.doc.models import DocEvent, NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.factories import TimeSlotFactory
from ietf.meeting.minutes_guard import lock_minutes_meeting
from ietf.meeting.models import SchedulingEvent
from pyquery import PyQuery
import requests

from guarded_probe import affected_state, minutes_route


def qualify(report, check, signed_in, chair, first, second):
    root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
    origin = settings.IDTRACKER_BASE_URL
    pdf = (root / "prepared/derivatives/pdf/minutes.pdf").read_bytes()
    txt = (root / "prepared-transition-txt/derivatives/text/minutes.txt").read_bytes()

    def form_fields(url):
        page = signed_in.get(url, timeout=15, allow_redirects=False)
        token = PyQuery(page.content)('form input[name="csrfmiddlewaretoken"]').val()
        check("authorized browser form is available and carries CSRF token", page.status_code == 200 and bool(token))
        return {"csrfmiddlewaretoken": token}, {"Origin": origin, "Referer": url, "Accept": "application/json"}

    def submit(url, fields, headers, files=None):
        return signed_in.post(url, data=fields, headers=headers, files=files, timeout=15, allow_redirects=False)

    def preview_binding(label, route, suffix, fields, headers, files, version):
        response = submit(route + suffix + "/preview", fields, headers, files)
        check(label + " fresh preview is authorized and versioned", response.status_code == 200
              and response.json().get("schema_version") == version and bool(response.json().get("binding")))
        return {**headers, "Datatracker-Minutes-Preview": response.json()["binding"]}

    def unchanged_refusal(label, response, version, before, status=409, code="state_changed"):
        check(label + " refuses the stale upload without changing documents, links, revisions or files",
              response.status_code == status and response.json() == {"schema_version": version, "code": code}
              and affected_state(root) == before)

    def native_removal_waits(label, session, link):
        url = origin + reverse("ietf.meeting.views.remove_sessionpresentation", kwargs={
            "num": session.meeting.number, "session_id": session.pk, "name": link.document.name,
        })
        fields, headers = form_fields(url)
        outcome = {}

        def remove():
            with requests.Session() as client:
                client.trust_env = False
                client.cookies.update(signed_in.cookies)
                try:
                    response = client.post(url, data=fields, headers=headers, timeout=20, allow_redirects=False)
                    outcome["status"] = response.status_code
                except requests.RequestException:
                    outcome["failed"] = True

        worker = threading.Thread(target=remove)
        waiting = False
        try:
            with transaction.atomic():
                lock_minutes_meeting(session.meeting_id)
                with connection.cursor() as cursor:
                    cursor.execute("SELECT pg_backend_pid()")
                    blocker, = cursor.fetchone()
                worker.start()
                # Observe real PostgreSQL blocking by the held meeting lock.
                deadline = time.monotonic() + 8
                while worker.is_alive() and time.monotonic() < deadline:
                    with connection.cursor() as cursor:
                        cursor.execute("SELECT pg_stat_clear_snapshot()")
                        cursor.execute("SELECT EXISTS (SELECT 1 FROM pg_stat_activity "
                                       "WHERE datname = current_database() AND %s = ANY(pg_blocking_pids(pid)))", [blocker])
                        waiting, = cursor.fetchone()
                    if waiting:
                        break
                    time.sleep(0.025)
                check(label + " ordinary removal waits for the held Minutes meeting lock", waiting and not outcome)
        finally:
            if worker.ident is not None:
                worker.join(timeout=22)
        check(label + " ordinary removal commits one exact unlink after lock release",
              not worker.is_alive() and outcome == {"status": 302}
              and not session.presentations.filter(pk=link.pk).exists()
              and DocEvent.objects.filter(doc=link.document, by=chair, type="added_comment",
                                          desc__startswith="Removed from session:").count() == 1)
        return outcome["status"]

    cases = report["guard_locks"] = []
    for version, session, suffix, old, extension, media in (
        (1, first, "", pdf, "pdf", "application/pdf"),
        (2, second, "/transition", txt, "txt", "text/plain"),
    ):
        label = f"guarded v{version}"
        route = origin + minutes_route(session)
        fields, headers = form_fields(route)
        seed = submit(route, fields, headers, {"file": (f"minutes.{extension}", old, media)})
        check(label + " fixture starts with a real native revision", seed.status_code == 302)
        link = session.presentations.get(document__type_id="minutes")
        filename = link.document.uploaded_filename
        check(label + " original material and event exist", link.rev == "00" and retrieve_bytes("minutes", filename) == old
              and NewRevisionDocEvent.objects.get(doc=link.document, rev="00").by_id == chair.pk)

        files = {"file": ("minutes.pdf", pdf, "application/pdf")}
        before_move = preview_binding(label, route, suffix, fields, headers, files, version)
        assignment = session.official_timeslotassignment()
        assignment.timeslot = TimeSlotFactory(meeting=session.meeting, time=assignment.timeslot.time + timedelta(hours=3))
        assignment.save(update_fields=["timeslot"])
        after_move = affected_state(root)
        stale_move = submit(route + suffix, fields, before_move, files)
        unchanged_refusal(label + " changed official slot", stale_move, version, after_move)

        before_cancel = preview_binding(label, route, suffix, fields, headers, files, version)
        SchedulingEvent.objects.create(session=session, by=chair, status_id="canceled")
        after_cancel = affected_state(root)
        canceled = submit(route + suffix, fields, before_cancel, files)
        unchanged_refusal(label + " canceled session", canceled, version, after_cancel, status=403, code="forbidden")
        SchedulingEvent.objects.create(session=session, by=chair, status_id="sched")

        before_unlink = preview_binding(label, route, suffix, fields, headers, files, version)
        remove_status = native_removal_waits(label, session, link)
        after_unlink = affected_state(root)
        stale_unlink = submit(route + suffix, fields, before_unlink, files)
        unchanged_refusal(label + " changed association", stale_unlink, version, after_unlink)
        link.document.refresh_from_db()
        check(label + " refusal and ordinary removal preserve original document, actor and material bytes",
              link.document.rev == "00" and link.document.uploaded_filename == filename
              and NewRevisionDocEvent.objects.filter(doc=link.document).count() == 1
              and retrieve_bytes("minutes", filename) == old)
        cases.append({"version": version, "schedule_drift": stale_move.status_code,
                      "canceled": canceled.status_code,
                      "removal": remove_status, "association_drift": stale_unlink.status_code})
    report["outcome"] = "guard-locks-verified"
