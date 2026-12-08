"""Extract Linux packages and run their actual entrypoints without FUSE/root."""
import argparse
import hashlib
from pathlib import Path
import os
import subprocess
import tempfile
import zipfile

root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--lite',action='store_true')
p.add_argument('--version',default='0.1.0')
a=p.parse_args()
suffix='-lite' if a.lite else ''
name='nightcord-desktop'+suffix
def run(*args, **kwargs): return subprocess.run(args,check=True,**kwargs)
with tempfile.TemporaryDirectory(prefix='nightcord-package-') as tmp:
    tmp=Path(tmp)
    deb=root/'dist'/f'{name}_{a.version}_amd64.deb'
    appimage=root/'dist'/f'{name}-{a.version}-x86_64.AppImage'
    run('dpkg-deb','--extract',str(deb),str(tmp/'deb'))
    entry=tmp/'deb/usr/share/applications/nightcord-desktop.desktop'
    run('desktop-file-validate',str(entry))
    env=dict(os.environ,XDG_CONFIG_HOME=str(tmp/'config'),XDG_CACHE_HOME=str(tmp/'cache'))
    binary=tmp/'deb/usr/bin/nightcord-desktop'
    run(str(binary),'-snapshot',str(tmp/'deb.png'),env=env,timeout=60)
    if appimage.exists():
        run(str(appimage),'--appimage-extract',cwd=tmp,stdout=subprocess.DEVNULL,timeout=60)
        extracted=tmp/'squashfs-root'
        run('desktop-file-validate',str(extracted/'nightcord-desktop.desktop'))
        run(str(extracted/'AppRun'),'-snapshot',str(tmp/'appimage.png'),env=env,timeout=60)
        if hashlib.sha256((extracted/'usr/bin/nightcord-desktop').read_bytes()).digest()!=hashlib.sha256(binary.read_bytes()).digest():
            raise SystemExit('DEB and AppImage binary mismatch')
        run(str(appimage),'--appimage-extract-and-run','-snapshot',str(tmp/'runtime.png'),env=env,timeout=60)
        for name in ['deb.png','appimage.png','runtime.png']:
            if (tmp/name).read_bytes()[:8]!=b'\x89PNG\r\n\x1a\n': raise SystemExit('missing render: '+name)
    source=tmp/'deb/usr/share/doc'/('nightcord-desktop'+suffix)/f'nightcord-desktop-source{suffix}.zip'
    with zipfile.ZipFile(source) as archive:
        official='internal/desktop/assets/official/media.zip' in archive.namelist()
        if official == a.lite: raise SystemExit('incorrect source resources')
        if 'scripts/package-linux.py' not in archive.namelist(): raise SystemExit('cannot rebuild package')
print('PASS: Linux package entrypoints, desktop entries, source variant, AppImage runtime extraction')
