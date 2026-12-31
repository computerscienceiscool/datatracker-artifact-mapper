"""Exact-ID native corrections and mapper recovery; private fictional DB only."""
import datetime
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import threading
from wsgiref.simple_server import make_server,WSGIRequestHandler
assert os.environ.get('DTMAP_RECORDING_CORRECTION_PROOF')=='1'
assert os.environ.get('DJANGO_SETTINGS_MODULE')=='settings_dtmap_recording_correction'
import django
django.setup()
from django.conf import settings
assert settings.DATABASES['default']['HOST']=='/proof/socket'
assert settings.DATABASES['default']['TEST']['NAME']=='test_dtmap_recording_correction_20261231'
assert settings.SERVER_MODE=='test' and settings.BLOBDB_DATABASE=='default'
assert not settings.DATABASE_ROUTERS and not settings.BLOBDB_REPLICATION['ENABLED']
root=Path('/proof')
if sys.argv[1:]==['--native-tests']:
    from django.test.runner import DiscoverRunner
    labels=['ietf.meeting.tests_recording_corrections','ietf.meeting.tests_recording_references']
    from django.core.management import call_command
    class FixtureRunner(DiscoverRunner):
        def setup_databases(self, **kwargs):
            config=super().setup_databases(**kwargs)
            from django.db import connection
            assert connection.settings_dict['NAME']=='test_dtmap_recording_correction_20261231'
            call_command('loaddata','names',verbosity=0)
            from ietf.utils.test_data import make_immutable_base_data
            make_immutable_base_data()
            return config
        def run_checks(self, databases):
            # Keep model checks; deployment-only source/image probes are separate.
            call_command('check',tags=['models'],databases=databases,verbosity=0)
    runner=FixtureRunner(verbosity=1,interactive=False)
    count=runner.build_suite(labels).countTestCases()
    failures=runner.run_tests(labels)
    (root/'native-results.json').write_text(json.dumps({'test_count':count,'failure_count':failures,'successful':failures==0},indent=2)+'\n')
    raise SystemExit(bool(failures))
from django.core.management import call_command
from django.core.wsgi import get_wsgi_application
from django.db import connection,connections
from django.test import Client
from django.test.utils import setup_databases,setup_test_environment,teardown_databases,teardown_test_environment
from ietf.doc.models import Document,DocEvent,DocHistory,NewRevisionDocEvent
from ietf.group.factories import GroupFactory,RoleFactory
from ietf.meeting.factories import SessionFactory
from ietf.meeting.models import SessionPresentation
from ietf.meeting.recording_views import CORRECTION_PREFIX
from ietf.meeting.utils import create_recording
from ietf.person.factories import PersonFactory
from ietf.utils.timezone import date_today
checks,traffic=[],[];config,server,worker=None,None,None;drop_document=None;dropped=False;race_document=None
result={'scope':'Compiled mapper and actual exact-ID native correction form, fictional records only','django':django.get_version(),'checks':checks,'successful':False,'database_removed':False,'shared_database_selected':False}
def check(label,condition):
    if not condition:raise AssertionError(label)
    checks.append(label)
class Quiet(WSGIRequestHandler):
    def log_message(self,*_):pass
    def get_environ(self):env=super().get_environ();env['fixture.socket']=self.connection;return env

def invoke(*args):return subprocess.run(['/proof/dtmap',*map(str,args)],capture_output=True,text=True,timeout=30)
def posts():return sum(r['method']=='POST' for r in traffic)
setup_test_environment()
try:
    config=setup_databases(verbosity=0,interactive=False,aliases={'default'},serialized_aliases=set())
    assert connection.settings_dict['NAME']=='test_dtmap_recording_correction_20261231'
    call_command('loaddata','names',verbosity=0)
    from ietf.utils.test_data import make_immutable_base_data
    make_immutable_base_data()
    group=GroupFactory(type_id='wg',state_id='active',acronym='recordcorrect')
    other=GroupFactory(type_id='wg',state_id='active',acronym='othercorrect')
    chair=PersonFactory(name='Fictional recording corrector');role=RoleFactory(name_id='chair',group=group,person=chair)
    own=SessionFactory(group=group,meeting__type_id='interim',meeting__number='mcp-recording-correction',meeting__date=date_today(datetime.UTC)-datetime.timedelta(days=1),meeting__days=1)
    lost=SessionFactory(group=group,meeting=own.meeting)
    foreign=SessionFactory(group=other,meeting=own.meeting)
    selected=create_recording(own,'https://media.invalid/first.mp4',title='Same title',user=chair)
    decoy=create_recording(own,'https://media.invalid/second.mp4',title='Same title',user=chair)
    foreigndoc=create_recording(foreign,'https://media.invalid/foreign.mp4',title='Foreign',user=chair)
    SessionPresentation.objects.create(session=own,document=foreigndoc,rev=None)
    lostdoc=create_recording(lost,'https://media.invalid/lost-before.mp4',title='Lost before',user=chair)
    racedoc=create_recording(lost,'https://media.invalid/race-before.mp4',title='Race before',user=chair)
    application=get_wsgi_application()
    def observed(environ,start_response):
        global dropped
        method,path=environ['REQUEST_METHOD'],environ['PATH_INFO'];traffic.append({'method':method,'path':path})
        if method=='POST' and race_document is not None and '/recordings/'+str(race_document)+'/edit' in path:
            DocEvent.objects.create(doc_id=race_document,type='added_comment',by=chair,rev='00',desc='Concurrent fixture discussion')
        if method=='POST' and drop_document is not None and not dropped and '/recordings/'+str(drop_document)+'/edit' in path:
            captured=[]
            def capture(status,headers,exc_info=None):captured.append((status,headers));return lambda value:None
            response=application(environ,capture)
            try:body=b''.join(response)
            finally:
                if hasattr(response,'close'):response.close()
            if not captured or not captured[0][0].startswith('302'):raise AssertionError('native dropped-response correction failed')
            dropped=True;start_response(*captured[0]);environ['fixture.socket'].shutdown(socket.SHUT_RDWR);return [body]
        return application(environ,start_response)
    server=make_server('127.0.0.1',0,observed,handler_class=Quiet);worker=threading.Thread(target=server.serve_forever,daemon=True);worker.start()
    origin='http://127.0.0.1:'+str(server.server_port)
    for name in ['input','plans','credentials']:(root/name).mkdir(mode=0o700)
    client=Client();client.force_login(chair.user);secret=client.cookies['sessionid'].value
    jar=root/'credentials'/'chair.cookies';jar.write_text('127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t'+secret+'\n');jar.chmod(0o600)
    def prepare(label,doc=selected,session=own,title='Corrected & chapter Δ',url=None,ok=True):
        data={'schema_version':1,'document_id':str(doc.pk),'title':title,'url':url or origin+'/fictional-media/'+label+'.mp4?chapter=2&part=3','target':{'base_url':origin,'group':group.acronym,'meeting':own.meeting.number,'session':str(session.pk)}}
        path=root/'input'/(label+'.json');path.write_text(json.dumps(data))
        run=invoke('recording','correction-plan','--input',path,'--output-dir',root/'plans'/label,'--cookie-jar',jar)
        if not ok:return run,data,path
        if run.returncode:raise AssertionError('correction plan failed: '+run.stderr)
        return Path(json.loads(run.stdout)['correction_plan']),data,path
    def correct(plan,confirm=True):
        args=['recording','correct','--plan',plan,'--cookie-jar',jar]
        if confirm:args+=['--confirm-correction']
        return invoke(*args)
    def reconcile(plan):return invoke('recording','correction-reconcile','--plan',plan,'--cookie-jar',jar)
    docs_before=Document.objects.count();revisions_before=NewRevisionDocEvent.objects.count()
    selected_sp=selected.presentations.get();decoy_before=(decoy.title,decoy.external_url)
    plan,data,source=prepare('happy');planbytes=plan.read_bytes();p=json.loads(planbytes)
    check('plan identifies exact document and link despite duplicate titles',p['record']['document_id']==str(selected.pk) and p['record']['association_id']==str(selected_sp.pk) and p['before']['title']=='Same title')
    check('plan records before after target and actual corrector',p['intent']['title']==data['title'] and p['intent']['url']==data['url'] and str(p['actor']['person_id'])==str(chair.pk) and p['intent']['target']['session']==str(own.pk))
    check('planning makes GETs only and does not approve media or policy',posts()==0 and not p['server_mutation_attempted'] and not p['team_approval_verified'] and not p['media_verified'])
    n=posts();run=correct(plan,False);check('confirmation required without POST or attempt',run.returncode==2 and posts()==n and not (plan.parent/'recording-correction-attempt.json').exists())
    run=correct(plan);result['happy_cli']={'exit_code':run.returncode,'stderr':run.stderr.strip()};check('native exact-ID correction verified',run.returncode==0)
    selected.refresh_from_db();selected_sp.refresh_from_db();decoy.refresh_from_db()
    check('same document revision and session link retained',(selected.pk,selected.rev,selected_sp.pk,selected_sp.rev)==(int(data['document_id']),'00',int(p['record']['association_id']),'00'))
    check('exact title URL changed and same-title decoy untouched',(selected.title,selected.external_url)==(data['title'],data['url']) and (decoy.title,decoy.external_url)==decoy_before)
    check('no new recording or revision allocated',Document.objects.count()==docs_before and NewRevisionDocEvent.objects.count()==revisions_before)
    event=selected.docevent_set.get(type='changed_document');payload=json.loads(event.desc.removeprefix(CORRECTION_PREFIX))
    check('corrector and exact before after retained in history',event.by_id==chair.pk and payload['before']['title']=='Same title' and payload['before']['url']=='https://media.invalid/first.mp4' and payload['after']=={'title':data['title'],'url':data['url']} and payload['document_id']==str(selected.pk))
    check('old and new native history snapshots preserved',DocHistory.objects.filter(name=selected.name,title='Same title').exists() and DocHistory.objects.filter(name=selected.name,title=data['title']).exists())
    check('original reviewed plan unchanged',plan.read_bytes()==planbytes)
    n=posts();run=correct(plan);check('repeat correction cannot POST',run.returncode==2 and posts()==n)
    run=reconcile(plan);check('verified correction reconciles with GETs only',run.returncode==0 and posts()==n)
    for label,doc in [('foreign',foreigndoc)]:
        run,_,_=prepare(label,doc=doc,ok=False);check(label+' correction plan refused without output',run.returncode==2 and not (root/'plans'/label).exists())
    SessionPresentation.objects.create(session=lost,document=decoy,rev=None)
    run,_,_=prepare('shared',doc=decoy,ok=False);check('shared record correction refused without affecting other sessions',run.returncode==2 and not (root/'plans'/'shared').exists())
    SessionPresentation.objects.filter(session=lost,document=decoy).delete()
    stale,_,_=prepare('stale',doc=decoy);decoy.docevent_set.create(type='added_comment',by=chair,rev='00',desc='Later discussion')
    n=posts();run=correct(stale);check('changed history invalidates review before POST',run.returncode==2 and posts()==n)
    revoked,_,_=prepare('revoked',doc=decoy);role.delete();n=posts();run=correct(revoked)
    check('revoked role rechecked before correction',run.returncode==2 and posts()==n)
    RoleFactory(name_id='chair',group=group,person=chair)
    lostplan,lostdata,_=prepare('lost',doc=lostdoc,session=lost);drop_document=lostdoc.pk;n=posts();run=correct(lostplan)
    check('dropped correction response leaves durable uncertainty',dropped and run.returncode==4 and posts()==n+1 and json.loads((lostplan.parent/'recording-correction-attempt.json').read_text())['state']=='uncertain')
    lostdoc.refresh_from_db();check('native correction committed despite dropped response',lostdoc.title==lostdata['title'] and lostdoc.external_url==lostdata['url'])
    n=posts();run=correct(lostplan);check('uncertain correction cannot repeat POST',run.returncode==2 and posts()==n)
    run=reconcile(lostplan);result['recovery_cli']={'exit_code':run.returncode,'stderr':run.stderr.strip()}
    check('GET-only recovery verifies exact correction history',run.returncode==0 and posts()==n and lostdoc.docevent_set.filter(type='changed_document').count()==1)
    raceplan,_,_=prepare('race',doc=racedoc,session=lost);race_document=racedoc.pk;n=posts();run=correct(raceplan)
    check('native compare-update guard rejects history race',run.returncode==4 and posts()==n+1 and json.loads((raceplan.parent/'recording-correction-attempt.json').read_text())['http_status']==409)
    racedoc.refresh_from_db();check('conflict leaves old metadata and no correction event',racedoc.title=='Race before' and not racedoc.docevent_set.filter(type='changed_document').exists())
    n=posts();run=reconcile(raceplan);check('rejected correction remains unresolved without resubmission',run.returncode==4 and posts()==n)
    selected.title='Later fixture edit';e=DocEvent.objects.create(doc=selected,type='changed_document',by=chair,rev=selected.rev,desc='Later independent fixture edit');selected.save_with_history([e])
    run=reconcile(plan);a=json.loads((plan.parent/'recording-correction-attempt.json').read_text())
    check('later change is unresolved while first verification survives',run.returncode==4 and a['state']=='uncertain' and a['verified_outcome']['classification']=='verified')
    for path in (root/'plans').glob('*/*'):
        if not path.is_file() or path.name.startswith('.'):continue
        check('private credential-free evidence '+path.parent.name+'/'+path.name,path.stat().st_mode&0o777==0o600 and secret not in path.read_text() and str(jar) not in path.read_text() and 'csrfmiddlewaretoken' not in path.read_text())
    check('only three controlled correction POSTs and no media fetch',posts()==3 and all(x['method'] in ['GET','POST'] and '/fictional-media/' not in x['path'] for x in traffic))
    check('recording and revision counts remain unchanged',Document.objects.count()==docs_before and NewRevisionDocEvent.objects.count()==revisions_before)
    result.update(successful=True,get_requests=sum(x['method']=='GET' for x in traffic),post_requests=posts(),media_requests=0)
except Exception as error:
    result.update(error_type=type(error).__name__,error=str(error));raise
finally:
    if server is not None:server.shutdown();server.server_close();worker.join()
    connections.close_all()
    if config is not None:teardown_databases(config,verbosity=0);result['database_removed']=True
    teardown_test_environment();result['check_count']=len(checks)
    (root/'django-results.json').write_text(json.dumps(result,indent=2)+'\n');print(json.dumps(result))
