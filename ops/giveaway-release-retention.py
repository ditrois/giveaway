#!/usr/bin/env python3
"""Root-only, local Giveaway code/upload retention. Never deletes shared data."""
import datetime
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import sys

BASE=Path('/srv/giveaway-production')
SHA=re.compile(r'[a-f0-9]{40}')


def digest(path):
    value=hashlib.sha256()
    with path.open('rb') as file:
        while chunk:=file.read(1024*1024):value.update(chunk)
    return value.hexdigest()


def usage(path):
    total=0
    for parent,dirs,files in os.walk(path,followlinks=False):
        total+=Path(parent).lstat().st_blocks*512
        for name in files:total+=(Path(parent)/name).lstat().st_blocks*512
        for name in dirs:
            if (Path(parent)/name).is_symlink():total+=(Path(parent)/name).lstat().st_blocks*512
    return total


def busy(base,proc=Path('/proc')):
    result=set();draining=False;prefix=str(base/'releases')+'/'
    for p in proc.iterdir():
        if not p.name.isdigit():continue
        try:
            command=(p/'cmdline').read_bytes()
            if b'nginx: worker process is shutting down' in command and '/property-preview.service' in (p/'cgroup').read_text():draining=True
            for m in re.finditer(re.escape(prefix.encode())+rb'([a-f0-9]{40})(?:/|\x00|$)',command):result.add(m[1].decode())
            for item in ['cwd','exe']:
                try:
                    path=os.readlink(p/item)
                    if path.startswith(prefix):result.add(path[len(prefix):].split('/')[0])
                except (FileNotFoundError,ProcessLookupError):pass
        except (FileNotFoundError,ProcessLookupError):continue
        except PermissionError as error:raise RuntimeError('Cannot verify active processes') from error
    return result,draining


def successful(base,sha):
    path=base/'deployments'/(sha+'.json')
    if not path.is_file() or path.is_symlink():return None
    r=json.loads(path.read_text())
    if r.get('commit')==sha and r.get('ok') is True and r.get('stage')=='active' and not r.get('cleanup_pending') and not r.get('requires_operator'):return r
    return None


def plan(base=BASE,processes=None):
    releases=base/'releases';current=(base/'current').resolve(strict=True)
    if releases.resolve()!=releases or current.parent!=releases or not SHA.fullmatch(current.name):raise RuntimeError('Invalid release root')
    entries={};protected=[]
    for p in releases.iterdir():
        if not SHA.fullmatch(p.name) or p.is_symlink() or not p.is_dir():protected.append(p.name);continue
        r=successful(base,p.name);manifest=p/'release.json';binary=p/'giveaway'
        if not r or not manifest.is_file() or manifest.is_symlink() or not binary.is_file() or binary.is_symlink():protected.append(p.name);continue
        m=json.loads(manifest.read_text())
        if m.get('commit')!=p.name or m.get('binary_sha256')!=digest(binary):protected.append(p.name);continue
        stamp=datetime.datetime.fromisoformat(r.get('activated_at',r['checked_at']))
        if stamp.tzinfo is None:raise RuntimeError('Unknown receipt timezone')
        entries[p.name]=stamp
    if current.name not in entries:raise RuntimeError('Current release has no verified provenance')
    keep=[current.name,*sorted((s for s in entries if s!=current.name),key=lambda s:(entries[s],s),reverse=True)[:2]]
    active,draining=processes() if processes else busy(base)
    expired=[]
    for sha in sorted(set(entries)-set(keep)):
        if sha in active or draining:protected.append(sha)
        else:expired.append({'sha':sha,'bytes':usage(releases/sha)})
    uploads=[]
    for path in (base/'incoming').glob('*.tgz'):
        if SHA.fullmatch(path.stem) and not path.is_symlink() and path.is_file() and successful(base,path.stem):
            uploads.append({'name':path.name,'bytes':path.stat().st_blocks*512})
    return {'current':current.name,'keep':keep,'releases':expired,'uploads':sorted(uploads,key=lambda x:x['name']),
            'protected':sorted(protected),'recovery_bytes':sum(p['bytes'] for p in expired+uploads)}


def prune(base=BASE,apply=False,probe=None,processes=None,record=None):
    if not shutil.rmtree.avoids_symlink_attacks:raise RuntimeError('Symlink-safe removal required')
    result=plan(base,processes);result.update(applied=apply,deleted_releases=[],deleted_uploads=[],status='dry_run',utc=datetime.datetime.now(datetime.timezone.utc).isoformat())
    if not apply:return result
    record=record or (lambda value:None)
    if not result['releases'] and not result['uploads']:result['status']='no_changes';return result
    if probe is None:
        ns=runpy.run_path('/usr/local/libexec/giveaway-deploy.py',run_name='retention_health');probe=lambda:ns['probe']((base/'current').resolve())
    probe()
    fresh=plan(base,processes)
    if fresh!={k:result[k] for k in fresh}:raise RuntimeError('Inventory or active work changed')
    result['status']='deleting';record(result)
    release_fd=os.open(base/'releases',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    incoming_fd=os.open(base/'incoming',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        for item in result['releases']:
            if (base/'current').resolve().name!=result['current']:raise RuntimeError('Current changed')
            shutil.rmtree(item['sha'],dir_fd=release_fd);result['deleted_releases'].append(item['sha']);record(result)
        for item in result['uploads']:
            os.unlink(item['name'],dir_fd=incoming_fd);result['deleted_uploads'].append(item['name']);record(result)
        probe();result['status']='success';record(result)
    except Exception:
        result['status']='failed';record(result);raise
    finally:os.close(release_fd);os.close(incoming_fd)
    return result


def main():
    os.umask(0o077)
    if os.geteuid()!=0 or sys.argv[1:] not in ([],['--apply']):raise RuntimeError('Root-only retention [--apply]')
    with (BASE/'incoming/activate.lock').open('a') as lock:
        try:fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        except BlockingIOError:print(json.dumps({'status':'deferred','reason':'deployment running'}));return
        def record(value):
            path=BASE/'deployments/retention-latest.json';temp=path.with_suffix('.tmp');temp.write_text(json.dumps(value,indent=2));temp.replace(path)
        result=prune(apply='--apply' in sys.argv,record=record);record(result);print(json.dumps(result))


if __name__=='__main__':main()
