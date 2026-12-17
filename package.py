"""Build the install archive from an explicit allowlist; no local settings."""
import gzip
import hashlib
import io
import sys
import tarfile
import zipfile
from pathlib import Path

def digest(data):
    return hashlib.sha256(data).hexdigest()

def pack(binary):
    if binary[:6] != b'\x7fELF\x02\x01' or binary[18:20] != b'\xb7\x00':
        raise ValueError('Expected an AArch64 ELF binary')
    payload = {'campuslink': binary}
    for name in ('init','menu.json','acl.json','campuslink.js','install.sh','remove.sh'):
        payload[name] = (Path('pkg')/name).read_bytes()
    payload['SHA256SUMS'] = ''.join(f'{digest(b)}  {n}\n' for n,b in payload.items()).encode()
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode='w', format=tarfile.USTAR_FORMAT) as tar:
        for name,data in payload.items():
            entry = tarfile.TarInfo(name)
            entry.mode = 0o755 if name in ('campuslink','init','install.sh','remove.sh') else 0o644
            entry.size = len(data)
            tar.addfile(entry, io.BytesIO(data))
    archive = gzip.compress(buf.getvalue(), compresslevel=9, mtime=0)
    out = Path('downloads')
    out.mkdir(exist_ok=True)
    target = out/'CampusLink-1.3.1-arm64.zip'
    def windows(path):
        return Path(path).read_text(encoding='utf-8').replace('\n','\r\n').encode('utf-8')
    with zipfile.ZipFile(target,'w') as z:
        for name,data in [('CampusLink.cmd',windows('windows/CampusLink.cmd')),
                          ('campuslink-arm64.tar.gz',archive),
                          ('安装说明.txt',b'\xef\xbb\xbf'+windows('INSTALL.md')),
                          ('Go-LICENSE.txt',Path('Go-LICENSE.txt').read_bytes())]:
            zi=zipfile.ZipInfo(name)
            zi.external_attr=0o100644 << 16
            z.writestr(zi,data,compress_type=zipfile.ZIP_DEFLATED)
    sums = ''.join(f'{digest(z.read_bytes())}  {z.name}\n'
                   for z in sorted(out.glob('CampusLink-*-arm64.zip')))
    (out/'SHA256SUMS').write_text(sums, encoding='ascii')
    print(sums.strip())

if __name__ == '__main__':
    pack(Path(sys.argv[1]).read_bytes())
