#!/usr/bin/env python3
"""Exercise the actual recording planner with fictional inputs and request traps."""
import argparse
import copy
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import stat
import subprocess
import tempfile
import threading

parser = argparse.ArgumentParser()
parser.add_argument('--binary', required=True, type=Path)
parser.add_argument('--output', required=True, type=Path)
args = parser.parse_args()
binary = args.binary.resolve()
if args.output.exists():
    raise SystemExit('Receipt output must be new')
checks = []
requests = []


def check(label, condition):
    if not condition:
        raise AssertionError(label)
    checks.append(label)


class Trap(BaseHTTPRequestHandler):
    def respond(self):
        requests.append(self.command)
        self.send_response(418)
        self.end_headers()
    do_GET = do_POST = do_HEAD = do_PUT = do_PATCH = do_DELETE = respond

    def log_message(self, *_):
        pass


server = ThreadingHTTPServer(('127.0.0.1', 0), Trap)
thread = threading.Thread(target=server.serve_forever, daemon=True)
thread.start()
result = {'scope': 'Compiled CLI; fictional local JSON and HTTP traps only; no actual Datatracker or media',
          'binary_sha256': hashlib.sha256(binary.read_bytes()).hexdigest(), 'checks': checks}
try:
    with tempfile.TemporaryDirectory(prefix='dtmap-recording-cli-') as temporary:
        root = Path(temporary)
        source = root / 'source'
        source.mkdir(mode=0o700)
        home = root / 'home'
        home.mkdir(mode=0o700)
        env = dict(os.environ, HOME=str(home), XDG_CONFIG_HOME=str(home / 'config'),
                   HTTP_PROXY='', HTTPS_PROXY='', ALL_PROXY='', NO_PROXY='*')
        origin = 'http://127.0.0.1:' + str(server.server_port)
        supplied = {'schema_version': 1, 'title': 'Fictional recording', 'url': origin + '/media/fictional.mp4?version=2',
                    'target': {'base_url': origin, 'group': 'cswg', 'meeting': 'mcp-fictional', 'session': '12'}}

        def input_file(name, data):
            path = source / (name + '.json')
            path.write_bytes(json.dumps(data, ensure_ascii=False).encode() if isinstance(data, dict) else data)
            path.chmod(0o600)
            return path

        def invoke(*command):
            return subprocess.run([str(binary), *map(str, command)], capture_output=True, text=True, env=env, timeout=10)

        def plan(path, out):
            return invoke('recording', 'plan', '--input', path, '--output-dir', out)

        path = input_file('intent', supplied)
        original = path.read_bytes()
        out = root / 'plan'
        previous_umask = os.umask(0)
        try:
            run = plan(path, out)
        finally:
            os.umask(previous_umask)
        check('compiled command succeeds', run.returncode == 0)
        paths = json.loads(run.stdout)
        document = Path(paths['plan_json'])
        report = Path(paths['plan_markdown'])
        saved = json.loads(document.read_text())
        check('recording-specific operation and create intent', saved['operation'] == 'recording-reference-plan' and saved['proposed_action'] == 'create-recording-reference')
        check('exact title and URL preserved', saved['form_fields'] == {'title': supplied['title'], 'url': supplied['url']})
        check('explicit target preserved', saved['target'] == supplied['target'])
        check('correct existing form route planned', saved['form_route'] == '/meeting/mcp-fictional/session/12/recordings')
        check('JSON intent hash bound, not a media hash', saved['source_file']['sha256'] == hashlib.sha256(original).hexdigest() and saved['source_file']['bytes'] == len(original))
        flags = ['target_verified_online', 'authenticated', 'actor_verified', 'permissions_checked', 'lifecycle_checked',
                 'media_verified', 'team_approval_verified', 'server_mutation_attempted', 'creation_implemented', 'eligible_for_submission']
        check('authority/media/execution flags stay false', all(saved[k] is False for k in flags))
        check('input validation does not remove blockers', saved['input_validated'] and len(saved['blockers']) >= 4)
        check('only private result paths emitted', supplied['url'] not in run.stdout and supplied['title'] not in run.stdout)
        check('source bytes unchanged', path.read_bytes() == original)
        check('output pair private even with permissive umask', stat.S_IMODE(out.stat().st_mode) == 0o700 and all(stat.S_IMODE(p.stat().st_mode) == 0o600 for p in [document, report]))
        check('existing output refused', plan(path, out).returncode == 3)
        check('input directory output refused', plan(path, source / 'nested').returncode == 3 and not (source / 'nested').exists())
        alias = root / 'alias'
        alias.symlink_to(source, target_is_directory=True)
        check('symlink output cannot bypass source boundary', plan(path, alias / 'nested').returncode == 3 and not (source / 'nested').exists())
        source_alias = root / 'source-alias.json'
        source_alias.symlink_to(path)
        run = plan(source_alias, root / 'alias-plan')
        check('source alias binds canonical actual file', run.returncode == 0 and json.loads(Path(json.loads(run.stdout)['plan_json']).read_text())['source_file']['path'] == str(path))
        run = plan(path, root / 'second-plan')
        check('unchanged input produces deterministic plan', run.returncode == 0 and Path(json.loads(run.stdout)['plan_json']).read_bytes() == document.read_bytes())

        invalid = [
            ('title absent', 'title', ''), ('title untrimmed', 'title', ' title '),
            ('title control', 'title', 'bad\ntext'), ('title too long', 'title', 'é' * 256),
            ('URL absent', 'url', ''), ('missing scheme', 'url', 'media.invalid/a.mp4'),
            ('FTP', 'url', 'ftp://media.invalid/a.mp4'), ('JavaScript', 'url', 'javascript:alert(1)'),
            ('userinfo', 'url', 'https://u:PRIVATE_SENTINEL@media.invalid/a.mp4'),
            ('raw controls', 'url', supplied['url'] + '\t'), ('encoded controls', 'url', origin + '/a?x=%0d%0a'),
            ('URL too long', 'url', origin + '/' + 'x' * 201),
        ]
        for index, (label, key, value) in enumerate(invalid):
            data = copy.deepcopy(supplied)
            data[key] = value
            run = plan(input_file('bad-value-' + str(index), data), root / ('bad-value-' + str(index)))
            check('reject ' + label, run.returncode == 2 and not run.stdout and 'PRIVATE_SENTINEL' not in run.stderr)
        for index, (key, value) in enumerate([
            ('base_url', ''), ('base_url', 'https://remote.invalid'), ('base_url', origin + '/path'),
            ('base_url', origin + '?x=1'), ('base_url', 'http://localhost:'),
            ('group', ''), ('group', '../other'), ('meeting', ''), ('meeting', '../other'), ('session', '0'), ('session', '012'),
        ]):
            data = copy.deepcopy(supplied)
            data['target'][key] = value
            check('reject invalid explicit target ' + str(index), plan(input_file('bad-target-' + str(index), data), root / ('bad-target-' + str(index))).returncode == 2)
        for index, raw in enumerate([
            b'[]', original + original, original[:-1] + b',"title":"duplicate"}',
            original[:-1] + b',"password":"PRIVATE_SENTINEL"}', b'{"title":"\xff"}', b' ' * (32768 + 1),
        ]):
            run = plan(input_file('bad-json-' + str(index), raw), root / ('bad-json-' + str(index)))
            check('reject invalid/duplicate/unknown/bounded JSON ' + str(index), run.returncode == 2 and 'PRIVATE_SENTINEL' not in run.stderr)
        for index, command in enumerate([
            ['recording'], ['recording', 'create'], ['recording', 'upload'],
            ['recording', 'plan'], ['recording', 'plan', '--input', path],
            ['recording', 'plan', '--input', path, '--output-dir', root / 'auth', '--cookie-jar', root / 'private.cookies'],
            ['recording', 'plan', '--input', path, '--output-dir', root / 'confirm', '--confirm-upload'],
        ]):
            check('refuse unsupported/incomplete command ' + str(index), invoke(*command).returncode == 2)
        for command in [['recording', '--help'], ['recording', 'plan', '--help']]:
            check('help succeeds without input or output', invoke(*command).returncode == 0)
        jar = root / 'private.cookies'
        jar.write_text('# Netscape HTTP Cookie File\n127.0.0.1\tFALSE\t/\tFALSE\t2147483647\tsessionid\tfictional\n')
        jar.chmod(0o600)
        run = invoke('upload', '--plan', document, '--cookie-jar', jar, '--confirm-upload')
        result['slide_upload_refusal'] = {'exit_code': run.returncode, 'reason': run.stderr.strip()}
        check('slide uploader rejects recording schema before submission', run.returncode == 4 and run.stderr.strip() == 'cannot read a valid tool-generated plan')
        run = invoke('minutes', 'upload', '--preflight', document, '--cookie-jar', jar, '--confirm-upload')
        result['minutes_upload_refusal'] = {'exit_code': run.returncode, 'reason': run.stderr.strip()}
        check('Minutes uploader rejects recording plan', run.returncode == 2 and run.stderr.strip() == 'operation state is invalid or changed while reading')
        check('write refusals leave no attempt or result files', {p.name for p in out.iterdir()} == {'recording-plan.json', 'recording-plan.md'})
        check('Datatracker and media traps observed zero requests', not requests)
        check('original input still unchanged', path.read_bytes() == original)
        result.update(successful=True, http_requests=len(requests), credentials_sent=False)
except Exception as error:
    result.update(successful=False, error_type=type(error).__name__, error=str(error))
    raise
finally:
    server.shutdown()
    server.server_close()
    thread.join()
    result['check_count'] = len(checks)
    result['temporary_fixture_removed'] = True
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps({'successful': result.get('successful'), 'checks': len(checks), 'http_requests': len(requests)}))
