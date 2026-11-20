"""Verify the distributed ZIP in an isolated directory without dev tools in PATH."""
from pathlib import Path
import ctypes
import hashlib
import json
import os
import struct
import subprocess
import tempfile
import zipfile
import importlib.util

root = Path(__file__).resolve().parents[1]
icon_spec = importlib.util.spec_from_file_location('verify_icon', root / 'scripts/verify-icon.py')
icon_check = importlib.util.module_from_spec(icon_spec)
icon_spec.loader.exec_module(icon_check)
with tempfile.TemporaryDirectory(prefix='nightcord-package-') as temporary:
    target = Path(temporary)
    with zipfile.ZipFile(root / 'dist/nightcord-windows-amd64.zip') as archive:
        archive.extractall(target)
    package = target / 'nightcord-windows-amd64'
    icon_check.verify_executable(package / 'nightcord-desktop.exe', target / 'icons')
    manifest = json.loads((package / 'manifest.json').read_text(encoding='utf-8'))
    for name, expected in manifest['sha256'].items():
        actual = hashlib.sha256((package / name).read_bytes()).hexdigest()
        if actual != expected:
            raise RuntimeError(f'Checksum mismatch: {name}')
    environment = dict(os.environ)
    environment['PATH'] = str(Path(os.environ['SystemRoot']) / 'System32')
    image_path = target / 'snapshot.png'
    subprocess.run([str(package / 'nightcord-desktop.exe'), '-snapshot', str(image_path), '-width', '760', '-height', '540'], cwd=target, env=environment, check=True, timeout=45, creationflags=subprocess.CREATE_NO_WINDOW)
    image_data = image_path.read_bytes()
    if image_data[:8] != b'\x89PNG\r\n\x1a\n' or struct.unpack('>II', image_data[16:24]) != (760, 540):
        raise RuntimeError('Packaged native renderer did not produce the expected PNG')

    # Test the exact codec included in the ZIP, not the checkout fallback.
    library = ctypes.WinDLL(str(package / 'opus.dll'))
    library.opus_encoder_create.argtypes = [ctypes.c_int, ctypes.c_int, ctypes.c_int, ctypes.POINTER(ctypes.c_int)]
    library.opus_encoder_create.restype = ctypes.c_void_p
    library.opus_decoder_create.argtypes = [ctypes.c_int, ctypes.c_int, ctypes.POINTER(ctypes.c_int)]
    library.opus_decoder_create.restype = ctypes.c_void_p
    library.opus_encode.argtypes = [ctypes.c_void_p, ctypes.POINTER(ctypes.c_int16), ctypes.c_int, ctypes.POINTER(ctypes.c_ubyte), ctypes.c_int]
    library.opus_decode.argtypes = [ctypes.c_void_p, ctypes.POINTER(ctypes.c_ubyte), ctypes.c_int, ctypes.POINTER(ctypes.c_int16), ctypes.c_int, ctypes.c_int]
    library.opus_encoder_destroy.argtypes = [ctypes.c_void_p]
    library.opus_decoder_destroy.argtypes = [ctypes.c_void_p]
    status = ctypes.c_int()
    encoder = library.opus_encoder_create(48000, 1, 2048, ctypes.byref(status))
    if status.value or not encoder: raise RuntimeError('Packaged Opus encoder failed')
    decoder = library.opus_decoder_create(48000, 2, ctypes.byref(status))
    if status.value or not decoder: raise RuntimeError('Packaged Opus decoder failed')
    try:
        pcm = (ctypes.c_int16 * 960)()
        packet = (ctypes.c_ubyte * 4000)()
        size = library.opus_encode(encoder, pcm, 960, packet, 4000)
        if size <= 0: raise RuntimeError(f'Opus encode returned {size}')
        decoded = (ctypes.c_int16 * 1920)()
        count = library.opus_decode(decoder, packet, size, decoded, 960, 0)
        if count != 960: raise RuntimeError(f'Opus decode returned {count}')
    finally:
        library.opus_encoder_destroy(encoder)
        library.opus_decoder_destroy(decoder)
        ctypes.windll.kernel32.FreeLibrary.argtypes = [ctypes.c_void_p]
        ctypes.windll.kernel32.FreeLibrary(library._handle)
    print(f'Portable ZIP: {len(manifest["sha256"])} hashes, 9 embedded icon sizes, standalone native snapshot, Opus round trip passed.')
