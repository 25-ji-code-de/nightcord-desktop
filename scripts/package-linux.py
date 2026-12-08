"""Build native Linux embed/lite .deb and type-2 AppImage (GTK comes from host).

Usage: python3 scripts/package-linux.py [--lite] [--runtime PATH] [--version 0.1.0]
AppImage uses an explicitly supplied official type2 runtime; no implicit downloads.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import zipfile
from source_files import source_files

ROOT = Path(__file__).resolve().parents[1]

def run(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)

def write(path, data, mode=0o644):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(data, encoding='utf-8')
    path.chmod(mode)

def entry(executable):
    return f'''[Desktop Entry]
Type=Application
Name=Nightcord
Comment=Native Nightcord chat
Exec={executable} %u
Icon=nightcord-desktop
Terminal=false
Categories=Network;InstantMessaging;
StartupWMClass=nightcord-desktop
MimeType=x-scheme-handler/net.de5.nightcord.desktop;
StartupNotify=true
'''

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--lite', action='store_true')
    parser.add_argument('--runtime', type=Path, help='official x86_64 AppImage type2 runtime')
    parser.add_argument('--runtime-sha256', help='required SHA256 when supplying a runtime')
    parser.add_argument('--version', default='0.1.0')
    args = parser.parse_args()
    if not re.fullmatch(r'[0-9][0-9A-Za-z.+~]*', args.version):
        parser.error('invalid package version')
    runtime = None
    if args.runtime:
        runtime = args.runtime.read_bytes()
        if not args.runtime_sha256 or hashlib.sha256(runtime).hexdigest() != args.runtime_sha256:
            parser.error('runtime SHA256 missing or mismatched')
        if runtime[:4] != b'\x7fELF' or runtime[8:11] != b'AI\x02' or runtime[18:20] != b'>\x00':
            parser.error('runtime must be a type-2 x86_64 AppImage runtime')
    suffix = '-lite' if args.lite else ''
    package = 'nightcord-desktop' + suffix
    dist, build = ROOT / 'dist', ROOT / 'build'
    dist.mkdir(exist_ok=True)
    build.mkdir(exist_ok=True)
    env = dict(os.environ, GOOS='linux', GOARCH='amd64', CGO_ENABLED='0')
    binary = build / (package + '-linux')
    flags = f'-s -w -X github.com/egoist/mygo.packageIdentifier=net.de5.nightcord.desktop -X github.com/egoist/mygo.packageVersion={args.version}'
    cmd = ['go', 'build', '-trimpath', '-ldflags', flags]
    if args.lite: cmd += ['-tags=lite']
    else: run('python3', 'scripts/bundle-official-media.py', '--check', cwd=ROOT)
    run(*cmd, '-o', str(binary), './cmd/nightcord', cwd=ROOT, env=env)
    source_name = f'nightcord-desktop-source{suffix}.zip'
    with zipfile.ZipFile(dist / source_name, 'w', zipfile.ZIP_DEFLATED) as archive:
        for path in source_files(ROOT):
            relative = path.relative_to(ROOT).as_posix()
            if args.lite and relative == 'internal/desktop/assets/official/media.zip': continue
            archive.write(path, relative)
    with tempfile.TemporaryDirectory(prefix=package + '-') as tmp:
        stage = Path(tmp) / 'root'
        bindir = stage / 'usr/bin'
        bindir.mkdir(parents=True)
        shutil.copyfile(binary, bindir / 'nightcord-desktop')
        (bindir / 'nightcord-desktop').chmod(0o755)
        applications = stage / 'usr/share/applications'
        write(applications / 'nightcord-desktop.desktop', entry('nightcord-desktop'))
        run('desktop-file-validate', str(applications / 'nightcord-desktop.desktop'))
        icon = stage / 'usr/share/icons/hicolor/512x512/apps/nightcord-desktop.png'
        icon.parent.mkdir(parents=True)
        shutil.copyfile(ROOT / 'internal/desktop/assets/application/nightcord.png', icon)
        doc = stage / 'usr/share/doc' / package
        doc.mkdir(parents=True)
        for name in ['LICENSE', 'NOTICE', 'THIRD_PARTY.md', 'README.md', 'PROGRESS.md']:
            shutil.copyfile(ROOT / name, doc / name)
        shutil.copytree(ROOT / 'docs', doc / 'docs')
        shutil.copytree(ROOT / 'licenses', doc / 'licenses')
        shutil.copyfile(dist / source_name, doc / source_name)
        # Include the licenses of the exact Go dependencies that were linked.
        module_json = subprocess.check_output(['go', 'list', '-m', '-json', 'all'], cwd=ROOT, text=True)
        decoder, modules = json.JSONDecoder(), []
        while module_json.strip():
            module, end = decoder.raw_decode(module_json.lstrip())
            module_json = module_json.lstrip()[end:]
            if module.get('Main'): continue
            modules.append({'path': module['Path'], 'version': module['Version']})
            directory = module.get('Dir')
            if not directory: continue
            for path in Path(directory).iterdir():
                if path.is_file() and path.name.upper().startswith(('LICENSE', 'COPYING', 'NOTICE')):
                    shutil.copyfile(path, doc / 'licenses' / (module['Path'].replace('/', '_') + '-' + path.name))
        # Published source ZIPs have no Git directory. They must still rebuild;
        # report unknown provenance rather than borrowing a parent repository.
        has_git = (ROOT / '.git').exists()
        write(doc / 'build.json', json.dumps({'variant':'lite' if args.lite else 'embed', 'version':args.version,
            'source':subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip() if has_git else None,
            'dirty':bool(subprocess.check_output(['git','status','--porcelain'], cwd=ROOT)) if has_git else None,
            'go':subprocess.check_output(['go','version'], text=True).strip(), 'modules':modules,
            'runtime_sha256':args.runtime_sha256}, indent=2) + '\n')
        # Both variants install the same desktop ID and binary; switching variants
        # replaces the package, preserving user configuration and protocol routing.
        other = 'nightcord-desktop' if args.lite else 'nightcord-desktop-lite'
        write(stage / 'DEBIAN/control', f'''Package: {package}
Version: {args.version}
Section: net
Priority: optional
Architecture: amd64
Maintainer: 25-ji-code-de <nightcord@users.noreply.github.com>
Depends: libgtk-3-0 | libgtk-3-0t64, libgl1, libegl1, libopus0, libayatana-appindicator3-1, libsecret-1-0
Recommends: gnome-keyring | kwallet6 | kwalletmanager, fonts-noto-cjk, fonts-noto-color-emoji, xdg-desktop-portal
Conflicts: {other}
Replaces: {other}
Description: Native Nightcord desktop chat ({'lite' if args.lite else 'embedded official media'})
 Native Go and MyGo chat with desktop notifications and background operation.
''')
        deb = dist / f'{package}_{args.version}_amd64.deb'
        run('dpkg-deb', '--root-owner-group', '--build', str(stage), str(deb))
        if runtime:
            appdir = Path(tmp) / 'Nightcord.AppDir'
            shutil.copytree(stage / 'usr', appdir / 'usr')
            write(appdir / 'nightcord-desktop.desktop', entry('AppRun'))
            shutil.copyfile(icon, appdir / 'nightcord-desktop.png')
            (appdir / '.DirIcon').symlink_to('nightcord-desktop.png')
            # Preserve GTK/Wayland/DPI/IME selection. Do not force X11 or bundle
            # host-specific graphics drivers. A user desktop entry may point to
            # the stable AppImage file; never to its temporary mount directory.
            write(appdir / 'AppRun', '''#!/bin/sh
set -eu
appdir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
exec "$appdir/usr/bin/nightcord-desktop" "$@"
''', 0o755)
            squash = Path(tmp) / 'payload.squashfs'
            run('mksquashfs', str(appdir), str(squash), '-noappend', '-all-root', '-comp', 'gzip', '-processors', '2')
            image = dist / f'{package}-{args.version}-x86_64.AppImage'
            with image.open('wb') as target:
                target.write(runtime)
                with squash.open('rb') as payload: shutil.copyfileobj(payload, target)
            image.chmod(0o755)
    outputs = [dist / source_name, deb]
    if runtime: outputs.append(image)
    write(dist / f'SHA256SUMS-linux{suffix}.txt', ''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.name + '\n' for p in outputs))
    print('\n'.join(str(p) for p in outputs))

if __name__ == '__main__': main()
