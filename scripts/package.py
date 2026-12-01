"""Package the Windows build with corresponding application and codec source."""
import argparse
from pathlib import Path
import hashlib
import json
import shutil
import stat
import subprocess
import tempfile
import zipfile
from source_files import source_files

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--lite', action='store_true')
options = parser.parse_args()
suffix = '-lite' if options.lite else ''
package_name = 'nightcord-windows-amd64' + suffix
executable_name = 'nightcord-desktop' + suffix + '.exe'
source_name = 'nightcord-desktop-source' + suffix + '.zip'

root = Path(__file__).resolve().parents[1]
# A fresh staging directory prevents obsolete files from leaking into releases.
(root / 'dist').mkdir(exist_ok=True)
staging = tempfile.TemporaryDirectory(prefix='nightcord-release-', dir=root / 'dist')
dist = Path(staging.name) / package_name
licenses = dist / 'licenses'
licenses.mkdir(parents=True, exist_ok=True)

def copy_asset(source, destination):
    # Go's module cache is read-only. Do not copy that flag into a reusable
    # release directory, and repair packages made by the old copy2 workflow.
    if destination.exists():
        destination.chmod(destination.stat().st_mode | stat.S_IWRITE)
    shutil.copyfile(source, destination)

for name in [executable_name, 'opus.dll']:
    copy_asset(root / 'build' / name, dist / name)
for name in ['README.md', 'PROGRESS.md', 'LICENSE', 'NOTICE', 'THIRD_PARTY.md', 'CONTRIBUTING.md', 'SECURITY.md', 'CODE_OF_CONDUCT.md']:
    copy_asset(root / name, dist / name)
shutil.copytree(root / 'docs', dist / 'docs')
for path in (root / 'licenses').iterdir():
    if path.is_file():
        copy_asset(path, licenses / path.name)

modules = (root / '.qa/modules.json').read_text(encoding='utf-8')
decoder = json.JSONDecoder()
versions = []
while modules.strip():
    entry, end = decoder.raw_decode(modules.lstrip())
    modules = modules.lstrip()[end:]
    if entry.get('Main'):
        continue
    versions.append({'path': entry['Path'], 'version': entry['Version']})
    directory = Path(entry['Dir']) if entry.get('Dir') else None
    if directory:
        found = [p for p in directory.iterdir() if p.is_file() and p.name.upper().startswith(('LICENSE', 'COPYING', 'NOTICE'))]
        for p in found:
            target = licenses / (entry['Path'].replace('/', '_') + '-' + p.name)
            copy_asset(p, target)

sourcezip = dist / source_name
with zipfile.ZipFile(sourcezip, 'w', zipfile.ZIP_DEFLATED) as archive:
    for path in source_files(root):
        if options.lite and path.relative_to(root).as_posix() == 'internal/desktop/assets/official/media.zip':
            continue
        archive.write(path, path.relative_to(root).as_posix())
copy_asset(sourcezip, root / 'dist' / source_name)
subprocess.run(['git', '-C', str(root / '.tools/opus-src'), 'archive', '--format=zip', '--prefix=opus-1.5.2/', '-o', str(dist / 'opus-1.5.2-source.zip'), 'HEAD'], check=True)
manifest = json.loads((root / 'build/opus-build.json').read_text(encoding='utf-8-sig'))
manifest.update({'variant': 'lite' if options.lite else 'embed', 'go': (root / '.qa/go-version.txt').read_text().strip(), 'modules': versions, 'sha256': {}})
for p in sorted(dist.rglob('*')):
    if p.is_file() and p.name != 'manifest.json':
        manifest['sha256'][p.relative_to(dist).as_posix()] = hashlib.sha256(p.read_bytes()).hexdigest()
(dist / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding='utf-8')
with zipfile.ZipFile(root / 'dist' / (package_name + '.zip'), 'w', zipfile.ZIP_DEFLATED) as archive:
    for p in sorted(dist.rglob('*')):
        if p.is_file(): archive.write(p, p.relative_to(dist.parent).as_posix())
staging.cleanup()
print(root / 'dist' / (package_name + '.zip'))
