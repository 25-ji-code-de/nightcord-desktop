"""Convert the web client's cues to native stereo PCM; requires ffmpeg.

Usage: python scripts/sync-alert-sounds.py /path/to/nightcord-work
SPDX-License-Identifier: AGPL-3.0-only
"""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

source = Path(sys.argv[1])
target = Path(__file__).resolve().parents[1] / 'internal/desktop/assets/sounds'
target.mkdir(parents=True, exist_ok=True)
files = {kind: f'se_notify_{kind}.mp3' for kind in ('message', 'mention', 'reply', 'online', 'offline')}
files.update(enter='se_nightcord_enter.mp3', join='se_cord.mp3', quit='se_dcord.mp3')
manifest = {}
for kind, name in files.items():
    output = target / f'{kind}.pcm'
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', str(source / name),
                    '-f', 's16le', '-acodec', 'pcm_s16le', '-ar', '48000', '-ac', '2', str(output)], check=True)
    manifest[kind] = {'source': name, 'source_sha256': hashlib.sha256((source / name).read_bytes()).hexdigest(),
                      'pcm_sha256': hashlib.sha256(output.read_bytes()).hexdigest()}
(target / 'sources.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
