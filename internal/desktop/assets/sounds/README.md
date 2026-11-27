# Native alert cues

These files are the Nightcord web client's sounds at commit `c3fc4a3`, decoded to signed little-endian 16-bit stereo PCM at 48,000 Hz. The application embeds them and plays them through its native audio output. `sources.json` records source and output SHA256 hashes.

The five `se_notify_*` cues are original synthesized Nightcord assets introduced by `7ca6d4d` (2026-11-23), under AGPL-3.0-only. The original synthesis is in the web repository's `scripts/prepare-notification-sounds.py` and described in `docs/NOTIFICATION_SOUNDS.md`. Entry and voice cues use the existing web assets `se_nightcord_enter.mp3`, `se_cord.mp3`, and `se_dcord.mp3`, retaining their upstream resource attribution. Source project: https://github.com/25-ji-code-de/nightcord (The 25-ji-code-de Team).

Regenerate from a web checkout using `python scripts/sync-alert-sounds.py /path/to/nightcord-work` at the desktop repository root. Python and ffmpeg are build-time conversion tools; the committed PCM files are sufficient to build the application.
