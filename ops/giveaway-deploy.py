#!/usr/bin/env python3
from contextlib import closing, contextmanager, ExitStack
import datetime
import fcntl
import hashlib
import io
import json
import os
from pathlib import Path, PurePosixPath
import pwd
import re
import runpy
import shutil
import signal
import socket
import secrets
import stat
import time
import sqlite3
import subprocess
import sys
import tarfile
import urllib.request

BASE = Path('/srv/giveaway-production')
SHA = re.compile(r'^[a-f0-9]{40}$')
GATEWAY_CONFIG = Path('/srv/property-preview/giveaway-production.conf')
SERVICE_UNIT = Path('/etc/systemd/system/giveaway.service')
WARM_UNIT = Path('/run/systemd/system/giveaway-warm.service')
RECEIVER_GUARD = 'giveaway-activation-writers-v1'
PUBLICATION_LOCK_TIMEOUT = 90.0
class PublicationCoordinationError(RuntimeError):
    pass


def validate_publication_service():
    """Inspect the loaded canonical web writer, not just a historical receipt."""
    try:
        props = dict(line.split('=', 1) for line in command('systemctl', 'show', 'giveaway.service',
                     '--property=MainPID,User,Group,EnvironmentFiles,ExecStart,WorkingDirectory').splitlines())
        pid = props.get('MainPID', '')
        if (not pid.isdigit() or pid == '0' or props.get('User') != 'giveaway' or props.get('Group') != 'giveaway'
                or props.get('WorkingDirectory') != str(BASE/'current')
                or '/etc/giveaway/production.env' not in props.get('EnvironmentFiles', '')
                or str(BASE/'current/giveaway')+' serve' not in props.get('ExecStart','')):
            raise ValueError('Loaded web writer differs')
        current = (BASE/'current').resolve(strict=True)
        manifest = json.loads((current/'release.json').read_text())
        if manifest.get('writer_protocol') != RECEIVER_GUARD:
            raise ValueError('Uncoordinated web writer')
        if hashlib.sha256(Path('/proc/'+pid+'/exe').read_bytes()).hexdigest() != manifest['binary_sha256']:
            raise ValueError('Running executable differs')
        values = environment(current)
        if values.get('GIVEAWAY_WRITER_LOCK') != str(BASE/'shared/publication.lock'):
            raise ValueError('Writer lock differs')
        actual = Path('/proc/'+pid+'/environ').read_bytes().split(b'\0')
        if ('GIVEAWAY_WRITER_LOCK='+values['GIVEAWAY_WRITER_LOCK']).encode() not in actual:
            raise ValueError('Loaded writer environment differs')
        probe(current)
    except (OSError, ValueError, KeyError, RuntimeError, subprocess.SubprocessError) as error:
        raise PublicationCoordinationError('Loaded writer coordination needs operator review') from error


def validate_publication_lock(fd):
    path = BASE / 'shared/publication.lock'
    try:
        current, opened = path.lstat(), os.fstat(fd)
        owner = pwd.getpwnam('giveaway')
        for info in (current, opened):
            if (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or
                    info.st_uid != owner.pw_uid or info.st_gid != owner.pw_gid or info.st_mode & 0o022):
                raise ValueError('Untrusted publication lock')
        if (current.st_dev, current.st_ino) != (opened.st_dev, opened.st_ino):
            raise ValueError('Publication lock changed')
    except (OSError, KeyError, ValueError) as error:
        raise PublicationCoordinationError('Existing application-owned publication lock required') from error


def open_publication_lock():
    # Never create/chown/truncate/unlink the application's lock, even as root.
    try:
        fd = os.open(BASE / 'shared/publication.lock', os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC)
    except OSError as error:
        raise PublicationCoordinationError('Existing application-owned publication lock required') from error
    try:
        validate_publication_lock(fd)
    except BaseException:
        os.close(fd)
        raise
    return fd


def publication_contract():
    validate_publication_service()
    fd = open_publication_lock()
    os.close(fd)
    return RECEIVER_GUARD


def require_no_maintenance_hold():
    try:
        (BASE / 'shared/deployment-maintenance.json').lstat()
    except FileNotFoundError:
        return
    raise PublicationCoordinationError('Existing deployment maintenance hold requires operator review')


def sync_shared_directory():
    fd = os.open(BASE / 'shared', os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC)
    try:os.fsync(fd)
    finally:os.close(fd)


def begin_writer_maintenance(commit):
    path = BASE / 'shared/deployment-maintenance.json'
    # Exclusive creation: a previous interrupted/failed deployment is never reset.
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW | os.O_CLOEXEC, 0o644)
    with os.fdopen(fd, 'w') as marker:
        json.dump({'commit': commit, 'guard': RECEIVER_GUARD}, marker)
        marker.flush();os.fsync(marker.fileno())
    sync_shared_directory()


def clear_writer_maintenance(commit):
    path = BASE / 'shared/deployment-maintenance.json'
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC)
    with os.fdopen(fd, 'rb') as marker:
        info = os.fstat(marker.fileno())
        if (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or info.st_uid != os.geteuid() or
                info.st_mode & 0o022 or info.st_size > 2048):
            raise RuntimeError('Untrusted deployment maintenance hold requires operator review')
        values = json.loads(marker.read(2049))
        current = path.lstat()
        if (values != {'commit': commit, 'guard': RECEIVER_GUARD} or
                (current.st_dev, current.st_ino) != (info.st_dev, info.st_ino)):
            raise RuntimeError('Deployment maintenance hold changed; operator review required')
        path.unlink()
        sync_shared_directory()


@contextmanager
def publication_guard():
    validate_publication_service()
    require_no_maintenance_hold()
    fd = open_publication_lock()
    try:
        deadline = time.monotonic() + PUBLICATION_LOCK_TIMEOUT
        while True:
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                break
            except BlockingIOError:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise PublicationCoordinationError('Active publication did not finish within the bounded wait')
                time.sleep(min(.1, remaining))
        # A service reload or lock replacement while waiting must fail closed.
        validate_publication_service()
        validate_publication_lock(fd)
        require_no_maintenance_hold()
        yield
    finally:
        os.close(fd)  # Closing releases the flock; the application-owned file stays intact.


@contextmanager
def activation_guard(commit):
    # One lock order: activation serialization, then the application's publication lock.
    with (BASE / 'incoming/activate.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        with ExitStack() as guards:
            try:
                guards.enter_context(publication_guard())
            except PublicationCoordinationError:
                receipt(commit, ok=False, stage='writer_coordination', requires_operator=True)
                raise
            yield  # Also held throughout exception recovery and the final health check.


def inspect_archive(data, commit):
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
        members = archive.getmembers()
        names = [m.name for m in members]
        if len(names) != len(set(names)) or len(names) > 500 or sum(m.size for m in members) > 150 * 1024 * 1024:
            raise ValueError('Invalid archive entries or size')
        for member in members:
            path = PurePosixPath(member.name)
            if not member.isfile() or path.is_absolute() or '..' in path.parts or any(p.startswith('.') for p in path.parts):
                raise ValueError('Only safe regular files are accepted')
            if member.name not in ('giveaway', 'release.json'):
                raise ValueError('Unexpected release file')
        if set(names) != {'giveaway','release.json'}:
            raise ValueError('Release files missing')
        manifest = json.loads(archive.extractfile('release.json').read(65537))
        binary = archive.extractfile('giveaway').read()
        if manifest.get('commit') != commit or hashlib.sha256(binary).hexdigest() != manifest.get('binary_sha256') or binary[:6] != b'\x7fELF\x02\x01' or binary[18:20] != b'\x3e\x00':
            raise ValueError('Release manifest mismatch')
        if manifest.get('writer_protocol') != RECEIVER_GUARD or not re.fullmatch(r'[a-f0-9]{64}',manifest.get('css_sha256','')) or not isinstance(manifest.get('css_bytes'),int):
            raise ValueError('Writer protocol or embedded asset proof missing')
        migrations = manifest.get('migrations')
        if not isinstance(migrations,list) or not migrations or any(not re.fullmatch(r'\d{4}_\d{2}_\d{2}_\d{6}_[a-z0-9_]+', m) for m in migrations):
            raise ValueError('Migration list missing or invalid')
        return manifest


def receipt(commit, **values):
    values = {'commit': commit, 'checked_at': datetime.datetime.now(datetime.timezone.utc).isoformat(), **values}
    target = BASE / 'deployments' / (commit + '.json')
    temp = target.with_suffix('.tmp')
    temp.write_text(json.dumps(values)); temp.chmod(0o600); temp.replace(target)
    return values


def extract_release(data, release):
    release.mkdir(mode=0o755)
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
        for member in archive.getmembers():
            target = release / member.name
            target.parent.mkdir(mode=0o755, parents=True, exist_ok=True)
            with target.open('xb') as out:
                shutil.copyfileobj(archive.extractfile(member), out)
            target.chmod(0o755 if member.name == 'giveaway' else 0o644)
    for directory in [release, *(p for p in release.rglob('*') if p.is_dir())]:
        directory.chmod(0o755)


def environment(release):
    env = {'PATH':'/usr/bin:/bin','TERM':'xterm-256color'}
    for line in Path('/etc/giveaway/production.env').read_text().splitlines():
        if line and not line.startswith('#'):
            key,value=line.split('=',1);env[key]=json.loads(value) if value.startswith(chr(34)) else value
    env['APP_BASE_PATH']=str(release)
    return env



def command(*args, timeout=700):
    result = subprocess.run(args, capture_output=True, timeout=timeout)
    with (BASE / 'deployments/commands.log').open('ab') as log:
        log.write(result.stdout + result.stderr)
    if result.returncode:
        raise RuntimeError('Command failed: ' + Path(args[0]).name)
    return result.stdout.decode()


def service_active(name):
    return subprocess.run(['systemctl','is-active','--quiet',name],capture_output=True).returncode == 0


def switch_release(release):
    if release.parent != BASE/'releases' or not SHA.fullmatch(release.name) or release.is_symlink():
        raise ValueError('Invalid release root')
    link=BASE/('switch-'+secrets.token_hex(6));link.symlink_to(release);link.replace(BASE/'current')


def probe(release, port=18093):
    manifest=json.loads((release/'release.json').read_text());checks=[]
    for path in ['/up','/.well-known/giveaway-release','/assets/app.css']:
        for attempt in range(20):
            try:
                req=urllib.request.Request('http://127.0.0.1:'+str(port)+path,headers={'Host':'giveaway.ditrois.com','Accept-Encoding':'identity'})
                with urllib.request.urlopen(req,timeout=5) as response:
                    data=response.read(4*1024**2+1)
                    if response.status!=200 or not data:raise RuntimeError('Candidate response failed')
                    if path=='/up' and data!=b'Sistem aktif':raise RuntimeError('Wrong application')
                    if path=='/.well-known/giveaway-release':
                        if json.loads(data)!={'commit':manifest['commit'],'writer_protocol':RECEIVER_GUARD,'coordinated':True}:
                            raise RuntimeError('Candidate writer identity differs')
                    if path=='/assets/app.css':
                        if len(data)!=manifest['css_bytes'] or hashlib.sha256(data).hexdigest()!=manifest['css_sha256']:
                            raise RuntimeError('Candidate asset bytes differ')
                        checks.append({'path':path,'bytes':len(data),'sha256':hashlib.sha256(data).hexdigest()})
                break
            except (OSError,ValueError,RuntimeError):
                if attempt==19:raise RuntimeError('Candidate health, identity or asset verification failed')
                time.sleep(.25)
    return checks


def gateway_children():
    main=command('systemctl','show','property-preview.service','--property=MainPID','--value').strip()
    if not main.isdigit() or main=='0':raise RuntimeError('HTTPS gateway is not running')
    return Path('/proc/'+main+'/task/'+main+'/children').read_text().split()


def drain_gateway(pids):
    for attempt in range(660):
        if not any(Path('/proc/'+pid).exists() for pid in pids):return
        time.sleep(1)
    raise RuntimeError('Old gateway requests are still active; no backend force-stopped')


class Gateway:
    def __init__(self):
        self.path=GATEWAY_CONFIG
        if self.path.is_symlink():raise RuntimeError('Unexpected gateway link')
        self.original=self.path.read_text();self.current=self.original
        self.pattern=r'proxy_pass http://127\.0\.0\.1:(18093|18133);'
        matches=list(re.finditer(self.pattern,self.original))
        if len(matches)!=2 or any(m.group(1)!='18093' for m in matches) or self.original.count('proxy_pass')!=2:
            raise RuntimeError('Review changed Giveaway gateway routes')

    def route(self, port):
        if port not in (18093,18133):raise ValueError('Unexpected backend port')
        desired=re.sub(self.pattern,'proxy_pass http://127.0.0.1:'+str(port)+';',self.original)
        return self.install(desired)

    def maintenance(self):
        return self.install(re.sub(self.pattern,'return 503;',self.original))

    def install(self, desired):
        if self.path.read_text()!=self.current:raise RuntimeError('Gateway changed concurrently')
        previous=self.current;old_workers=gateway_children();temp=self.path.with_suffix('.deploy-next')
        def write(body):
            with temp.open('x') as out:out.write(body)
            os.chmod(temp,0o644);temp.replace(self.path)
        write(desired)
        try:
            command('systemd-run','--pipe','--wait','--collect','--quiet','--uid=property-preview','--gid=property-preview',
                    '--property=AmbientCapabilities=CAP_NET_BIND_SERVICE','--property=CapabilityBoundingSet=CAP_NET_BIND_SERVICE',
                    '--property=NoNewPrivileges=yes','--','/usr/sbin/nginx','-t','-c','/srv/property-preview/nginx.conf')
            command('systemctl','kill','--kill-whom=main','--signal=HUP','property-preview.service')
            for attempt in range(50):
                if set(gateway_children())-set(old_workers):break
                time.sleep(.2)
            else:raise RuntimeError('Gateway reload did not activate')
            self.current=desired
            return old_workers
        except Exception:
            write(previous)
            command('systemctl','kill','--kill-whom=main','--signal=HUP','property-preview.service')
            raise
        finally:temp.unlink(missing_ok=True)


def start_warm(release):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            listener.bind(('127.0.0.1', 18133))
        except OSError as error:
            raise RuntimeError('Giveaway warm backend port is unavailable') from error
    target=WARM_UNIT
    if target.exists():raise RuntimeError('Previous warm backend requires review')
    original=SERVICE_UNIT.read_text()
    start='ExecStart=/srv/giveaway-production/current/giveaway serve'
    if original.count(start)!=1 or original.count('WorkingDirectory=/srv/giveaway-production/current')!=1:
        raise RuntimeError('Review changed Giveaway service before warm start')
    unit=original.replace('WorkingDirectory=/srv/giveaway-production/current','WorkingDirectory='+str(release))
    unit=unit.replace(start,'ExecStart=/usr/bin/env SERVER_HOST=127.0.0.1 SERVER_PORT=18133 APP_BASE_PATH='+str(release)+' '+str(release/'giveaway')+' serve')
    with target.open('x') as out:out.write(unit)
    os.chmod(target,0o644)
    try:
        command('systemctl','daemon-reload');command('systemctl','start','giveaway-warm.service')
    except Exception:
        stop_warm()
        raise


def stop_warm():
    command('systemctl','stop','giveaway-warm.service')
    WARM_UNIT.unlink(missing_ok=True)
    command('systemctl','daemon-reload')


def verified_backup():
    for attempt in range(300):
        state=command('systemctl','show','giveaway-backup.service','--property=ActiveState','--value').strip()
        if state not in ('active','activating','deactivating'):break
        time.sleep(1)
    else:raise RuntimeError('Existing backup did not finish')
    start=datetime.datetime.now(datetime.timezone.utc)
    command('systemctl','start','giveaway-backup.service',timeout=700)
    backup=json.loads((BASE/'backups/latest.json').read_text())
    if (datetime.datetime.fromisoformat(backup['verified_at'])<start or not backup.get('sha256')
            or backup.get('offsite_verified') is not True or backup.get('integrity')!='ok' or backup.get('restore_integrity')!='ok' or backup.get('foreign_keys')!=0):
        raise RuntimeError('Fresh verified offsite backup required')
    return backup


def database_inspection():
    # SQLite may touch WAL sidecars even for read-only connections: use its owner.
    user=pwd.getpwnam('giveaway')
    script="""import json,sqlite3
with sqlite3.connect('file:/srv/giveaway-production/shared/database.sqlite?mode=ro',uri=True) as db:
 print(json.dumps({'migrations':[r[0] for r in db.execute('select migration from migrations')],
 'integrity':db.execute('PRAGMA integrity_check').fetchall(),'foreign_keys':len(db.execute('PRAGMA foreign_key_check').fetchall())}))
"""
    result=subprocess.run(['/usr/bin/python3','-c',script],capture_output=True,user=user.pw_uid,group=user.pw_gid,extra_groups=(),check=True,timeout=60)
    return json.loads(result.stdout)


def migration_state(manifest):
    existing=set(database_inspection()['migrations']);wanted=set(manifest['migrations'])
    if not existing.issubset(wanted):raise RuntimeError('Candidate omits applied migration history')
    return existing,wanted-existing


def checkpoint(commit):
    # The already restored/verified fresh offsite backup is also the local recovery copy.
    backup=json.loads((BASE/'backups/latest.json').read_text())
    path=BASE/'backups'/backup['snapshot']
    if path.is_symlink() or not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest()!=backup['sha256']:
        raise RuntimeError('Recovery checkpoint is invalid')
    return path


def database_check():
    value=database_inspection()
    if value['integrity']!=[['ok']] or value['foreign_keys']!=0:raise RuntimeError('Database integrity check failed')


def activate(commit):
    release=BASE/'releases'/commit
    migrating=switched=warm=stopped=success=maintenance_hold=False;router=None;local_checkpoint=None
    with activation_guard(commit):
        old=(BASE/'current').resolve(strict=True)
        try:
            if not service_active('giveaway.service'):raise RuntimeError('Current backend must be healthy')
            if WARM_UNIT.exists() or service_active('giveaway-warm.service'):
                raise RuntimeError('Previous warm backend requires operator review')
            begin_writer_maintenance(commit);maintenance_hold=True
            receipt(commit,ok=False,stage='preparing')
            data=(BASE/'incoming'/(commit+'.tgz')).read_bytes();manifest=inspect_archive(data,commit)
            if release.exists():raise ValueError('Release already exists; operator inspection required')
            extract_release(data,release);(release/'storage').symlink_to(BASE/'shared/storage',target_is_directory=True)
            receipt(commit,ok=False,stage='offsite-backup')
            backup=verified_backup()
            existing,pending=migration_state(manifest)
            router=Gateway()
            if pending:
                receipt(commit,ok=False,stage='migrations',backup_key=backup['key'],deployment_mode='schema_maintenance')
                drain_gateway(router.maintenance())
                stopped=True;command('systemctl','stop','giveaway.service')
                local_checkpoint=checkpoint(commit);migrating=True
                user=pwd.getpwnam('giveaway')
                with (BASE/'deployments'/(commit+'.log')).open('ab') as log:
                    subprocess.run([str(release/'giveaway'),'migrate','--force'],cwd=release,env=environment(release),
                        user=user.pw_uid,group=user.pw_gid,extra_groups=(),umask=0o077,stdout=log,stderr=log,check=True,timeout=120)
                _,remaining=migration_state(manifest)
                if remaining:raise RuntimeError('Migrations were not fully applied')
            database_check()
            receipt(commit,ok=False,stage='preflight',backup_key=backup['key'],deployment_mode='schema_maintenance' if pending else 'online')
            start_warm(release);warm=True;checks=probe(release,18133)
            receipt(commit,ok=False,stage='switching',serving_port=18133,backup_key=backup['key'],deployment_mode='schema_maintenance' if pending else 'online')
            old_workers=router.route(18133);drain_gateway(old_workers)
            if not stopped:
                stopped=True;command('systemctl','stop','giveaway.service')
            switch_release(release);switched=True
            command('systemctl','start','giveaway.service');stopped=False
            probe(release)
            old_workers=router.route(18093);probe(release);drain_gateway(old_workers)
            success=True
            try:stop_warm();warm=False
            except Exception:pass  # Keep the healthy canonical backend; report cleanup separately.
            # Recovery snapshots are retained; deployment never deletes database backups.
            clear_writer_maintenance(commit);maintenance_hold=False
            receipt(commit,ok=True,stage='active',backup_key=backup['key'],backup_verified_at=backup['verified_at'],backup_integrity=backup['restore_integrity'],offsite_verified=True,package_sha256=hashlib.sha256(data).hexdigest(),deployment_mode='schema_maintenance' if pending else 'online',
                    cleanup_pending=warm,asset_checks=checks,activated_at=datetime.datetime.now(datetime.timezone.utc).isoformat())
        except BaseException:
            if success:
                receipt(commit,ok=False,stage='failed',requires_operator=True,live_release=commit)
                raise
            requires_operator=migrating
            if not migrating:
                try:
                    if switched:
                        if not warm or not service_active('giveaway-warm.service'):
                            raise RuntimeError('No checked warm backend is available for recovery')
                        drain_gateway(router.route(18133))
                        command('systemctl','stop','giveaway.service')
                        switch_release(old)
                        command('systemctl','start','giveaway.service');probe(old)
                    elif stopped:
                        command('systemctl','start','giveaway.service');probe(old)
                    if router:drain_gateway(router.route(18093))
                    if warm:stop_warm();warm=False
                except Exception:requires_operator=True
            else:
                try:
                    if router:drain_gateway(router.maintenance())
                    command('systemctl','stop','giveaway.service')
                    if warm:stop_warm();warm=False
                except Exception:pass
            requires_operator = requires_operator or WARM_UNIT.exists() or service_active('giveaway-warm.service')
            if maintenance_hold and not requires_operator:
                try:
                    if not service_active('giveaway.service'):raise RuntimeError('No healthy canonical backend')
                    database_check();probe(old)
                    clear_writer_maintenance(commit);maintenance_hold=False
                except Exception:requires_operator=True
            if os.path.lexists(BASE/'shared/deployment-maintenance.json'):requires_operator=True
            receipt(commit,ok=False,stage='failed',requires_operator=requires_operator)
            raise



def receive(command):
    match=re.fullmatch(r'(deploy|status) ([a-f0-9]{40})(?: ([a-f0-9]{64}))?',command)
    if not match:raise ValueError('Expected deploy COMMIT SHA256 or status COMMIT')
    action,commit,digest=match.groups()
    target=BASE/'deployments'/(commit+'.json')
    if action=='status':
        if digest:raise ValueError('Invalid status request')
        values = json.loads(target.read_text()) if target.exists() else {'commit':commit,'stage':'unknown','ok':False}
        # Never trust a historical receipt's capability claim; inspect the loaded writer now.
        try:values['receiver_guard'] = publication_contract()
        except PublicationCoordinationError:values['receiver_guard'] = None
        if values.get('stage') == 'unknown' and os.path.lexists(BASE/'shared/deployment-maintenance.json'):
            values['requires_operator'] = True
        print(json.dumps(values));return
    if not digest:raise ValueError('Upload checksum required')
    publication_contract()  # Refuse even an upload if the reviewed writer contract has drifted.
    require_no_maintenance_hold()
    signal.alarm(100)
    data=sys.stdin.buffer.read(100*1024*1024+1)
    if len(data)>100*1024*1024 or hashlib.sha256(data).hexdigest()!=digest:raise ValueError('Upload size or checksum mismatch')
    inspect_archive(data,commit)
    if shutil.disk_usage(BASE).free<512*1024*1024:raise ValueError('Insufficient disk space')
    with (BASE/'incoming/receive.lock').open('a') as lock:
        fcntl.flock(lock,fcntl.LOCK_EX)
        if target.exists():raise ValueError('Deployment already recorded; check status before retrying')
        upload=BASE/'incoming'/(commit+'.tgz')
        with upload.open('xb') as out:out.write(data)
        upload.chmod(0o600)
        receipt(commit,ok=False,stage='queued')
        subprocess.run(['systemd-run','--unit=giveaway-deploy-'+commit[:16],'--collect','--no-block','-p','Type=oneshot',
            '-p','TimeoutStartSec=1800','-p','OnSuccess=giveaway-release-retention.service','-p','UMask=0077','-p','MemoryMax=768M','-p','CPUQuota=100%',
            '/usr/local/libexec/giveaway-deploy.py','--activate',commit],check=True,stdout=subprocess.DEVNULL)
    signal.alarm(0)
    print(json.dumps({'commit':commit,'stage':'queued','ok':False}))


if __name__=='__main__':
    os.umask(0o077)
    if os.geteuid()!=0:raise SystemExit('Use the restricted deployment receiver')
    signal.signal(signal.SIGTERM,lambda *_:(_ for _ in ()).throw(RuntimeError('Deployment interrupted')))
    if len(sys.argv)==3 and sys.argv[1]=='--activate' and SHA.fullmatch(sys.argv[2]):activate(sys.argv[2])
    elif len(sys.argv)==2:receive(sys.argv[1])
    else:raise SystemExit('Invalid deployment request')
