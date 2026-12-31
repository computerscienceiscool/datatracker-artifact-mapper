"""Actual authenticated recording GETs with fictional roles in a disposable DB."""
import copy
import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading
from wsgiref.simple_server import make_server, WSGIRequestHandler

assert os.environ.get('DTMAP_RECORDING_PREFLIGHT_PROOF') == '1'
assert os.environ.get('DJANGO_SETTINGS_MODULE') == 'settings_dtmap_recording_preflight'
import django
django.setup()
from django.conf import settings
from django.core.management import call_command
from django.core.wsgi import get_wsgi_application
from django.db import connection, connections
from django.test import Client
from django.test.utils import setup_databases, setup_test_environment, teardown_databases, teardown_test_environment
from ietf.doc.models import Document, DocEvent
from ietf.group.factories import GroupFactory, RoleFactory
from ietf.group.models import Group
from ietf.meeting.factories import SessionFactory
from ietf.meeting.models import SessionPresentation
from ietf.meeting.utils import create_recording
from ietf.person.factories import PersonFactory
from ietf.utils.timezone import date_today
assert settings.DATABASES['default']['HOST'] == '/proof/socket'
assert settings.DATABASES['default']['TEST']['NAME'] == 'test_dtmap_recording_preflight_20261231'
assert settings.SERVER_MODE == 'test' and settings.BLOBDB_DATABASE == 'default'
assert not settings.DATABASE_ROUTERS and not settings.BLOBDB_REPLICATION['ENABLED']
root=Path('/proof')
checks,traffic=[],[]
result={'scope':'Actual native recording form, authenticated GET-only compiled CLI; fictional roles',
        'django':django.get_version(),'checks':checks,'successful':False,'database_removed':False,
        'shared_database_selected':False}
config,server,worker=None,None,None
secrets=[]
def check(label,condition):
    if not condition: raise AssertionError(label)
    checks.append(label)
class Quiet(WSGIRequestHandler):
    def log_message(self,*_): pass
def invoke(*args):
    return subprocess.run(['/proof/dtmap',*map(str,args)],capture_output=True,text=True,timeout=30)
setup_test_environment()
try:
    config=setup_databases(verbosity=0,interactive=False,aliases={'default'},serialized_aliases=set())
    assert connection.settings_dict['NAME']=='test_dtmap_recording_preflight_20261231'
    call_command('loaddata','names',verbosity=0)
    from ietf.utils.test_data import make_immutable_base_data
    make_immutable_base_data()
    group=GroupFactory(type_id='wg',state_id='active',acronym='recordpreflight')
    other=GroupFactory(type_id='wg',state_id='active',acronym='otherpreflight')
    chair=PersonFactory(name='Fictional recording preflight chair')
    role=RoleFactory(name_id='chair',group=group,person=chair)
    outsider=PersonFactory(name='Fictional recording outsider')
    secretary=PersonFactory(name='Fictional recording secretary')
    RoleFactory(name_id='secr',group=Group.objects.get(acronym='secretariat'),person=secretary)
    def session(number,**kw):
        return SessionFactory(group=group,meeting__type_id='interim',meeting__number=number,
            meeting__date=date_today(datetime.UTC)-datetime.timedelta(days=1),meeting__days=1,**kw)
    own=session('mcp-recording-preflight')
    cutoff=session('mcp-recording-cutoff',meeting__submission_correction_day_offset=0)
    canceled=session('mcp-recording-canceled',status_id='canceled')
    unscheduled=session('mcp-recording-unscheduled',add_to_schedule=False)
    foreign=SessionFactory(group=other,meeting=own.meeting)
    application=get_wsgi_application()
    def observed(environ,start_response):
        traffic.append({'method':environ['REQUEST_METHOD'],'path':environ['PATH_INFO'],
                        'cookie':bool(environ.get('HTTP_COOKIE'))})
        return application(environ,start_response)
    server=make_server('127.0.0.1',0,observed,handler_class=Quiet)
    worker=threading.Thread(target=server.serve_forever,daemon=True);worker.start()
    origin='http://127.0.0.1:'+str(server.server_port)
    create_recording(own,origin+'/fictional-media/existing.mp4',title='Existing fictional reference')
    foreigndoc=create_recording(foreign,origin+'/fictional-media/foreign.mp4',title='Foreign-owned reference')
    SessionPresentation.objects.create(session=own,document=foreigndoc,rev=None)
    for name in ['input','plans','checks','credentials','config']:(root/name).mkdir(mode=0o700)
    os.environ['XDG_CONFIG_HOME']=str(root/'config')
    def cookies(person,name):
        c=Client();c.force_login(person.user)
        value=c.cookies['sessionid'].value;secrets.append(value)
        path=root/'credentials'/(name+'.cookies')
        path.write_text('# Netscape HTTP Cookie File\n# dtmap origin: '+origin+'\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t'+value+'\n');path.chmod(0o600)
        return path
    chairjar=cookies(chair,'chair');outsidejar=cookies(outsider,'outsider');secretaryjar=cookies(secretary,'secretary')
    saved=root/'config'/'dtmap'/'sessions';saved.mkdir(parents=True,mode=0o700);saved.parent.chmod(0o700)
    savedjar=saved/(hashlib.sha256(origin.encode()).hexdigest()+'.cookies')
    savedjar.write_bytes(chairjar.read_bytes());savedjar.chmod(0o600)
    source={'schema_version':1,'title':'Proposed fictional reference','url':origin+'/fictional-media/proposed.mp4',
            'target':{'base_url':origin,'group':group.acronym,'meeting':own.meeting.number,'session':str(own.pk)}}
    def prepare(label,item=own):
        data=copy.deepcopy(source);data['target'].update(meeting=item.meeting.number,session=str(item.pk))
        path=root/'input'/(label+'.json');path.write_text(json.dumps(data))
        run=invoke('recording','plan','--input',path,'--output-dir',root/'plans'/label)
        if run.returncode:raise AssertionError('offline plan failed: '+run.stderr)
        return Path(json.loads(run.stdout)['plan_json'])
    def preflight(label,plan,jar):
        args=['recording','preflight','--plan',plan,'--output-dir',root/'checks'/label]
        if jar is not None:args+=['--cookie-jar',jar]
        return invoke(*args)
    before=(Document.objects.count(),SessionPresentation.objects.count(),DocEvent.objects.count())
    plan=prepare('chair');planbytes=plan.read_bytes()
    run=preflight('chair',plan,chairjar)
    result['first_attempt']={'exit_code':run.returncode,'stderr':run.stderr.strip()}
    check('native chair create form accepted without submission',run.returncode==0)
    paths=json.loads(run.stdout);r=json.loads(Path(paths['preflight_json']).read_text())
    check('actual signed-in chair Person resolved',str(r['actor']['person_id'])==str(chair.pk) and r['actor']['name']==chair.name)
    check('target, form access and lifecycle gates observed',all(r[k] for k in ['authenticated','actor_verified','permissions_checked','lifecycle_checked','target_verified_online','recordings_complete']))
    check('native delete form does not replace add form',r['form']['title_field']=='title' and r['form']['url_field']=='url' and r['form']['csrf_present'])
    check('foreign reference and null revision preserved',len(r['recordings'])==2 and any(not x['owned_by_target_group'] and x['association_revision'] is None for x in r['recordings']))
    check('creation, eligibility, media, mutation and approval stay false',not any(r[k] for k in ['creation_implemented','eligible_for_submission','media_verified','server_mutation_attempted','team_approval_verified','snapshot_atomic']))
    check('offline plan unchanged',plan.read_bytes()==planbytes)
    check('receipt files private',all(Path(v).stat().st_mode&0o777==0o600 for v in paths.values()) and (root/'checks'/'chair').stat().st_mode&0o777==0o700)
    joined=''.join(Path(v).read_text() for v in paths.values())
    check('no session secrets or credential paths in reports',not any(v in joined for v in secrets) and str(chairjar) not in joined and 'csrfmiddlewaretoken' not in joined)
    run=preflight('saved-login',prepare('saved-login'),None)
    check('origin-specific saved session works',run.returncode==0)
    run=preflight('outsider',prepare('outsider'),outsidejar)
    check('unrelated signed-in person denied',run.returncode==2 and not (root/'checks'/'outsider').exists())
    for label,item in [('cutoff',cutoff),('canceled',canceled),('unscheduled',unscheduled)]:
        run=preflight(label,prepare(label,item),chairjar)
        check(label+' native access gate refused without output',run.returncode==2 and not (root/'checks'/label).exists())
    run=preflight('secretariat-cutoff',prepare('secretariat-cutoff',cutoff),secretaryjar)
    check('native Secretariat cutoff exception preserved',run.returncode==0)
    r=json.loads(Path(json.loads(run.stdout)['preflight_json']).read_text())
    check('exception attributed to actual Secretariat actor',str(r['actor']['person_id'])==str(secretary.pk))
    role.delete()
    run=preflight('revoked-role',prepare('revoked-role'),chairjar)
    check('revoked chair role does not reuse earlier access',run.returncode==2 and not (root/'checks'/'revoked-role').exists())
    RoleFactory(name_id='chair',group=group,person=chair)
    from django.contrib.sessions.models import Session
    Session.objects.all().delete()
    run=preflight('expired-login',prepare('expired-login'),chairjar)
    check('expired session refused',run.returncode==2 and not (root/'checks'/'expired-login').exists())
    check('all application traffic GET only',bool(traffic) and all(x['method']=='GET' for x in traffic))
    check('only profile API and native form routes requested',all(x['path']=='/accounts/profile/' or x['path'].startswith('/api/v1/') or (x['path'].startswith('/meeting/') and x['path'].endswith('/recordings')) for x in traffic))
    check('recording documents associations and history unchanged',before==(Document.objects.count(),SessionPresentation.objects.count(),DocEvent.objects.count()))
    result.update(successful=True,get_requests=len(traffic),post_requests=0,media_requests=0)
except Exception as error:
    result.update(error_type=type(error).__name__,error=str(error));raise
finally:
    if server is not None:server.shutdown();server.server_close();worker.join()
    connections.close_all()
    if config is not None:teardown_databases(config,verbosity=0);result['database_removed']=True
    teardown_test_environment()
    result['check_count']=len(checks)
    (root/'django-results.json').write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps(result))
