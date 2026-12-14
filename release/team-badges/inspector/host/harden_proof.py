#!/usr/bin/env python3
"""Host-hardening proof for the inspector VM. Synthetic fixtures only, no trust keys.

Subcommands (run in the VM with the supervisor venv python):
  root        root: real decode+render via runtime_proof.main() with an inline container observer
  observe     root, background: record every managed container until --stop-file appears
  supervisor  as ryoku-supervisor: real Supervisor.process() through the sudo-delegated launcher,
              one hostile decode, and delegation probes that must be refused
  egress      as ryoku-supervisor: DNS/HTTPS to Cloudflare must work, everything else must not

--source is a directory holding runtime_proof.py, fixtures.py, policy.py and supervisor.py
matching the pinned worker image. Output is JSON evidence; nothing here is a clean verdict.
"""
import argparse
import errno
import hashlib
import json
import os
from pathlib import Path
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time

LAUNCHER = '/usr/local/sbin/ryoku-inspector-run'
STATE = Path('/var/lib/ryoku-inspector/incoming')


def write(path, doc):
    Path(path).write_text(json.dumps(doc, indent=2, sort_keys=True) + '\n')


class Observer:
    """Samples managed containers: runtime, isolation flags, sandbox process and cgroup peaks."""

    def __init__(self, image):
        self.image = image
        self.containers = {}
        self.stop = threading.Event()
        self.thread = threading.Thread(target=self.run, daemon=True)

    def sample(self):
        ids = subprocess.check_output(['docker', 'ps', '-q', '--filter', 'label=ryoku.inspector.managed=true'], text=True).split()
        for ident in ids:
            try:
                info = json.loads(subprocess.check_output(['docker', 'inspect', ident], stderr=subprocess.DEVNULL))[0]
            except subprocess.CalledProcessError:
                continue
            host = info['HostConfig']
            item = self.containers.setdefault(info['Id'], {
                'name': info['Name'].lstrip('/'), 'image': info['Image'], 'imageAllowed': info['Image'] == self.image,
                'args': info['Args'], 'runtime': host['Runtime'], 'networkMode': host['NetworkMode'],
                'readonlyRootfs': host['ReadonlyRootfs'], 'privileged': host['Privileged'], 'capDrop': host['CapDrop'],
                'capAdd': host['CapAdd'], 'securityOpt': host['SecurityOpt'], 'user': info['Config']['User'],
                'memoryBytes': host['Memory'], 'memorySwapBytes': host['MemorySwap'], 'nanoCpus': host['NanoCpus'],
                'pidsLimit': host['PidsLimit'], 'tmpfs': host['Tmpfs'], 'shmSize': host['ShmSize'],
                'ulimits': host['Ulimits'], 'mounts': [{k: m[k] for k in ('Type', 'Destination', 'RW')} for m in info['Mounts']],
                'samples': 0, 'sandboxProcess': None, 'observedMemoryPeakBytes': 0, 'observedPidsPeak': 0})
            pid = info['State']['Pid']
            if not pid:
                continue
            try:
                argv = Path(f'/proc/{pid}/cmdline').read_bytes().split(b'\0')
                item['sandboxProcess'] = {'exe': os.readlink(f'/proc/{pid}/exe'), 'argv0': argv[0].decode(errors='replace'),
                                          'isGvisorSandbox': b'runsc-sandbox' in argv[0] or any(a == b'boot' for a in argv[:8])}
                suffix = next(line[3:] for line in Path(f'/proc/{pid}/cgroup').read_text().splitlines() if line.startswith('0::'))
                base = Path('/sys/fs/cgroup') / suffix.lstrip('/')
                item['cgroup'] = suffix
                item['observedMemoryPeakBytes'] = max(item['observedMemoryPeakBytes'], int((base / 'memory.peak').read_text()))
                item['memoryMaxCgroup'] = (base / 'memory.max').read_text().strip()
                if (base / 'pids.peak').exists():
                    item['observedPidsPeak'] = max(item['observedPidsPeak'], int((base / 'pids.peak').read_text()))
                item['samples'] += 1
            except (FileNotFoundError, ProcessLookupError, StopIteration, PermissionError):
                pass

    def run(self):
        while not self.stop.is_set():
            try:
                self.sample()
            except subprocess.CalledProcessError:
                pass
            self.stop.wait(.3)

    def __enter__(self):
        self.thread.start()
        return self

    def __exit__(self, *_):
        self.stop.set()
        self.thread.join(timeout=10)

    def summary(self):
        rows = list(self.containers.values())
        return {'containersObserved': len(rows), 'allRunsc': bool(rows) and all(r['runtime'] == 'runsc' for r in rows),
                'allGvisorSandboxProcess': bool(rows) and all((r['sandboxProcess'] or {}).get('isGvisorSandbox') for r in rows if r['samples']),
                'allNetworkNone': all(r['networkMode'] == 'none' for r in rows), 'allReadonly': all(r['readonlyRootfs'] for r in rows),
                'noPrivileged': not any(r['privileged'] for r in rows), 'containers': rows}


def timed_stages(supervisor, runtime_proof):
    stages = []
    original = supervisor.run_container

    def timed(config, input_path, stage, kind, cancel):
        started = time.monotonic()
        row = {'stage': stage, 'kind': kind, 'inputSha256': hashlib.sha256(input_path.read_bytes()).hexdigest()}
        try:
            result = original(config, input_path, stage, kind, cancel)
            row['result'] = 'returned-validated-framing'
            row['exitStatus'] = 0
            return result
        except supervisor.ContainerFailure as error:
            row['result'] = 'ContainerFailure'
            row['exitStatus'] = error.status
            row['stderrTail'] = error.stderr[-400:].decode(errors='replace')
            raise
        except Exception as error:
            row['result'] = type(error).__name__
            row['reason'] = str(error)
            raise
        finally:
            row['elapsedSeconds'] = round(time.monotonic() - started, 6)
            stages.append(row)

    supervisor.run_container = timed
    runtime_proof.run_container = timed
    return stages


def import_source(source):
    sys.path.insert(0, str(source))
    import runtime_proof
    import supervisor
    return runtime_proof, supervisor


def cmd_root(args):
    assert os.geteuid() == 0
    runtime_proof, supervisor = import_source(args.source)
    stages = timed_stages(supervisor, runtime_proof)
    facts = {'mode': 'root-runtime-proof', 'transport': 'fixture-only-not-HTTP-proof', 'image': args.image,
             'rendererManifestSha': args.renderer_manifest_sha, 'runscVersion': subprocess.check_output(['runsc', '--version'], text=True).splitlines()[0],
             'dockerDefaultRuntime': subprocess.check_output(['docker', 'info', '--format', '{{.DefaultRuntime}}'], text=True).strip(),
             'stages': stages}
    sys.argv = ['runtime_proof.py', '--image', args.image, '--renderer-manifest-sha', args.renderer_manifest_sha, '--out', str(args.out), '--include-hostile']
    if args.capacity:
        sys.argv.append('--capacity')
    started = time.monotonic()
    with Observer(args.image) as observer:
        try:
            runtime_proof.main()
            facts['result'] = 'passed'
        except BaseException as error:
            facts['result'] = 'failed'
            facts['failure'] = {'type': type(error).__name__, 'reason': str(error)}
        facts['elapsedSeconds'] = round(time.monotonic() - started, 6)
    facts['observer'] = observer.summary()
    proof = args.out / 'runtime-proof.json'
    facts['runtimeProof'] = json.loads(proof.read_text()) if proof.exists() else None
    write(str(args.out) + '-harden.json', facts)
    print(json.dumps({'result': facts['result'], 'stages': len(stages), 'containers': facts['observer']['containersObserved'],
                      'allRunsc': facts['observer']['allRunsc'], 'elapsed': facts['elapsedSeconds'], 'failure': facts.get('failure'), 'lastStage': stages[-1:]}))
    return 0 if facts['result'] == 'passed' else 1


def cmd_observe(args):
    assert os.geteuid() == 0
    with Observer(args.image) as observer:
        while not args.stop_file.exists():
            time.sleep(.3)
    write(args.out, observer.summary())


def run(argv, timeout=30):
    started = time.monotonic()
    p = subprocess.run(argv, stdin=subprocess.DEVNULL, capture_output=True, timeout=timeout,
                       env={'PATH': '/usr/sbin:/usr/bin:/sbin:/bin', 'HOME': '/nonexistent', 'LANG': 'C.UTF-8'})
    return {'argv': argv, 'exitStatus': p.returncode, 'stderrTail': p.stderr[-300:].decode(errors='replace').strip(),
            'stdoutBytes': len(p.stdout), 'elapsedSeconds': round(time.monotonic() - started, 3)}


def cmd_supervisor(args):
    runtime_proof, supervisor = import_source(args.source)
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
    from fixtures import fixtures, signed_submission
    stages = timed_stages(supervisor, runtime_proof)
    me = os.geteuid()
    facts = {'mode': 'supervisor-user', 'uid': me, 'user': subprocess.check_output(['id', '-un'], text=True).strip(),
             'groups': subprocess.check_output(['id', '-nG'], text=True).split(), 'stages': stages, 'jobs': [], 'refusals': []}
    config = {'launcher': LAUNCHER, 'image': args.image, 'rendererManifestSha': args.renderer_manifest_sha,
              'audience': args.audience, 'keyId': 'synthetic-runtime-proof'}
    inputs = fixtures()
    args.out.mkdir(parents=True, exist_ok=True, mode=0o700)
    for name in ('valid-design', 'valid-hero-webp'):
        kind = 'hero' if 'hero' in name else 'design'
        out = args.out / name
        out.mkdir(mode=0o700)
        worker = supervisor.Supervisor.__new__(supervisor.Supervisor)
        worker.config = config
        worker.state = STATE
        worker.stop = threading.Event()
        worker.key = Ed25519PrivateKey.from_private_bytes(bytes(reversed(range(32))))
        transport = runtime_proof.FixtureTransport(inputs[name], out, worker.key.public_key(), kind)
        worker.gate = transport
        job = {'jobId': '00000000-0000-4000-8000-000000000001', 'lease': 'runtime-proof-only-lease-000000000001',
               'inputPath': '/internal/inspection/00000000-0000-4000-8000-000000000001/input',
               'manifest': signed_submission(inputs[name], kind, audience=args.audience), 'expiresAt': int(time.time()) + 600}
        started = time.monotonic()
        row = {'fixture': name, 'kind': kind}
        try:
            worker.process(job)
            row['certified'] = transport.result is not None and not transport.failures
            row['moderation'] = transport.result and transport.result['moderation']
            row['posterSha256'] = transport.result and transport.result['posterSha']
        except Exception as error:
            row['certified'] = False
            row['error'] = f'{type(error).__name__}: {error}'
        row['elapsedSeconds'] = round(time.monotonic() - started, 6)
        facts['jobs'].append(row)
    with tempfile.TemporaryDirectory(prefix='inspection-', dir=STATE) as directory:
        path = Path(directory) / 'original.zip'
        hostile = next(n for n in inputs if n.startswith('hostile-'))
        path.write_bytes(inputs[hostile])
        path.chmod(0o600)
        try:
            supervisor.run_container(config, path, 'decode', 'design', threading.Event())
            facts['hostile'] = {'fixture': hostile, 'rejected': False}
        except ValueError as error:
            facts['hostile'] = {'fixture': hostile, 'rejected': True, 'reason': type(error).__name__}
        # Delegation must refuse anything outside the worker contract.
        other = subprocess.check_output(['sh', '-c', 'echo sha256:$(printf x | sha256sum | cut -c1-64)'], text=True).strip()
        worker_args = ['/usr/local/bin/python', '/opt/ryoku-inspector/worker.py', 'decode', '--kind', 'design']
        cases = {
            'image-not-allowlisted': [LAUNCHER, '--renderer', args.foreign_image, str(path)] + worker_args,
            'unknown-image-id': [LAUNCHER, '--renderer', other, str(path)] + worker_args,
            'shell-command': [LAUNCHER, '--renderer', args.image, str(path), '/bin/sh', '-c', 'id'],
            'path-outside-contract': [LAUNCHER, '--renderer', args.image, str(STATE / 'x.zip')] + worker_args,
            'media-profile': [LAUNCHER, args.image, str(path)] + worker_args,
            'sudo-anything-else': ['sudo', '-n', '/usr/bin/id'],
            'sudo-shell': ['sudo', '-n', '-s'],
            'docker-socket': ['docker', 'ps'],
        }
        for label, argv in cases.items():
            row = run(argv)
            row['case'] = label
            row['refused'] = row['exitStatus'] != 0 and row['stdoutBytes'] == 0
            facts['refusals'].append(row)
    facts['result'] = 'passed' if all(j['certified'] for j in facts['jobs']) and facts['hostile']['rejected'] and all(r['refused'] for r in facts['refusals']) else 'failed'
    write(args.out / 'supervisor-proof.json', facts)
    print(json.dumps({'result': facts['result'], 'jobs': [(j['fixture'], j['certified']) for j in facts['jobs']], 'refusals': [(r['case'], r['exitStatus']) for r in facts['refusals']]}))
    return 0 if facts['result'] == 'passed' else 1


def probe_tcp(family, address, port, timeout=4):
    started = time.monotonic()
    s = socket.socket(family, socket.SOCK_STREAM)
    s.settimeout(timeout)
    try:
        s.connect((address, port))
        outcome = 'connected'
    except socket.timeout:
        outcome = 'timeout'
    except OSError as error:
        outcome = errno.errorcode.get(error.errno, str(error.errno))
    finally:
        s.close()
    return {'target': f'{address}:{port}/tcp', 'outcome': outcome, 'elapsedSeconds': round(time.monotonic() - started, 3)}


def probe_udp_dns(address, timeout=4):
    started = time.monotonic()
    query = bytes.fromhex('abcd01000001000000000000') + b'\x07example\x03com\x00\x00\x01\x00\x01'
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.settimeout(timeout)
    try:
        s.sendto(query, (address, 53))
        s.recvfrom(512)
        outcome = 'answered'
    except socket.timeout:
        outcome = 'timeout'
    except OSError as error:
        outcome = errno.errorcode.get(error.errno, str(error.errno))
    finally:
        s.close()
    return {'target': f'{address}:53/udp', 'outcome': outcome, 'elapsedSeconds': round(time.monotonic() - started, 3)}


def cmd_egress(args):
    facts = {'mode': 'egress', 'uid': os.geteuid(), 'user': subprocess.check_output(['id', '-un'], text=True).strip(), 'allowed': [], 'denied': []}
    try:
        addresses = sorted({a[4][0] for a in socket.getaddrinfo(args.cloudflare_host, 443, socket.AF_INET, socket.SOCK_STREAM)})
        facts['allowed'].append({'target': f'{args.cloudflare_host} via configured resolver', 'outcome': 'resolved', 'addresses': addresses})
    except OSError as error:
        addresses = []
        facts['allowed'].append({'target': f'{args.cloudflare_host} via configured resolver', 'outcome': f'error {error}'})
    if addresses:
        facts['allowed'].append(probe_tcp(socket.AF_INET, addresses[0], 443))
        started = time.monotonic()
        try:
            context = ssl.create_default_context()
            with socket.create_connection((args.cloudflare_host, 443), timeout=6) as raw, context.wrap_socket(raw, server_hostname=args.cloudflare_host) as tls:
                tls.sendall(f'HEAD / HTTP/1.1\r\nHost: {args.cloudflare_host}\r\nConnection: close\r\n\r\n'.encode())
                status = tls.recv(64).split(b'\r\n', 1)[0].decode(errors='replace')
            facts['allowed'].append({'target': f'https://{args.cloudflare_host}/', 'outcome': 'https', 'status': status, 'elapsedSeconds': round(time.monotonic() - started, 3)})
        except OSError as error:
            facts['allowed'].append({'target': f'https://{args.cloudflare_host}/', 'outcome': f'error {error}'})
        facts['denied'].append(probe_tcp(socket.AF_INET, addresses[0], 80) | {'note': 'Cloudflare address, non-443 port'})
    for address, port, note in (('8.8.8.8', 443, 'non-Cloudflare public IP'), ('9.9.9.9', 443, 'non-Cloudflare public IP'),
                                ('169.254.169.254', 80, 'cloud metadata'), ('147.93.128.1', 80, 'provider gateway / LAN'),
                                ('10.0.0.1', 80, 'RFC1918'), ('192.168.110.8', 22, 'Ally LAN address'), ('127.0.0.1', 22, 'loopback sshd')):
        facts['denied'].append(probe_tcp(socket.AF_INET, address, port) | {'note': note})
    facts['denied'].append(probe_udp_dns('9.9.9.9') | {'note': 'direct DNS bypassing the configured resolver'})
    facts['denied'].append(probe_udp_dns('195.179.224.53') | {'note': 'provider upstream DNS, only the local stub is allowed'})
    try:
        facts['denied'].append(probe_tcp(socket.AF_INET6, '2001:4860:4860::8888', 443) | {'note': 'non-Cloudflare IPv6'})
    except OSError as error:
        facts['denied'].append({'target': '[2001:4860:4860::8888]:443/tcp', 'outcome': f'error {error}'})
    blocked = {'EPERM', 'EACCES', 'timeout', 'ENETUNREACH', 'EHOSTUNREACH'}
    facts['allAllowedReached'] = any(r.get('outcome') == 'https' for r in facts['allowed'])
    facts['allDeniedBlocked'] = all(r['outcome'] in blocked for r in facts['denied'])
    write(args.out, facts)
    print(json.dumps({'allowed': [(r['target'], r['outcome']) for r in facts['allowed']], 'denied': [(r['target'], r['outcome']) for r in facts['denied']]}))


def sh(argv):
    try:
        p = subprocess.run(argv, capture_output=True, text=True)
    except FileNotFoundError:
        return {'argv': argv, 'exitStatus': 127, 'stdout': ''}
    return {'argv': argv, 'exitStatus': p.returncode, 'stdout': p.stdout.strip()}


def cmd_hostfacts(args):
    """Root: secret-free host state plus firewall drop evidence since --since."""
    assert os.geteuid() == 0
    drops = {}
    log = subprocess.run(['journalctl', '-k', '--since', args.since, '-o', 'cat', '--no-pager', '--grep', 'ryoku-supervisor-egress-drop'], capture_output=True, text=True).stdout
    for line in log.splitlines():
        fields = dict(f.split('=', 1) for f in line.split() if '=' in f)
        key = f"{fields.get('DST')}:{fields.get('DPT', '-')}/{fields.get('PROTO')}"
        drops[key] = drops.get(key, 0) + 1
    facts = {
        'bootId': Path('/proc/sys/kernel/random/boot_id').read_text().strip(),
        'uptimeSeconds': float(Path('/proc/uptime').read_text().split()[0]),
        'kernel': os.uname().release,
        'failedUnits': sh(['systemctl', '--failed', '--no-legend', '--plain']),
        'systemState': sh(['systemctl', 'is-system-running']),
        'units': {u: sh(['systemctl', 'is-active', u])['stdout'] + '/' + sh(['systemctl', 'is-enabled', u])['stdout'] for u in (
            'docker.service', 'ryoku-inspector-firewall.service', 'var-lib-ryoku\\x2dinspector-incoming.mount', 'ryoku-inspector-supervisor.service',
            'ufw.service', 'auditd.service', 'unattended-upgrades.service', 'apt-daily-upgrade.timer', 'systemd-networkd-wait-online.service',
            'cloud-init.service', 'cloud-init-local.service', 'ssh.service')},
        'cloudInitDisabled': Path('/etc/cloud/cloud-init.disabled').exists(),
        'networkd': sh(['networkctl', 'list', '--no-legend']),
        'docker': json.loads(subprocess.check_output(['docker', 'info', '--format', '{"defaultRuntime":{{json .DefaultRuntime}},"runtimes":{{json .Runtimes}},"security":{{json .SecurityOptions}},"version":{{json .ServerVersion}}}'])),
        'runsc': sh(['runsc', '--version'])['stdout'].splitlines()[:1],
        'firewallTable': sh(['nft', 'list', 'table', 'inet', 'ryoku_inspector'])['stdout'],
        'ufw': sh(['ufw', 'status', 'verbose'])['stdout'],
        'listening': sh(['ss', '-H', '-lntup'])['stdout'],
        'sshd': [l for l in sh(['sshd', '-T'])['stdout'].splitlines() if l.split(' ')[0] in (
            'permitrootlogin', 'passwordauthentication', 'kbdinteractiveauthentication', 'pubkeyauthentication',
            'authenticationmethods', 'allowusers', 'disableforwarding', 'allowtcpforwarding', 'x11forwarding', 'permittunnel')],
        'supervisorUser': sh(['id', 'ryoku-supervisor'])['stdout'], 'supervisorShell': sh(['getent', 'passwd', 'ryoku-supervisor'])['stdout'].split(':')[-1],
        'supervisorSudo': sh(['sudo', '-l', '-U', 'ryoku-supervisor'])['stdout'].splitlines()[-1:],
        'incomingMount': sh(['findmnt', '-n', '-o', 'SOURCE,FSTYPE,OPTIONS,SIZE', '/var/lib/ryoku-inspector/incoming'])['stdout'],
        'journald': sh(['journalctl', '--disk-usage'])['stdout'], 'persistentJournal': Path('/var/log/journal').is_dir(),
        'auditRules': sh(['auditctl', '-l'])['stdout'].splitlines(),
        'unattended': [l for l in sh(['apt-config', 'dump'])['stdout'].splitlines() if 'Unattended-Upgrade::Automatic-Reboot' in l or 'Origins-Pattern' in l],
        'upgradeTimer': sh(['systemctl', 'list-timers', 'apt-daily-upgrade.timer', '--no-legend'])['stdout'],
        'launcherSha256': hashlib.sha256(Path(LAUNCHER).read_bytes()).hexdigest(),
        'supervisorEgressDropLog': {'since': args.since, 'byDestination': drops,
                                    'counter': [l.strip() for l in sh(['nft', 'list', 'chain', 'inet', 'ryoku_inspector', 'supervisor_egress'])['stdout'].splitlines() if 'counter' in l]},
    }
    write(args.out, facts)
    print(json.dumps({'failedUnits': facts['failedUnits']['stdout'], 'systemState': facts['systemState']['stdout'], 'drops': drops}))


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='cmd', required=True)
    p = sub.add_parser('root')
    p.add_argument('--source', type=Path, required=True)
    p.add_argument('--image', required=True)
    p.add_argument('--renderer-manifest-sha', required=True)
    p.add_argument('--out', type=Path, required=True)
    p.add_argument('--capacity', action='store_true')
    p = sub.add_parser('observe')
    p.add_argument('--image', required=True)
    p.add_argument('--stop-file', type=Path, required=True)
    p.add_argument('--out', type=Path, required=True)
    p = sub.add_parser('supervisor')
    p.add_argument('--source', type=Path, required=True)
    p.add_argument('--image', required=True)
    p.add_argument('--foreign-image', required=True)
    p.add_argument('--audience', default='https://cards.ryoku.dev', help='submission audience; must match the synthetic config audience')
    p.add_argument('--renderer-manifest-sha', required=True)
    p.add_argument('--out', type=Path, required=True)
    p = sub.add_parser('egress')
    p.add_argument('--cloudflare-host', default='ryoku.dev')
    p.add_argument('--out', type=Path, required=True)
    p = sub.add_parser('hostfacts')
    p.add_argument('--since', required=True)
    p.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    return {'root': cmd_root, 'observe': cmd_observe, 'supervisor': cmd_supervisor, 'egress': cmd_egress, 'hostfacts': cmd_hostfacts}[args.cmd](args) or 0


if __name__ == '__main__':
    sys.exit(main())
