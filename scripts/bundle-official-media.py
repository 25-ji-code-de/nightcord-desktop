"""Pin public Nightcord artwork for native, offline builds (Python + curl).

--refresh explicitly fetches catalogs/artwork, without cookies or credentials.
--check is offline and is required by build.ps1. Failed refresh never publishes
an incomplete bundle. Only the two catalogs' referenced PNGs are included.
"""
import argparse
import concurrent.futures
import datetime
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile
import urllib.parse
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DEST = ROOT / 'internal/desktop/assets/official'
EMOJI = ROOT / 'internal/desktop/assets/catalog/emoji.json'
BASELINE = '21b13ec14292c7ada34e30b6c53932bc8dbbd69d'
CATALOG = 'https://sticker.nightcord.de5.net/autocomplete.json'
MAX_ITEM = 8 << 20
MAX_TOTAL = 128 << 20


def digest(data):
    return hashlib.sha256(data).hexdigest()


def urls(emoji, stickers):
    quote = lambda s: urllib.parse.quote(s, safe='')
    result = {'https://emojis.nightcord.de5.net/' + quote(e['category']) + '/' + quote(e['name']) + '.png' for e in emoji}
    for category, items in stickers.items():
        for label in items:
            if not re.fullmatch(r'[A-Za-z0-9-]+_[^\[\]:\r\n]+', category + '_' + label):
                raise ValueError('Unrenderable sticker entry')
            result.add('https://sticker.nightcord.de5.net/stickers/' + quote(category.lower()) + '/' + quote(label) + '.png')
    return sorted(result)


def fetch(url):
    # curl's default public request is accepted by the official CDN. Disable
    # curlrc so local credentials/custom headers cannot leak into the bundle job.
    with tempfile.TemporaryDirectory(prefix='nightcord-fetch-') as temp:
        target = Path(temp) / 'body'
        subprocess.run(['curl', '--disable', '--fail', '--silent', '--show-error',
                        '--proto', '=https', '--max-time', '45', '--retry', '2',
                        '--max-filesize', str(MAX_ITEM), '--output', str(target), url], check=True)
        data = target.read_bytes()
        if not 0 < len(data) <= MAX_ITEM:
            raise ValueError('Invalid resource size: ' + url)
        return data


def verify(root=DEST):
    manifest = json.loads((root / 'manifest.json').read_text())
    raw = (root / 'stickers.json').read_bytes()
    assert manifest.get('verified_reference', manifest['baseline']) == BASELINE, 'Wrong web baseline'
    assert manifest['emoji_catalog_sha256'] == digest(EMOJI.read_bytes()), 'Emoji catalog changed; refresh bundle'
    assert manifest['sticker_catalog_sha256'] == digest(raw), 'Sticker catalog hash mismatch'
    expected = urls(json.loads(EMOJI.read_bytes()), json.loads(raw))
    assert sorted(manifest['resources']) == expected, 'Bundle does not cover the catalogs exactly'
    with zipfile.ZipFile(root / 'media.zip') as archive:
        hashes = {v['sha256'] for v in manifest['resources'].values()}
        assert len(archive.namelist()) == len(hashes) and set(archive.namelist()) == hashes, 'Unexpected or missing artwork'
        sizes = {}
        for name in sorted(hashes):
            item = archive.getinfo(name)
            assert 0 < item.file_size <= MAX_ITEM, 'Oversized artwork'
            data = archive.read(name)
            assert digest(data) == name and data.startswith(b'\x89PNG\r\n\x1a\n'), 'Corrupt artwork: ' + name
            sizes[name] = len(data)
        assert all(sizes[v['sha256']] == v['bytes'] for v in manifest['resources'].values())
        assert sum(sizes.values()) == manifest['unique_bytes'] <= MAX_TOTAL
        assert len(sizes) == manifest['unique_images']
    print(f"Verified {len(expected)} URLs / {len(sizes)} unique images, {sum(sizes.values())} bytes; archive {(root / 'media.zip').stat().st_size} bytes", flush=True)


def refresh(resume=False):
    # Keep the same wrong-SHA / dev / dirty-reference rejection as UI oracles.
    subprocess.run(['node', '--input-type=module', '-e',
                    "import {webReference} from './scripts/web-reference.mjs'; webReference(process.cwd());"], cwd=ROOT, check=True)
    emoji_raw = EMOJI.read_bytes()
    sticker_raw = fetch(CATALOG)
    emoji, stickers = json.loads(emoji_raw), json.loads(sticker_raw)
    sources = urls(emoji, stickers)
    print(f'Fetching {len(sources)} catalog resources', flush=True)
    resources, blobs = {}, {}
    # Reuse successful downloads on a failed/interrupted refresh; not embedded.
    cache = ROOT / '.qa/official-downloads'
    cache.mkdir(parents=True, exist_ok=True)
    def download(url):
        path = cache / digest(url.encode())
        data = path.read_bytes() if resume and path.exists() else fetch(url)
        if not data.startswith(b'\x89PNG\r\n\x1a\n'):
            raise ValueError('Expected PNG artwork: ' + url)
        path.write_bytes(data)
        return url, data
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
        for i, (url, data) in enumerate(pool.map(download, sources), 1):
            name = digest(data)
            blobs[name] = data
            resources[url] = {'sha256': name, 'bytes': len(data)}
            if i % 100 == 0:
                print(f'{i}/{len(sources)}', flush=True)
    total = sum(map(len, blobs.values()))
    if total > MAX_TOTAL:
        raise ValueError('Bundle exceeds size budget')
    manifest = dict(version=1, baseline=BASELINE, fetched_at=datetime.datetime.now(datetime.timezone.utc).isoformat(),
                    sticker_catalog_url=CATALOG, emoji_catalog_sha256=digest(emoji_raw), sticker_catalog_sha256=digest(sticker_raw),
                    emoji_count=len(emoji), sticker_count=sum(map(len, stickers.values())), unique_images=len(blobs),
                    unique_bytes=total, resources=resources)
    DEST.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=DEST.parent, prefix='official-stage-') as temp:
        stage = Path(temp)
        (stage / 'stickers.json').write_bytes(sticker_raw)
        (stage / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, sort_keys=True, indent=2) + '\n', encoding='utf-8')
        with zipfile.ZipFile(stage / 'media.zip', 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
            for name, data in sorted(blobs.items()):
                item = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
                item.compress_type = zipfile.ZIP_DEFLATED
                archive.writestr(item, data)
        verify(stage)
        DEST.mkdir(exist_ok=True)
        for name in ['media.zip', 'stickers.json', 'manifest.json']:
            (stage / name).replace(DEST / name)


if __name__ == '__main__':
    args = argparse.ArgumentParser(description=__doc__)
    mode = args.add_mutually_exclusive_group(required=True)
    mode.add_argument('--refresh', action='store_true')
    mode.add_argument('--check', action='store_true')
    args.add_argument('--resume', action='store_true', help='reuse public downloads from an interrupted refresh')
    options = args.parse_args()
    if options.resume and not options.refresh:
        args.error('--resume requires --refresh')
    refresh(options.resume) if options.refresh else verify()
