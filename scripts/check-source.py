"""Check the publishable file set without printing possible credential values."""
from pathlib import Path
import re
import json
import subprocess
import sys
from source_files import source_files

root = Path(__file__).resolve().parents[1]
files = list(source_files(root))
problems = []
secret_patterns = [
    re.compile(rb'-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----'),
    re.compile(rb'\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{50,}|AKIA[A-Z0-9]{16})\b'),
]
for path in files:
    relative = path.relative_to(root).as_posix()
    if path.name.startswith('.env') or path.name.startswith('state.json') or path.suffix in {'.sekai-pass', '.pem', '.key', '.pfx', '.p12'}:
        problems.append(f'Local data in source set: {relative}')
    data = path.read_bytes()
    if data[:2] == b'MZ' or data[:4] == b'\x7fELF':
        problems.append(f'Compiled executable in source set: {relative}')
    if any(pattern.search(data) for pattern in secret_patterns):
        problems.append(f'Possible credential in: {relative}')
    if path.suffix in {'.md', '.py', '.ps1', '.go', '.json', '.mjs', '.yml'}:
        if re.search(rb'[A-Za-z]:[/\\](?:Users|dev)[/\\]', data):
            problems.append(f'Absolute developer path in: {relative}')
    if path.suffix == '.md':
        for link in re.findall(r'\[[^\]]*\]\(([^)]+)\)', data.decode('utf-8')):
            if '://' in link or link.startswith('#'):
                continue
            target = link.split('#', 1)[0]
            if target and not (path.parent / target).exists():
                problems.append(f'Broken local link in {relative}: {target}')

# Match the organization's author/repository/license convention for the
# optional Node tools too; the application itself is a Go module.
metadata = json.loads((root / 'scripts/package.json').read_text())
module = (root / 'go.mod').read_text().splitlines()[0].removeprefix('module ')
if metadata.get('author') != 'The 25-ji-code-de Team':
    problems.append('Visual tool author differs from the organization convention')
if metadata.get('license') != 'AGPL-3.0-only' or 'GNU AFFERO GENERAL PUBLIC LICENSE' not in (root / 'LICENSE').read_text():
    problems.append('Visual tool license differs from the application license')
if metadata.get('repository', {}).get('url') != f'git+https://{module}.git':
    problems.append('Visual tool repository differs from the Go module')

# Include untracked files in a new checkout, and tracked ignored files that
# may have been force-added, while excluding ordinary local output.
index = subprocess.run(['git', '-C', str(root), 'ls-files', '--cached', '--others', '--exclude-standard', '-z'], capture_output=True)
if index.returncode == 0:
    allowed = {p.relative_to(root).as_posix() for p in files}
    for name in index.stdout.decode().split('\0'):
        if name and name not in allowed:
            problems.append(f'Unexpected tracked file: {name}')
if problems:
    print('\n'.join(problems), file=sys.stderr)
    sys.exit(1)
print(f'Source check passed: {len(files)} files; no generated executables, local state or recognized credentials.')
