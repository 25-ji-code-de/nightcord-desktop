"""Build Windows icon resources from the original Nightcord application PNG."""
from pathlib import Path
import argparse
import shutil
import subprocess
from PIL import Image

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument('--windres', default=shutil.which('windres'))
args = parser.parse_args()
if not args.windres:
    parser.error('windres is required; add MinGW to PATH or pass --windres')
assets = root / 'internal/desktop/assets/application'
sizes = [(n, n) for n in (16, 20, 24, 32, 40, 48, 64, 128, 256)]
with Image.open(assets / 'nightcord.png') as source:
    source.convert('RGBA').save(assets / 'nightcord.ico', sizes=sizes)
subprocess.run([
    args.windres, '--input', 'internal/desktop/assets/application/nightcord.rc',
    '--input-format=rc', '--output-format=coff', '--target=pe-x86-64',
    '--output', 'cmd/nightcord/icon_windows_amd64.syso',
], cwd=root, check=True)
print('Windows icon: 9 sizes (16-256px), cmd/nightcord/icon_windows_amd64.syso')
