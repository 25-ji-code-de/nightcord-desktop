"""The public source distribution, shared by packaging and repository checks."""
from pathlib import Path

ROOT_FILES = (
    '.gitignore', '.gitattributes', '.editorconfig', 'go.mod', 'go.sum',
    'README.md', 'PROGRESS.md', 'LICENSE', 'NOTICE', 'THIRD_PARTY.md',
    'CONTRIBUTING.md', 'SECURITY.md', 'CODE_OF_CONDUCT.md',
)
SOURCE_DIRS = ('.github', 'cmd', 'internal', 'scripts', 'docs', 'licenses')
EXCLUDED_DIRS = {'node_modules', '__pycache__', '.venv', '.git'}
GENERATED_SUFFIXES = {'.exe', '.dll', '.syso', '.pyc', '.pyo', '.log', '.test'}


def source_files(root: Path):
    for name in ROOT_FILES:
        path = root / name
        if not path.is_file():
            raise FileNotFoundError(f'Missing source file: {name}')
        yield path
    for name in SOURCE_DIRS:
        for path in sorted((root / name).rglob('*')):
            relative = path.relative_to(root)
            if path.is_file() and not EXCLUDED_DIRS.intersection(relative.parts) and path.suffix.lower() not in GENERATED_SUFFIXES:
                yield path
