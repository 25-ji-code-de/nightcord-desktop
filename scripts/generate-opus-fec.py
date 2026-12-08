"""Regenerate deterministic synthetic speech for native receive/FEC tests.

Uses the official libopus encoder through ctypes; no microphone or network.
Linux: system libopus. Windows: build/opus.dll from build-opus.ps1.
Only the test fixtures are changed, not the application's encoder settings.
"""
import base64
import ctypes as c
import ctypes.util
import json
import math
from pathlib import Path

root = Path(__file__).resolve().parents[1]
opus = c.CDLL(ctypes.util.find_library('opus') or str(root / 'build/opus.dll'))
opus.opus_get_version_string.restype = c.c_char_p
opus.opus_encoder_create.argtypes = [c.c_int, c.c_int, c.c_int, c.POINTER(c.c_int)]
opus.opus_encoder_create.restype = c.c_void_p
opus.opus_encoder_destroy.argtypes = [c.c_void_p]
opus.opus_encoder_ctl.argtypes = [c.c_void_p, c.c_int]  # remaining int is variadic
opus.opus_encode.argtypes = [c.c_void_p, c.POINTER(c.c_int16), c.c_int, c.POINTER(c.c_ubyte), c.c_int]

streams = []
for name, fec, durations, application in [
    ('speech-fec', 1, [960] * 8, 2048),
    ('speech-no-fec', 0, [960] * 8, 2048),
    ('long-loss', 1, [960, 960, 1920, 960, 960, 960], 2048),
    ('short-loss', 1, [960, 960, 480, 2880, 960, 960], 2048),
    ('celt', 1, [960] * 8, 2051),
]:
    status = c.c_int()
    encoder = opus.opus_encoder_create(48000, 1, application, c.byref(status))
    assert encoder and status.value == 0
    try:
        # OPUS_SET_BITRATE, SIGNAL=VOICE, INBAND_FEC, PACKET_LOSS_PERC.
        for request, value in [(4002, 24000), (4024, 3001), (4012, fec), (4014, 30)]:
            assert opus.opus_encoder_ctl(encoder, request, c.c_int(value)) == 0
        packets, offset = [], 0
        for samples in durations:
            pcm = (c.c_int16 * samples)()
            for i in range(samples):
                t = (offset + i) / 48000
                pcm[i] = int(6000 * sum(math.sin(2 * math.pi * 160 * h * t) / h for h in range(1, 7)))
            out = (c.c_ubyte * 4000)()
            size = opus.opus_encode(encoder, pcm, samples, out, len(out))
            assert size > 0
            packets.append(base64.b64encode(bytes(out[:size])).decode())
            offset += samples
        streams.append(dict(name=name, samples=durations, packets=packets))
    finally:
        opus.opus_encoder_destroy(encoder)
path = root / 'internal/desktop/testdata/opus-fec.json'
path.parent.mkdir(exist_ok=True)
path.write_text(json.dumps(dict(generator=opus.opus_get_version_string().decode(), streams=streams), indent=2) + '\n')
print(path)
