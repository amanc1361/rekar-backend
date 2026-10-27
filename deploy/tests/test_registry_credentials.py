"""Exercise workflow shell blocks with concurrent, isolated fake registry logins.

python3 deploy/tests/test_registry_credentials.py [workflow.yml ...]
No registry access, real credentials, or real Docker mutations are performed.
"""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
import unittest

WORKFLOWS = [Path(p).resolve() for p in sys.argv[1:]] or [Path(__file__).resolve().parents[2] / '.github/workflows/deploy.yml']
sys.argv = sys.argv[:1]


class RegistryCredentialsTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        (self.root / 'bin').mkdir()
        (self.root / 'runner-temp').mkdir()
        self.shared = self.root / 'shared-config'
        self.shared.mkdir()
        self.sentinel = '{"auths":{"other-registry":{"auth":"fixture-only"}}}'
        (self.shared / 'config.json').write_text(self.sentinel)
        docker = self.root / 'bin/docker'
        docker.write_text('''#!/usr/bin/env python3
import json,os,pathlib,sys
root=pathlib.Path(os.environ['TEST_ROOT'])
config=pathlib.Path(os.environ.get('DOCKER_CONFIG', str(root/'shared-config')))
p=config/'config.json'
component=os.environ['JOB_COMPONENT']
if sys.argv[1]=='login':
 token=sys.stdin.read()
 if os.environ.get('LOGIN_FAIL'):sys.exit(17)
 config.mkdir(parents=True,exist_ok=True)
 p.write_text(json.dumps({'token':token}))
elif sys.argv[1]=='pull':
 if not p.exists() or json.loads(p.read_text()).get('token')!='fixture-'+component:sys.exit(31)
 (root/('pulled-'+component)).touch()
elif sys.argv[1]=='logout':
 if p.exists():p.unlink()
 (root/('logout-'+component)).touch()
else:sys.exit(32)
''')
        docker.chmod(0o755)
        self.deploy = self.root / 'deploy.sh'
        self.deploy.write_text('''#!/usr/bin/env bash
set -euo pipefail
component="$1"
if [[ "$component" == frontend ]]; then touch "$TEST_ROOT/frontend-waiting"; fi
exec 9>"$TEST_ROOT/deploy.lock"
flock 9
if [[ "${CONCURRENT:-}" == 1 && "$component" == frontend ]]; then
  while [[ ! -f "$TEST_ROOT/logout-api" ]]; do sleep 0.02; done
fi
docker pull "$component"
if [[ "${CONCURRENT:-}" == 1 && "$component" == api ]]; then
  while [[ ! -f "$TEST_ROOT/frontend-waiting" ]]; do sleep 0.02; done
fi
if [[ "${DEPLOY_FAIL:-}" == 1 ]]; then exit 23; fi
''')
        self.deploy.chmod(0o755)

    def script(self, workflow, component):
        source = workflow.read_text()
        match = re.search(r'- name: Deploy with isolated registry credentials\n(?P<step>.*?)(?=\n      - |\Z)', source, re.S)
        self.assertIsNotNone(match, f'{workflow}: isolated deployment step missing')
        run = re.search(r'        run: \|\n(.*)', match['step'], re.S)[1]
        script = '\n'.join(line[10:] for line in run.splitlines())
        script = re.sub(r'/opt/rekar/deploy/deploy.sh (api|frontend)', f'"{self.deploy}" {component}', script)
        script = script.replace('${{ needs.build.outputs.tag }}', 'fixture-tag')
        subprocess.run(['bash', '-n'], input=script, text=True, check=True)
        return script

    def start(self, workflow, component, **extra):
        env = dict(os.environ, PATH=str(self.root/'bin')+os.pathsep+os.environ['PATH'],
                   TEST_ROOT=str(self.root), RUNNER_TEMP=str(self.root/'runner-temp'),
                   GHCR_USER='fixture-user', GHCR_TOKEN='fixture-'+component,
                   JOB_COMPONENT=component, **extra)
        env.pop('DOCKER_CONFIG', None)
        return subprocess.Popen(['bash', '-c', self.script(workflow, component)], env=env,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)

    def finished(self, process, expected=0):
        try:
            stdout, stderr = process.communicate(timeout=15)
        except subprocess.TimeoutExpired:
            process.kill()
            process.communicate()
            self.fail('workflow shell timed out')
        self.assertEqual(process.returncode, expected, stdout+stderr)

    def assert_clean(self):
        self.assertEqual((self.shared/'config.json').read_text(), self.sentinel)
        self.assertEqual(list((self.root/'runner-temp').iterdir()), [])

    def test_concurrent_deployments_do_not_log_each_other_out(self):
        backend = next((w for w in WORKFLOWS if 'backend' in str(w)), WORKFLOWS[0])
        frontend = next((w for w in WORKFLOWS if 'frontend' in str(w)), WORKFLOWS[0])
        first = self.start(backend, 'api', CONCURRENT='1')
        self.addCleanup(lambda: first.poll() is None and first.kill())
        deadline = time.monotonic()+10
        while not (self.root/'pulled-api').exists() and time.monotonic()<deadline:
            time.sleep(.02)
        self.assertTrue((self.root/'pulled-api').exists())
        second = self.start(frontend, 'frontend', CONCURRENT='1')
        self.addCleanup(lambda: second.poll() is None and second.kill())
        self.finished(first)
        self.finished(second)
        self.assertTrue((self.root/'pulled-frontend').exists())
        self.assert_clean()

    def test_cleanup_after_success_and_failures(self):
        for workflow in WORKFLOWS:
            for flags, status in [({}, 0), ({'DEPLOY_FAIL':'1'}, 23), ({'LOGIN_FAIL':'1'}, 17)]:
                with self.subTest(workflow=workflow.name, flags=flags):
                    self.finished(self.start(workflow, 'api', **flags), status)
                    self.assert_clean()


if __name__ == '__main__':
    unittest.main(verbosity=2)
