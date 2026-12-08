#!/bin/sh
# Uses only a disposable graphical session, D-Bus and fixture data.
set -eu
binary=${1:?test binary required}
backend=${2:-x11}
export GDK_BACKEND="$backend" NO_AT_BRIDGE=1
export GDK_SCALE=${GDK_SCALE:-1}
probe_tmp=$(mktemp -d)
export XDG_RUNTIME_DIR="$probe_tmp/runtime" XDG_DATA_HOME="$probe_tmp/data" XDG_CONFIG_HOME="$probe_tmp/config"
mkdir -p "$XDG_RUNTIME_DIR" "$XDG_DATA_HOME" "$XDG_CONFIG_HOME"
chmod 700 "$XDG_RUNTIME_DIR"
weston_pid=
cleanup() {
    if [ -n "$weston_pid" ]; then kill "$weston_pid" 2>/dev/null || true; wait "$weston_pid" 2>/dev/null || true; fi
    rm -rf "$probe_tmp"
}
trap cleanup EXIT INT TERM
if [ "$backend" = wayland ]; then
    export WAYLAND_DISPLAY=nightcord-probe
    # Wayland uses the compositor output scale after a surface is remapped;
    # GDK_SCALE alone can silently return to 1 after hide/show.
    weston --backend=headless-backend.so --socket="$WAYLAND_DISPLAY" --idle-time=0 --width=1600 --height=1200 --scale="$GDK_SCALE" --log="$probe_tmp/weston.log" &
    weston_pid=$!
    count=0
    while [ ! -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; do
        count=$((count + 1))
        if [ "$count" -gt 100 ]; then cat "$probe_tmp/weston.log"; exit 1; fi
        sleep 0.1
    done
    exec_mode=direct
else
    exec_mode=xvfb
fi
# The keyring daemon inherits isolated data directories and is terminated when
# the disposable D-Bus session ends. The password is only a test fixture.
run_probe='if command -v gnome-keyring-daemon >/dev/null; then printf "%s" "nightcord-fixture" | gnome-keyring-daemon --unlock --components=secrets >/dev/null; export NIGHTCORD_PROBE_KEYRING=1; fi; exec /usr/bin/python3 scripts/probe-linux-session.py "$1"'
if [ "$exec_mode" = xvfb ]; then
    xvfb-run -a dbus-run-session -- sh -c "$run_probe" sh "$binary"
else
    dbus-run-session -- sh -c "$run_probe" sh "$binary"
fi
