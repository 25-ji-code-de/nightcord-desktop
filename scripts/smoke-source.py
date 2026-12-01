"""Build the distributed sources outside the original checkout."""
import argparse
from pathlib import Path
import os
import subprocess
import tempfile
import zipfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--lite', action='store_true')
options = parser.parse_args()
suffix = '-lite' if options.lite else ''
package_name = 'nightcord-windows-amd64' + suffix
executable_name = 'nightcord-desktop' + suffix + '.exe'
source_name = 'nightcord-desktop-source' + suffix + '.zip'

root = Path(__file__).resolve().parents[1]
environment = dict(os.environ)
local_go = root / '.tools/go'
if (local_go / 'bin/go.exe').exists():
    # Reuse only the installed toolchain/module cache, never application files.
    environment['GOROOT'] = str(local_go)
    environment['GOPATH'] = str(root / '.tools/gopath')
    environment['PATH'] = str(local_go / 'bin') + os.pathsep + environment['PATH']
environment['CGO_ENABLED'] = '0'
with tempfile.TemporaryDirectory(prefix='nightcord-source-') as temporary:
    target = Path(temporary)
    with zipfile.ZipFile(root / 'dist' / source_name) as archive:
        names = archive.namelist()
        if any(name.startswith(('.qa/', '.tools/', 'build/', 'dist/')) or Path(name).suffix in {'.exe', '.dll', '.syso'} for name in names):
            raise RuntimeError('Generated or private files in source ZIP')
        archive.extractall(target)
    subprocess.run(['python', 'scripts/check-source.py'], cwd=target, env=environment, check=True)
    subprocess.run(['powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', 'scripts/build.ps1'] + (['-Lite'] if options.lite else []), cwd=target, env=environment, check=True, timeout=600)
    if not (target / 'build/opus.dll').is_file():
        raise RuntimeError('Source build did not produce Opus')
    subprocess.run([str(target / 'build' / executable_name), '-snapshot', str(target / 'snapshot.png')], cwd=target, env=environment, check=True, timeout=45, creationflags=subprocess.CREATE_NO_WINDOW)
    if not (target / 'snapshot.png').read_bytes().startswith(b'\x89PNG\r\n\x1a\n'):
        raise RuntimeError('Rebuilt source did not render a snapshot')
print('Source ZIP: clean Opus checkout/build, icon generation, CGO-disabled application build and native snapshot passed.')
