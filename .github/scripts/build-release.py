"""Package only the verified executable and public deployment metadata."""
import argparse,gzip,hashlib,io,json,re,tarfile
from pathlib import Path

PROTOCOL='giveaway-activation-writers-v1'
def build(binary,commit,root,output):
    if not re.fullmatch('[a-f0-9]{40}',commit):raise ValueError('Exact commit required')
    if binary.is_symlink() or not binary.is_file():raise ValueError('Regular executable required')
    data=binary.read_bytes()
    if not 0<len(data)<=100*1024**2 or data[:6]!=b'\x7fELF\x02\x01' or data[18:20]!=b'\x3e\x00':raise ValueError('Linux amd64 executable required')
    migrations=re.findall(r'Name:\s*"(\d{4}_\d{2}_\d{2}_\d{6}_[a-z0-9_]+)"',(root/'database/migrations/migrations.go').read_text())
    if not migrations or len(set(migrations))!=len(migrations):raise ValueError('Explicit unique migrations required')
    css=(root/'resources/app.css').read_bytes()
    manifest={'commit':commit,'binary_sha256':hashlib.sha256(data).hexdigest(),'migrations':migrations,'writer_protocol':PROTOCOL,
              'css_bytes':len(css),'css_sha256':hashlib.sha256(css).hexdigest()}
    with output.open('xb') as dest,gzip.GzipFile(filename='',fileobj=dest,mode='wb',mtime=0) as zipped,tarfile.open(fileobj=zipped,mode='w') as archive:
        for name,body in [('giveaway',data),('release.json',json.dumps(manifest,sort_keys=True).encode())]:
            entry=tarfile.TarInfo(name);entry.size=len(body);entry.mode=0o755 if name=='giveaway' else 0o644;archive.addfile(entry,io.BytesIO(body))
    print(json.dumps({'commit':commit,'package_sha256':hashlib.sha256(output.read_bytes()).hexdigest(),'binary_sha256':manifest['binary_sha256']}))
if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--binary',type=Path,required=True);parser.add_argument('--commit',required=True);parser.add_argument('--output',type=Path,required=True)
    args=parser.parse_args();build(args.binary,args.commit,Path('.'),args.output)
