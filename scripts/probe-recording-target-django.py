"""Qualify the compiled GET-only verifier against actual disposable Datatracker."""
import copy
import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading
from wsgiref.simple_server import make_server, WSGIRequestHandler

assert os.environ.get('DTMAP_RECORDING_TARGET_PROOF') == '1'
assert os.environ.get('DJANGO_SETTINGS_MODULE') == 'settings_dtmap_recording_target'
import django
django.setup()
from django.conf import settings
from django.core.management import call_command
from django.core.wsgi import get_wsgi_application
from django.db import connection, connections
from django.test.utils import setup_databases, setup_test_environment, teardown_databases, teardown_test_environment
from ietf.doc.models import Document, DocEvent
from ietf.group.factories import GroupFactory
from ietf.meeting.factories import SessionFactory
from ietf.meeting.models import SessionPresentation
from ietf.meeting.utils import create_recording
from ietf.utils.timezone import date_today

assert settings.DATABASES['default']['HOST'] == '/proof/socket'
assert settings.DATABASES['default']['TEST']['NAME'] == 'test_dtmap_recording_target_20261231'
assert settings.SERVER_MODE == 'test' and settings.BLOBDB_DATABASE == 'default'
assert not settings.DATABASE_ROUTERS and not settings.BLOBDB_REPLICATION['ENABLED']

root = Path('/proof')
checks, traffic = [], []
result = {'scope': 'Actual Datatracker API; fictional records, anonymous GET-only compiled CLI',
          'django': django.get_version(), 'checks': checks, 'database_removed': False,
          'shared_database_selected': False, 'successful': False}
config, server, worker = None, None, None


def check(label, condition):
    if not condition:
        raise AssertionError(label)
    checks.append(label)


class Quiet(WSGIRequestHandler):
    def log_message(self, *_):
        pass


def invoke(*args):
    return subprocess.run(['/proof/dtmap', *map(str, args)], capture_output=True, text=True, timeout=30)


setup_test_environment()
try:
    config = setup_databases(verbosity=0, interactive=False, aliases={'default'}, serialized_aliases=set())
    assert connection.settings_dict['NAME'] == 'test_dtmap_recording_target_20261231'
    call_command('loaddata', 'names', verbosity=0)
    from ietf.utils.test_data import make_immutable_base_data
    make_immutable_base_data()
    group = GroupFactory(type_id='wg', state_id='active', acronym='recordcheck')
    other = GroupFactory(type_id='wg', state_id='active', acronym='otherrecord')
    own = SessionFactory(group=group, meeting__type_id='interim', meeting__number='mcp-recording-target-proof',
                         meeting__date=date_today(datetime.UTC) - datetime.timedelta(days=1), meeting__days=1)
    foreign = SessionFactory(group=other, meeting=own.meeting)
    empty = SessionFactory(group=group, meeting=own.meeting)
    canceled = SessionFactory(group=group, meeting=own.meeting, status_id='canceled')
    application = get_wsgi_application()

    def observed(environ, start_response):
        traffic.append({'method': environ['REQUEST_METHOD'], 'path': environ['PATH_INFO'],
                        'cookie': bool(environ.get('HTTP_COOKIE')), 'authorization': bool(environ.get('HTTP_AUTHORIZATION'))})
        return application(environ, start_response)

    server = make_server('127.0.0.1', 0, observed, handler_class=Quiet)
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    origin = 'http://127.0.0.1:' + str(server.server_port)
    a = create_recording(own, origin + '/fictional-media/a.mp4', title='Fictional first recording')
    b = create_recording(own, origin + '/fictional-media/b.mp4', title='Closing discussion')
    c = create_recording(foreign, origin + '/fictional-media/foreign.mp4', title='Foreign-owned reference')
    SessionPresentation.objects.create(session=own, document=c, rev=None)
    for name in ['input', 'plans', 'checks']:
        (root / name).mkdir(mode=0o700)
    source = {'schema_version': 1, 'title': 'Proposed fictional recording', 'url': origin + '/fictional-media/proposed.mp4',
              'target': {'base_url': origin, 'group': group.acronym, 'meeting': own.meeting.number, 'session': str(own.pk)}}

    def prepare(label, data):
        path = root / 'input' / (label + '.json')
        path.write_text(json.dumps(data))
        run = invoke('recording', 'plan', '--input', path, '--output-dir', root / 'plans' / label)
        assert run.returncode == 0, run.stderr
        return Path(json.loads(run.stdout)['plan_json'])

    def observe(label, plan):
        return invoke('recording', 'target-check', '--plan', plan, '--output-dir', root / 'checks' / label)

    before = (Document.objects.count(), SessionPresentation.objects.count(), DocEvent.objects.count())
    plan = prepare('own', source)
    plan_bytes = plan.read_bytes()
    run = observe('own', plan)
    check('compiled verifier accepts real API responses', run.returncode == 0)
    saved = json.loads(Path(json.loads(run.stdout)['check_json']).read_text())
    check('actual meeting/group/session identities verified', saved['target_verified_online'] and saved['observed_target'] == {'meeting_id': str(own.meeting_id), 'group_id': str(group.pk), 'session_id': str(own.pk)})
    check('all three actual recording associations enumerated', saved['recordings_complete'] and {r['document_id'] for r in saved['recordings']} == {str(a.pk), str(b.pk), str(c.pk)})
    check('same-session references remain separately identified', len({r['association_id'] for r in saved['recordings']}) == 3)
    foreign_row = next(r for r in saved['recordings'] if r['document_id'] == str(c.pk))
    check('foreign owner is not relabeled as recipient', foreign_row['owner_group_id'] == str(other.pk) and not foreign_row['owned_by_target_group'])
    check('actual null association revision preserved', foreign_row['association_revision'] is None)
    check('actual stored recording URL returned without fetch', next(r for r in saved['recordings'] if r['document_id'] == str(a.pk))['url'] == a.external_url)
    check('custom recording title is not ignored by video selector', any(r['title'] == 'Closing discussion' for r in saved['recordings']))
    check('original offline plan is byte-identical', plan.read_bytes() == plan_bytes)
    check('old offline flags remain unverified', json.loads(plan.read_text())['target_verified_online'] is False)
    flags = ['authenticated', 'actor_verified', 'permissions_checked', 'lifecycle_checked', 'media_verified', 'team_approval_verified', 'server_mutation_attempted', 'creation_implemented', 'eligible_for_submission', 'snapshot_atomic']
    check('observation infers no authority/media/atomic write gate', all(saved[k] is False for k in flags))
    check('result paths rather than recording metadata printed', a.external_url not in run.stdout and 'Closing discussion' not in run.stdout)
    for label, item in [('empty', empty), ('canceled', canceled)]:
        data = copy.deepcopy(source)
        data['target']['session'] = str(item.pk)
        run = observe(label, prepare(label, data))
        check(label + ' target can be observed without approving lifecycle', run.returncode == 0)
        r = json.loads(Path(json.loads(run.stdout)['check_json']).read_text())
        check(label + ' complete empty list is explicit and unapproved', r['recordings'] == [] and r['recordings_complete'] and not r['lifecycle_checked'] and not r['eligible_for_submission'])
    for label, field, value in [('wrong-group', 'group', other.acronym), ('wrong-meeting', 'meeting', 'mcp-wrong'), ('missing-session', 'session', '999999999')]:
        data = copy.deepcopy(source)
        data['target'][field] = value
        run = observe(label, prepare(label, data))
        check(label + ' is refused against actual API', run.returncode == 2 and not (root / 'checks' / label).exists())
    check('all observed traffic is credential-free GET', bool(traffic) and all(r['method'] == 'GET' and not r['cookie'] and not r['authorization'] for r in traffic))
    check('no media or document download route requested', all(r['path'].startswith('/api/v1/') for r in traffic))
    check('recording documents, associations and history unchanged', before == (Document.objects.count(), SessionPresentation.objects.count(), DocEvent.objects.count()))
    result.update(successful=True, get_requests=len(traffic), post_requests=0, media_requests=0)
except Exception as error:
    result.update(error_type=type(error).__name__, error=str(error))
    raise
finally:
    if server is not None:
        server.shutdown(); server.server_close()
        worker.join()
    connections.close_all()
    if config is not None:
        teardown_databases(config, verbosity=0)
        result['database_removed'] = True
    teardown_test_environment()
    result['check_count'] = len(checks)
    (root / 'django-results.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps(result))
