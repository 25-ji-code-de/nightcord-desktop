"""Extract Linux packages and run their actual entrypoints without FUSE/root."""
import argparse
import hashlib
from pathlib import Path
import os
import signal
import shutil
import sys
import time
import subprocess
import tempfile
import zipfile

root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--lite',action='store_true')
p.add_argument('--version',default='0.1.0')
p.add_argument('--desktop', action='store_true', help='also launch real package windows under Xvfb')
p.add_argument('--window-child', type=Path, help=argparse.SUPPRESS)
p.add_argument('--login-child', action='store_true', help=argparse.SUPPRESS)
a=p.parse_args()
if a.window_child:
    # This child runs in its own X server, D-Bus, configuration and cache.
    with tempfile.TemporaryDirectory(prefix='nightcord-window-') as directory:
        env = dict(os.environ, GDK_BACKEND='x11', XDG_CONFIG_HOME=directory+'/config',
                   XDG_CACHE_HOME=directory+'/cache', XDG_DATA_HOME=directory+'/data')
        width,height = (320,320) if a.login_child else (760,540)
        command = [str(a.window_child), '-demo', '-width', str(width), '-height', str(height)]
        if a.login_child: command.append('--mygo-opened-at-login')
        child = subprocess.Popen(command,
                                 env=env, start_new_session=True)
        try:
            deadline = time.monotonic() + 20
            while time.monotonic() < deadline:
                if child.poll() is not None: raise SystemExit('package window exited early')
                found = subprocess.run(['xdotool', 'search', '--onlyvisible', '--name', '^Nightcord$'],
                                       capture_output=True, text=True)
                if found.returncode == 0:
                    window = found.stdout.splitlines()[0]
                    properties = subprocess.check_output(['xprop', '-id', window, 'WM_CLASS'], text=True)
                    if 'nightcord-desktop' not in properties.lower():
                        raise SystemExit('wrong package window identity: '+properties)
                    hints = subprocess.check_output(['xprop', '-id', window, 'WM_NORMAL_HINTS'], text=True)
                    if 'minimum size: 320 by 320' not in hints:
                        raise SystemExit('narrow window size hints missing: '+hints)
                    # The native close button, with no WM required in Xvfb.
                    subprocess.run(['xdotool', 'mousemove', '--window', window, str(width-22), '20', 'click', '1'], check=True)
                    if child.wait(timeout=10) != 0: raise SystemExit('package close failed')
                    print('PASS: real package window, WM_CLASS and native close button; login=', a.login_child)
                    break
                time.sleep(0.1)
            else: raise SystemExit('package did not show a window')
        finally:
            if child.poll() is None:
                os.killpg(child.pid, signal.SIGTERM)
                child.wait(timeout=10)
    sys.exit(0)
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
    def desktop(executable):
        if a.desktop:
            for login in [False, True]:
                run('xvfb-run', '-a', 'dbus-run-session', '--', sys.executable, str(Path(__file__).resolve()),
                    '--window-child', str(executable), *(['--login-child'] if login else []), timeout=45)
    desktop(binary)
    if appimage.exists():
        # Exercise the runtime's APPIMAGE path, not its temporary mount path.
        # A percent in the filename catches Gio's pre-expansion executable check.
        portable = tmp / 'Nightcord 空 格 % $ `.AppImage'
        shutil.copy2(appimage, portable)
        menu_env = dict(env, XDG_DATA_HOME=str(tmp/'menu-data'))
        run(str(portable), '--appimage-extract-and-run', '-desktop-menu', 'install', env=menu_env, timeout=60)
        menu_entry = tmp/'menu-data/applications/nightcord-desktop.desktop'
        run('desktop-file-validate', str(menu_entry))
        if str(portable).replace('%', '%%') not in menu_entry.read_text().replace('\\\\$', '$').replace('\\\\`', '`'):
            raise SystemExit('AppImage menu did not preserve persistent executable path')
        run('/usr/bin/python3', '-c', 'import sys; from gi.repository import Gio; assert Gio.DesktopAppInfo.new_from_filename(sys.argv[1])', str(menu_entry))
        run(str(portable), '--appimage-extract-and-run', '-desktop-menu', 'remove', env=menu_env, timeout=60)
        if menu_entry.exists(): raise SystemExit('AppImage menu removal failed')
        print('PASS: AppImage application menu install/remove at a path with spaces and percent')
        run(str(appimage),'--appimage-extract',cwd=tmp,stdout=subprocess.DEVNULL,timeout=60)
        extracted=tmp/'squashfs-root'
        run('desktop-file-validate',str(extracted/'nightcord-desktop.desktop'))
        run(str(extracted/'AppRun'),'-snapshot',str(tmp/'appimage.png'),env=env,timeout=60)
        desktop(extracted/'AppRun')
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
