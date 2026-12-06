"""Copy only the reference UI sources and exact SVGs; never change the Web repo."""
from pathlib import Path
from html.parser import HTMLParser
import argparse
import hashlib
import json
import re
import shutil
import subprocess
import xml.etree.ElementTree as ET

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument('--source', type=Path, default=root / '.qa' / 'web-main')
args = parser.parse_args()
source = args.source.resolve()
expected = re.search(r"webReferenceCommit = '([0-9a-f]{40})'", (root / 'scripts/web-reference.mjs').read_text()).group(1)
def git(*args):
    return subprocess.check_output(['git', '-C', str(source), *args], text=True).strip()
if git('rev-parse', '--abbrev-ref', 'HEAD') not in ('main', 'HEAD') or git('rev-parse', 'HEAD') != expected or git('rev-parse', 'origin/main') != expected or git('status', '--porcelain'):
    parser.error(f'reference must be clean main@{expected}')
target = root / '.qa' / 'reference' / 'nightcord'
assets = root / 'internal' / 'desktop' / 'assets' / 'icons'
assets.mkdir(parents=True, exist_ok=True)
files = ['index.html', 'appearance.js', 'sidebar-features.js', 'composer-format.js',
         'user-profile.js', 'ui-autocomplete.js', 'emoji-service.js', 'emoji-data.js',
         'emoji-unicode-data.js', 'ui-sticker-service.js', 'LICENSE',
         'ui-manager.js', 'mention-service.js', 'sekai-renderer.js', 'voice-manager.js',
         'voice-ui.js', 'nako-ai-service.js', 'ai-config.js', 'nightcord.js',
         'icons/task-tools.svg', 'icons/task-tools-LICENSE.txt',
         'icons/composer-tools.svg', 'icons/lucide-LICENSE.txt']
files += [str(p.relative_to(source)) for p in (source / 'css').glob('*.css')]
files += [str(p.relative_to(source)) for p in (source / 'vendor/sekai-design').glob('*.css')]
for name in re.findall(r'(?:src|href)=["\']([^"\']+)["\']', (source / 'index.html').read_text()):
    name = name.split('?')[0].lstrip('/')
    if name.endswith(('.js', '.css')) and (source / name).is_file():
        files.append(name)
files = sorted(set(files))
manifest = {}
for name in files:
    path = source / name
    dest = target / name
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(path, dest)
    manifest[Path(name).as_posix()] = hashlib.sha256(path.read_bytes()).hexdigest()
for path in (source / 'icons/navigation').glob('*.svg'):
    shutil.copy2(path, assets / path.name)
for name in ['nightcord-logotype', 'nightcord-mark', 'task-printer', 'task-recorder']:
    shutil.copy2(source / 'icons' / (name + '.svg'), assets / (name + '.svg'))

ET.register_namespace('', 'http://www.w3.org/2000/svg')
for symbol in ET.parse(source / 'icons/task-tools.svg').getroot():
    svg = ET.Element('{http://www.w3.org/2000/svg}svg', {
        'viewBox': symbol.attrib['viewBox'], 'fill': 'none', 'stroke': 'currentColor',
        'stroke-width': '1.7', 'stroke-linecap': 'round', 'stroke-linejoin': 'round'})
    svg.extend(list(symbol))
    (assets / ('task-' + symbol.attrib['id'] + '-tool.svg')).write_bytes(ET.tostring(svg))

for symbol in ET.parse(source / 'icons/composer-tools.svg').getroot():
    svg = ET.Element('{http://www.w3.org/2000/svg}svg', {
        'viewBox': symbol.attrib['viewBox'], 'fill': 'none', 'stroke': 'currentColor',
        'stroke-width': '1.75', 'stroke-linecap': 'round', 'stroke-linejoin': 'round'})
    svg.extend(list(symbol))
    (assets / ('format-' + symbol.attrib['id'] + '.svg')).write_bytes(ET.tostring(svg))

class SVGExtractor(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=False)
        self.stack, self.active, self.parts = [], None, []
    def handle_starttag(self, tag, attrs):
        props = dict(attrs)
        if tag == 'svg' and self.active is None:
            parents = {a.get('id'): a for _, a in self.stack if a.get('id')}
            selectors = {'mentionBtn':'composer-at','formatBtn':'format','stickerBtn':'emoji',
                         'attachmentBtn':'attachment','navigation-profile-info':'info','navigation-friends':'friends'}
            self.active = next((name for key, name in selectors.items() if key in parents), None)
            if props.get('class') == 'server-chevron': self.active = 'chevron-down'
        if self.active: self.parts.append(self.get_starttag_text())
        if tag not in ('img','input','br','hr','link','meta','use','path','circle','rect','line','polyline','ellipse'):
            self.stack.append((tag, props))
    def handle_startendtag(self, tag, attrs):
        if self.active: self.parts.append(self.get_starttag_text())
    def handle_endtag(self, tag):
        if self.active:
            self.parts.append('</'+tag+'>')
            if tag == 'svg':
                svg = ''.join(self.parts).replace('<svg ', '<svg xmlns="http://www.w3.org/2000/svg" ', 1)
                (assets / (self.active+'.svg')).write_text(svg, encoding='utf-8')
                self.active, self.parts = None, []
        for i in range(len(self.stack)-1,-1,-1):
            if self.stack[i][0] == tag:
                self.stack = self.stack[:i]
                break
    def handle_data(self,data):
        if self.active: self.parts.append(data)

SVGExtractor().feed((source/'index.html').read_text(encoding='utf-8'))
(target/'manifest.json').write_text(json.dumps(manifest, indent=2), encoding='utf-8')
(target/'reference.json').write_text(json.dumps({'commit': expected, 'entry': 'index.html'}, indent=2) + '\n', encoding='utf-8')
print(f'Synced {len(files)} source files and original SVG assets.')
