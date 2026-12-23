#!/usr/bin/python3 -I
"""Consistent SQLite snapshots, encrypted offsite copy, download and restore verification."""
import base64,datetime,fcntl,hashlib,json,os,pwd,secrets,shutil,sqlite3,subprocess,tempfile
from contextlib import closing
from pathlib import Path

BASE=Path('/srv/giveaway-production')
CONFIG=Path('/etc/giveaway/backup.json')

def atomic_json(path,value):
    temp=path.with_suffix('.tmp');temp.write_text(json.dumps(value,sort_keys=True));temp.chmod(0o600);temp.replace(path)

def inspect(path):
    with closing(sqlite3.connect(f'file:{path}?immutable=1',uri=True)) as db:
        if db.execute('PRAGMA integrity_check').fetchall()!=[('ok',)] or db.execute('PRAGMA foreign_key_check').fetchone():
            raise RuntimeError('Backup integrity or foreign-key check failed')
        names=[row[0] for row in db.execute("select name from sqlite_master where type='table' and name not like 'sqlite_%' order by name")]
        return {name:db.execute('select count(*) from "'+name.replace('"','""')+'"').fetchone()[0] for name in names}

def verify_round_trip(snapshot,encrypted,key,object_key,store):
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    store.put_object(Key=object_key,Body=encrypted,ContentType='application/octet-stream')
    response=store.get_object(Key=object_key)
    with closing(response['Body']) as body:downloaded=body.read(len(encrypted)+1)
    if downloaded!=encrypted:raise RuntimeError('Offsite download differs')
    if not downloaded.startswith(b'GIVEAWAY-BACKUP-1\n'):raise RuntimeError('Unknown encrypted backup format')
    offset=len(b'GIVEAWAY-BACKUP-1\n');nonce=downloaded[offset:offset+12]
    restored=AESGCM(key).decrypt(nonce,downloaded[offset+12:],object_key.encode())
    if hashlib.sha256(restored).digest()!=hashlib.sha256(snapshot.read_bytes()).digest():raise RuntimeError('Offsite restore differs')
    with tempfile.TemporaryDirectory(dir=BASE/'backups',prefix='restore-check-') as directory:
        target=Path(directory)/'restore.sqlite';target.write_bytes(restored);target.chmod(0o600)
        counts=inspect(target)
    return counts

def backup():
    import boto3
    from botocore.config import Config
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    info=CONFIG.lstat()
    if not CONFIG.is_file() or CONFIG.is_symlink() or info.st_uid!=0 or info.st_mode&0o077:raise RuntimeError('Restricted backup configuration required')
    config=json.loads(CONFIG.read_text());key=base64.b64decode(config['encryption_key'],validate=True)
    if len(key)!=32 or config['bucket']!='ditrois-giveaway-backups':raise RuntimeError('Dedicated backup scope required')
    user=pwd.getpwnam('giveaway');stamp=datetime.datetime.now(datetime.timezone.utc);run=stamp.strftime('%Y%m%dT%H%M%S.%fZ')+'-'+secrets.token_hex(6)
    work=BASE/'shared'/('backup-work-'+run);work.mkdir(mode=0o700);os.chown(work,user.pw_uid,user.pw_gid)
    snapshot=BASE/'backups'/(run+'.sqlite')
    try:
        script="""import sqlite3,sys
from contextlib import closing
with closing(sqlite3.connect('file:/srv/giveaway-production/shared/database.sqlite?mode=ro',uri=True)) as source,closing(sqlite3.connect(sys.argv[1])) as target:
 source.backup(target)
"""
        subprocess.run(['/usr/bin/python3','-c',script,str(work/'snapshot.sqlite')],user=user.pw_uid,group=user.pw_gid,extra_groups=(),umask=0o077,capture_output=True,check=True,timeout=120)
        shutil.copyfile(work/'snapshot.sqlite',snapshot);snapshot.chmod(0o600)
    finally:shutil.rmtree(work)
    counts=inspect(snapshot);object_key='sqlite/'+run+'.aesgcm';nonce=secrets.token_bytes(12)
    encrypted=b'GIVEAWAY-BACKUP-1\n'+nonce+AESGCM(key).encrypt(nonce,snapshot.read_bytes(),object_key.encode())
    session=boto3.session.Session(aws_access_key_id=config['access_key_id'],aws_secret_access_key=config['secret_access_key'],region_name='auto')
    client=session.client('s3',endpoint_url=config['endpoint'],config=Config(connect_timeout=10,read_timeout=60,retries={'max_attempts':2}))
    class Bucket:
        def put_object(self,**args):return client.put_object(Bucket=config['bucket'],**args)
        def get_object(self,**args):return client.get_object(Bucket=config['bucket'],**args)
    restored_counts=verify_round_trip(snapshot,encrypted,key,object_key,Bucket())
    if restored_counts!=counts:raise RuntimeError('Restored database counts differ')
    result={'snapshot':snapshot.name,'key':object_key,'bucket':config['bucket'],'started_at':stamp.isoformat(),
            'verified_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'sha256':hashlib.sha256(snapshot.read_bytes()).hexdigest(),
            'encrypted_sha256':hashlib.sha256(encrypted).hexdigest(),'integrity':'ok','restore_integrity':'ok','foreign_keys':0,
            'offsite_verified':True,'counts':counts}
    atomic_json(BASE/'backups'/(run+'.json'),result);atomic_json(BASE/'backups/latest.json',result)
    print(json.dumps({k:v for k,v in result.items() if k!='counts'}))

if __name__=='__main__':
    os.umask(0o077)
    if os.geteuid()!=0:raise SystemExit('Root-only backup')
    with (BASE/'backups/backup.lock').open('a') as lock:
        fcntl.flock(lock,fcntl.LOCK_EX);backup()
