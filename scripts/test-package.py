"""Exercise both release layouts using local dummy artifacts, never devices."""
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('source_files', ROOT / 'scripts/source_files.py')
sources = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sources)


class PackageVariants(unittest.TestCase):
    def test_layout_hashes_and_source_variants(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            for name in sources.ROOT_FILES:
                (root / name).write_text('fixture\n')
            for name in [*sources.SOURCE_DIRS, 'build', '.qa', '.tools/opus-src']:
                (root / name).mkdir(parents=True, exist_ok=True)
            for name in ['package.py', 'source_files.py']:
                shutil.copyfile(ROOT / 'scripts' / name, root / 'scripts' / name)
            (root / 'internal/desktop/assets/official').mkdir(parents=True)
            (root / 'internal/desktop/assets/official/media.zip').write_bytes(b'official fixture artwork')
            (root / 'internal/desktop/assets/official/manifest.json').write_text('{}')
            for name in ['nightcord-desktop.exe', 'nightcord-desktop-lite.exe', 'opus.dll']:
                (root / 'build' / name).write_bytes(name.encode())
            (root / 'build/opus-build.json').write_text('{}')
            (root / '.qa/modules.json').write_text('')
            (root / '.qa/go-version.txt').write_text('go-fixture')
            opus = root / '.tools/opus-src'
            subprocess.run(['git', 'init', '-q', str(opus)], check=True)
            (opus / 'LICENSE').write_text('fixture, not the real codec')
            subprocess.run(['git', '-C', str(opus), 'add', '.'], check=True)
            subprocess.run(['git', '-C', str(opus), '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'fixture'], check=True)
            for lite in [False, True]:
                suffix = '-lite' if lite else ''
                subprocess.run([sys.executable, str(root / 'scripts/package.py')] + (['--lite'] if lite else []), check=True, capture_output=True)
                name = 'nightcord-windows-amd64' + suffix
                executable = 'nightcord-desktop' + suffix + '.exe'
                source = 'nightcord-desktop-source' + suffix + '.zip'
                with zipfile.ZipFile(root / 'dist' / (name + '.zip')) as archive:
                    manifest = json.loads(archive.read(name + '/manifest.json'))
                    self.assertEqual(manifest['variant'], 'lite' if lite else 'embed')
                    self.assertEqual(archive.read(name + '/' + executable), executable.encode())
                    for path, checksum in manifest['sha256'].items():
                        self.assertEqual(hashlib.sha256(archive.read(name + '/' + path)).hexdigest(), checksum)
                    with zipfile.ZipFile(io.BytesIO(archive.read(name + '/' + source))) as sourcezip:
                        self.assertEqual('internal/desktop/assets/official/media.zip' in sourcezip.namelist(), not lite)
                        self.assertIn('internal/desktop/assets/official/manifest.json', sourcezip.namelist())
                self.assertTrue((root / 'dist' / source).exists())
            self.assertEqual(len(list((root / 'dist').glob('*.zip'))), 4)


if __name__ == '__main__':
    unittest.main()
