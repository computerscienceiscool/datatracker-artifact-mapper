"""Actual native recording creates and GET-only recovery in a disposable DB."""
import copy
import datetime
import json
import os
from pathlib import Path
import socket
import subprocess
import threading
from wsgiref.simple_server import make_server, WSGIRequestHandler
assert os.environ.get('DTMAP_RECORDING_CREATE_PROOF')=='1'
assert os.environ.get('DJANGO_SETTINGS_MODULE')=='settings_dtmap_recording_create'
import django
django.setup()
from django.conf import settings
from django.core.management import call_command
from django.core.wsgi import get_wsgi_application
from django.db import connection,connections
from django.test import Client
from django.test.utils import setup_databases,setup_test_environment,teardown_databases,teardown_test_environment
from ietf.doc.models import Document,DocEvent
from ietf.group.factories import GroupFactory,RoleFactory
from ietf.meeting.factories import SessionFactory
from ietf.meeting.models import SessionPresentation
from ietf.meeting.utils import create_recording
from ietf.person.factories import PersonFactory
from ietf.utils.timezone import date_today
assert settings.DATABASES['default']['HOST']=='/proof/socket'
assert settings.DATABASES['default']['TEST']['NAME']=='test_dtmap_recording_create_20261231'
assert settings.SERVER_MODE=='test' and settings.BLOBDB_DATABASE=='default'
assert not settings.DATABASE_ROUTERS and not settings.BLOBDB_REPLICATION['ENABLED']
root=Path('/proof');checks,traffic=[],[]
result={'scope':'Compiled CLI, actual native recording form; fictional creates and read-only recovery',
        'django':django.get_version(),'checks':checks,'successful':False,'database_removed':False,'shared_database_selected':False}
config,server,worker=None,None,None
secrets=[];drop_session=None;dropped=False;reject_session=None

def check(label,condition):
    if not condition:raise AssertionError(label)
    checks.append(label)
class Quiet(WSGIRequestHandler):
    def log_message(self,*_):pass
    def get_environ(self):
        env=super().get_environ();env['fixture.request_socket']=self.connection;return env

def invoke(*args):return subprocess.run(['/proof/dtmap',*map(str,args)],capture_output=True,text=True,timeout=30)
def post_count():return sum(x['method']=='POST' for x in traffic)
setup_test_environment()
try:
    config=setup_databases(verbosity=0,interactive=False,aliases={'default'},serialized_aliases=set())
    assert connection.settings_dict['NAME']=='test_dtmap_recording_create_20261231'
    call_command('loaddata','names',verbosity=0)
    from ietf.utils.test_data import make_immutable_base_data
    make_immutable_base_data()
    group=GroupFactory(type_id='wg',state_id='active',acronym='recordcreate')
    other=GroupFactory(type_id='wg',state_id='active',acronym='othercreate')
    chair=PersonFactory(name='Fictional recording creator')
    role=RoleFactory(name_id='chair',group=group,person=chair)
    def session(number):return SessionFactory(group=group,meeting__type_id='interim',meeting__number=number,
        meeting__date=date_today(datetime.UTC)-datetime.timedelta(days=1),meeting__days=1)
    own=session('mcp-recording-create');lost=session('mcp-recording-lost');rejected=session('mcp-recording-rejected')
    foreign=SessionFactory(group=other,meeting=own.meeting)
    application=get_wsgi_application()
    def observed(environ,start_response):
        global dropped
        method,path=environ['REQUEST_METHOD'],environ['PATH_INFO']
        traffic.append({'method':method,'path':path})
        if method=='POST' and reject_session is not None and '/session/'+str(reject_session)+'/recordings' in path:
            start_response('403 Forbidden',[('Content-Type','text/plain')]);return [b'Fixture rejected before the native view']
        if method=='POST' and drop_session is not None and not dropped and '/session/'+str(drop_session)+'/recordings' in path:
            captured=[]
            def capture(status,headers,exc_info=None):captured.append((status,headers));return lambda data:None
            response=application(environ,capture)
            try:body=b''.join(response)
            finally:
                if hasattr(response,'close'):response.close()
            if not captured or not captured[0][0].startswith('302'):raise AssertionError('native lost-response create failed')
            dropped=True
            start_response(*captured[0])
            environ['fixture.request_socket'].shutdown(socket.SHUT_RDWR)
            return [body]
        return application(environ,start_response)
    server=make_server('127.0.0.1',0,observed,handler_class=Quiet)
    worker=threading.Thread(target=server.serve_forever,daemon=True);worker.start()
    origin='http://127.0.0.1:'+str(server.server_port)
    old=create_recording(own,origin+'/fictional-media/old.mp4',title='Earlier owned reference')
    otherdoc=create_recording(foreign,origin+'/fictional-media/foreign.mp4',title='Foreign reference')
    SessionPresentation.objects.create(session=own,document=otherdoc,rev=None)
    old_state=list(own.presentations.values_list('pk','document_id','rev'))
    for name in ['input','plans','checks','credentials']:(root/name).mkdir(mode=0o700)
    client=Client();client.force_login(chair.user);session_value=client.cookies['sessionid'].value;secrets.append(session_value)
    jar=root/'credentials'/'chair.cookies';jar.write_text('127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t'+session_value+'\n');jar.chmod(0o600)
    title='Fictional recording & chapter Δ'
    def prepare(label,item=own,override=None):
        data={'schema_version':1,'title':title,'url':origin+'/fictional-media/'+label+'.mp4?chapter=1&part=2',
              'target':{'base_url':origin,'group':group.acronym,'meeting':item.meeting.number,'session':str(item.pk)}}
        if override:data.update(override)
        path=root/'input'/(label+'.json');path.write_text(json.dumps(data))
        run=invoke('recording','plan','--input',path,'--output-dir',root/'plans'/label)
        if run.returncode:raise AssertionError('offline plan failed: '+run.stderr)
        plan=Path(json.loads(run.stdout)['plan_json'])
        run=invoke('recording','preflight','--plan',plan,'--output-dir',root/'checks'/label,'--cookie-jar',jar)
        if run.returncode:raise AssertionError('native preflight failed: '+run.stderr)
        report=json.loads(run.stdout);preflight=Path(report['preflight_json'])
        return data,plan,preflight,Path(report['preflight_markdown'])
    def create(preflight,confirm=True):
        args=['recording','create','--preflight',preflight,'--cookie-jar',jar]
        if confirm:args+=['--confirm-create']
        return invoke(*args)
    def reconcile(plan):return invoke('recording','reconcile','--plan',plan,'--cookie-jar',jar)
    data,plan,pref,review=prepare('happy');original_plan=plan.read_bytes()
    text=review.read_text();r=json.loads(pref.read_text())
    displayed=[json.loads(line.strip()) for line in text.splitlines() if line.startswith('    ')]
    check('review contains exact proposed title URL target and account',r['proposed_form']=={'title':data['title'],'url':data['url']} and data['title'] in displayed and data['url'] in displayed and str(chair.pk) in displayed and own.meeting.number in displayed)
    beforepost=post_count();run=create(pref,False)
    check('confirmation required before any POST or attempt',run.returncode==2 and post_count()==beforepost and not (plan.parent/'recording-create-attempt.json').exists())
    before=Document.objects.count();run=create(pref)
    result['happy_cli']={'exit_code':run.returncode,'stderr':run.stderr.strip()}
    check('native confirmed create verified',run.returncode==0)
    paths=json.loads(run.stdout);attempt=json.loads(Path(paths['attempt_json']).read_text());record=attempt['outcome']['record'];doc=Document.objects.get(pk=record['document_id'])
    check('one recording created with exact title URL and owner',Document.objects.count()==before+1 and doc.title==data['title'] and doc.external_url==data['url'] and doc.group_id==group.pk and doc.type_id=='recording')
    check('native creation history identifies actual signed-in Person',doc.docevent_set.filter(type='new_revision',by=chair).count()==1 and attempt['outcome']['creation_event']['by']=='/api/v1/person/person/'+str(chair.pk)+'/')
    check('initial active revision and exact session association verified',doc.rev=='00' and doc.get_state('recording').slug=='active' and own.presentations.filter(document=doc,rev='00').count()==1 and attempt['outcome']['active_state_verified'])
    check('old and foreign recording associations preserved',all(own.presentations.filter(pk=pk,document_id=did,rev=rev).exists() for pk,did,rev in old_state))
    check('durable attempt and result verified with approval and media false',attempt['state']=='verified' and attempt['post_may_have_occurred'] and attempt['confirmation_supplied'] and not attempt['team_approval_verified'] and not attempt['media_verified'])
    check('original offline plan remains unchanged',plan.read_bytes()==original_plan)
    beforepost=post_count();run=create(pref)
    check('second create refused without another POST',run.returncode==2 and post_count()==beforepost)
    run=reconcile(plan)
    check('successful reconcile GET only',run.returncode==0 and post_count()==beforepost)
    _,dup_plan,dup_pref,_=prepare('duplicate',override={'title':data['title'],'url':data['url']})
    beforepost=post_count();run=create(dup_pref)
    check('exact existing title URL refused before POST',run.returncode==2 and post_count()==beforepost and not (dup_plan.parent/'recording-create-attempt.json').exists())
    _,revoked_plan,revoked_pref,_=prepare('revoked');role.delete();beforepost=post_count();run=create(revoked_pref)
    check('fresh native access refuses role revoked after review',run.returncode==2 and post_count()==beforepost and not (revoked_plan.parent/'recording-create-attempt.json').exists())
    RoleFactory(name_id='chair',group=group,person=chair)
    lost_data,lost_plan,lost_pref,_=prepare('lost',lost);drop_session=lost.pk;beforepost=post_count();run=create(lost_pref)
    check('lost HTTP response retains uncertain durable attempt',dropped and run.returncode==4 and post_count()==beforepost+1 and json.loads((lost_plan.parent/'recording-create-attempt.json').read_text())['state']=='uncertain')
    check('native view committed despite lost response',lost.presentations.filter(document__title=lost_data['title'],document__external_url=lost_data['url']).count()==1)
    beforepost=post_count();run=create(lost_pref)
    check('uncertain attempt cannot resubmit',run.returncode==2 and post_count()==beforepost)
    run=reconcile(lost_plan)
    result['recovery_cli']={'exit_code':run.returncode,'stderr':run.stderr.strip()}
    check('lost response recovered by GET-only exact record and history checks',run.returncode==0 and post_count()==beforepost and lost.presentations.count()==1)
    create_recording(lost,lost_data['url'],title=lost_data['title'],user=chair)
    run=reconcile(lost_plan);a=json.loads((lost_plan.parent/'recording-create-attempt.json').read_text())
    check('ambiguous later state remains unresolved without POST',run.returncode==4 and post_count()==beforepost and a['state']=='uncertain')
    check('first verified recovery evidence preserved',a['verified_outcome']['classification']=='verified' and a['outcome']['classification']!='verified')
    _,reject_plan,reject_pref,_=prepare('rejected',rejected);reject_session=rejected.pk;beforepost=post_count();run=create(reject_pref)
    check('rejected POST still leaves nonrepeatable attempt',run.returncode==4 and post_count()==beforepost+1 and rejected.presentations.count()==0)
    beforepost=post_count();run=reconcile(reject_plan)
    check('no matching record is unresolved and never resubmitted',run.returncode==4 and post_count()==beforepost and rejected.presentations.count()==0)
    for path in list((root/'plans').glob('*/recording-create-*'))+list((root/'checks').glob('*/recording-preflight.*')):
        check('private evidence '+path.parent.name+'/'+path.name,path.stat().st_mode&0o777==0o600)
        raw=path.read_text();check('no credential values '+path.parent.name+'/'+path.name,not any(secret in raw for secret in secrets) and str(jar) not in raw)
    check('only GET and explicitly confirmed form POST observed',all(x['method'] in ['GET','POST'] for x in traffic) and post_count()==3)
    check('no media or external redirect requested',all('/fictional-media/' not in x['path'] and x['path']!='/must-not-follow' for x in traffic))
    result.update(successful=True,get_requests=sum(x['method']=='GET' for x in traffic),post_requests=post_count(),media_requests=0)
except Exception as error:
    result.update(error_type=type(error).__name__,error=str(error));raise
finally:
    if server is not None:server.shutdown();server.server_close();worker.join()
    connections.close_all()
    if config is not None:teardown_databases(config,verbosity=0);result['database_removed']=True
    teardown_test_environment();result['check_count']=len(checks)
    (root/'django-results.json').write_text(json.dumps(result,indent=2)+'\n');print(json.dumps(result))
