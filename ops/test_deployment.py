import contextlib,hashlib,importlib.util,io,json,os,sqlite3,tarfile,tempfile,types,unittest
from pathlib import Path
from unittest.mock import patch

ROOT=Path(__file__).parents[1]
def load(path):
    spec=importlib.util.spec_from_file_location(path.stem,path);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module);return module
receiver=load(ROOT/'ops/giveaway-deploy.py');retention=load(ROOT/'ops/giveaway-release-retention.py');backup=load(ROOT/'ops/giveaway-backup.py');builder=load(ROOT/'.github/scripts/build-release.py')
COMMIT='a'*40

class DeploymentTests(unittest.TestCase):
    def test_archive_excludes_data_and_validates_manifest_binary_and_protocol(self):
        with tempfile.TemporaryDirectory() as folder:
            root=Path(folder);(root/'database/migrations').mkdir(parents=True);(root/'resources').mkdir()
            (root/'database/migrations/migrations.go').write_text('Name: "0001_01_01_000001_fixture"')
            (root/'resources/app.css').write_text('body{}')
            binary=root/'binary';binary.write_bytes(b'\x7fELF\x02\x01'+bytes(12)+b'\x3e\x00'+bytes(64))
            package=root/'release.tgz';builder.build(binary,COMMIT,root,package)
            self.assertEqual(receiver.inspect_archive(package.read_bytes(),COMMIT)['commit'],COMMIT)
            for filename in ['database.sqlite','.env','../release.json','storage/database.sqlite']:
                stream=io.BytesIO()
                with tarfile.open(fileobj=stream,mode='w:gz') as tar:
                    entry=tarfile.TarInfo(filename);entry.size=1;tar.addfile(entry,io.BytesIO(b'x'))
                with self.assertRaises(ValueError):receiver.inspect_archive(stream.getvalue(),COMMIT)

    def test_backup_failure_never_runs_migration_or_changes_release(self):
        with tempfile.TemporaryDirectory() as folder:
            base=Path(folder).resolve();(base/'releases').mkdir();old=base/'releases'/('b'*40);old.mkdir();(base/'current').symlink_to(old)
            (base/'incoming').mkdir();(base/'incoming'/(COMMIT+'.tgz')).write_bytes(b'fixture')
            def extract(data,target):target.mkdir()
            with patch.object(receiver,'BASE',base),patch.object(receiver,'WARM_UNIT',base/'no-warm'),patch.object(receiver,'activation_guard',return_value=contextlib.nullcontext()), \
                 patch.object(receiver,'service_active',side_effect=lambda name:name=='giveaway.service'), \
                 patch.object(receiver,'begin_writer_maintenance'),patch.object(receiver,'clear_writer_maintenance') as clear, \
                 patch.object(receiver,'receipt'),patch.object(receiver,'inspect_archive',return_value={}),patch.object(receiver,'extract_release',side_effect=extract), \
                 patch.object(receiver,'verified_backup',side_effect=RuntimeError('offsite unavailable')), \
                 patch.object(receiver,'migration_state') as migration,patch.object(receiver,'switch_release') as switch, \
                 patch.object(receiver,'database_check'),patch.object(receiver,'probe'),patch.object(receiver,'command'):
                with self.assertRaises(RuntimeError):receiver.activate(COMMIT)
                migration.assert_not_called();switch.assert_not_called();clear.assert_called_once_with(COMMIT)
                self.assertEqual((base/'current').resolve(),old)

    def test_backup_metadata_requires_fresh_restore_and_offsite_proof(self):
        with tempfile.TemporaryDirectory() as folder:
            base=Path(folder).resolve();(base/'backups').mkdir()
            fresh={'verified_at':'2999-01-01T00:00:00+00:00','sha256':'a'*64,'offsite_verified':True,'integrity':'ok','restore_integrity':'ok','foreign_keys':0}
            for changes in [{'offsite_verified':False},{'integrity':'bad'},{'restore_integrity':'bad'},{'foreign_keys':1},{'verified_at':'2000-01-01T00:00:00+00:00'}]:
                (base/'backups/latest.json').write_text(json.dumps(fresh|changes))
                with patch.object(receiver,'BASE',base),patch.object(receiver,'command',return_value='inactive'):
                    with self.assertRaises(RuntimeError):receiver.verified_backup()

    def test_retention_keeps_current_two_rollbacks_and_unknown_releases_and_data(self):
        with tempfile.TemporaryDirectory() as folder:
            base=Path(folder).resolve()
            for part in ['releases','deployments','incoming','shared']:(base/part).mkdir()
            (base/'shared/database.sqlite').write_bytes(b'original private fixture')
            names=[str(i)*40 for i in range(1,6)]
            for i,sha in enumerate(names):
                release=base/'releases'/sha;release.mkdir();(release/'giveaway').write_bytes(sha.encode());(release/'storage').symlink_to(base/'shared')
                (release/'release.json').write_text(json.dumps({'commit':sha,'binary_sha256':hashlib.sha256(sha.encode()).hexdigest()}))
                if i<4:(base/'deployments'/(sha+'.json')).write_text(json.dumps({'commit':sha,'ok':True,'stage':'active','checked_at':f'2026-12-2{i}T00:00:00+00:00'}))
            (base/'current').symlink_to(base/'releases'/names[3])
            result=retention.prune(base,True,probe=lambda:None,processes=lambda:(set(),False))
            self.assertEqual(result['deleted_releases'],[names[0]])
            self.assertEqual(set(result['keep']),set(names[1:4]));self.assertIn(names[4],result['protected'])
            self.assertEqual((base/'shared/database.sqlite').read_bytes(),b'original private fixture')

    def test_offsite_bytes_are_downloaded_decrypted_and_restore_checked(self):
        from cryptography.hazmat.primitives.ciphers.aead import AESGCM
        with tempfile.TemporaryDirectory() as folder:
            base=Path(folder).resolve();(base/'backups').mkdir();snapshot=base/'snapshot.sqlite'
            with sqlite3.connect(snapshot) as db:db.execute('create table giveaways (id integer)');db.execute('insert into giveaways values (1)')
            key=os.urandom(32);nonce=os.urandom(12);name='sqlite/test.aesgcm'
            encrypted=b'GIVEAWAY-BACKUP-1\n'+nonce+AESGCM(key).encrypt(nonce,snapshot.read_bytes(),name.encode())
            class Store:
                def put_object(self,**kwargs):self.data=kwargs['Body']
                def get_object(self,**kwargs):return {'Body':io.BytesIO(self.data)}
            with patch.object(backup,'BASE',base):
                self.assertEqual(backup.verify_round_trip(snapshot,encrypted,key,name,Store()),{'giveaways':1})
                class Broken(Store):
                    def get_object(self,**kwargs):return {'Body':io.BytesIO(b'corrupt')}
                with self.assertRaises(RuntimeError):backup.verify_round_trip(snapshot,encrypted,key,name,Broken())

class LockTests(unittest.TestCase):
    def test_receiver_holds_same_inode_exclusively_until_guard_exits(self):
        import fcntl
        with tempfile.TemporaryDirectory() as folder:
            base=Path(folder).resolve();(base/'shared').mkdir();path=base/'shared/publication.lock';path.touch(mode=0o600)
            owner=types.SimpleNamespace(pw_uid=os.geteuid(),pw_gid=os.getegid())
            with patch.object(receiver,'BASE',base),patch.object(receiver,'validate_publication_service'),patch.object(receiver.pwd,'getpwnam',return_value=owner):
                with receiver.publication_guard():
                    with path.open('rb') as second:
                        with self.assertRaises(BlockingIOError):fcntl.flock(second,fcntl.LOCK_SH|fcntl.LOCK_NB)
                with path.open('rb') as second:fcntl.flock(second,fcntl.LOCK_EX|fcntl.LOCK_NB)
                path.chmod(0o666)
                with self.assertRaises(receiver.PublicationCoordinationError):receiver.open_publication_lock()
