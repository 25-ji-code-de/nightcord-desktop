"""Exercise the real Win32 window in an isolated, offline demo session.

Targets only the child process. The drag/double-click check briefly uses the
pointer over its foreground window, then restores the pointer. Captures use
PrintWindow, not a screenshot of the desktop.
"""
from pathlib import Path
import argparse
import ctypes as C
from ctypes import wintypes as W
import json
import subprocess
import tempfile
import time
from PIL import Image
import importlib.util

root = Path(__file__).resolve().parents[1]
icon_spec = importlib.util.spec_from_file_location('verify_icon', root / 'scripts/verify-icon.py')
icon_check = importlib.util.module_from_spec(icon_spec)
icon_spec.loader.exec_module(icon_check)
parser = argparse.ArgumentParser()
parser.add_argument('--exe', type=Path, default=root / 'build/nightcord-desktop.exe')
parser.add_argument('--panel', default='chat')
parser.add_argument('--width', type=int, default=1200)
parser.add_argument('--pointer', action='store_true', help='also verify drag/double-click using the pointer')
args = parser.parse_args()
out = root / '.qa/window'
out.mkdir(parents=True, exist_ok=True)
user, gdi = C.WinDLL('user32', use_last_error=True), C.WinDLL('gdi32', use_last_error=True)

def api(dll, name, result, *params):
    fn = getattr(dll, name)
    fn.restype, fn.argtypes = result, params
    return fn

callback = C.WINFUNCTYPE(W.BOOL, W.HWND, W.LPARAM)
enum_windows = api(user, 'EnumWindows', W.BOOL, callback, W.LPARAM)
enum_children = api(user, 'EnumChildWindows', W.BOOL, W.HWND, callback, W.LPARAM)
pid_of = api(user, 'GetWindowThreadProcessId', W.DWORD, W.HWND, C.POINTER(W.DWORD))
visible = api(user, 'IsWindowVisible', W.BOOL, W.HWND)
get_class = api(user, 'GetClassNameW', C.c_int, W.HWND, W.LPWSTR, C.c_int)
get_rect = api(user, 'GetWindowRect', W.BOOL, W.HWND, C.POINTER(W.RECT))
get_client = api(user, 'GetClientRect', W.BOOL, W.HWND, C.POINTER(W.RECT))
to_screen = api(user, 'ClientToScreen', W.BOOL, W.HWND, C.POINTER(W.POINT))
send = api(user, 'SendMessageW', C.c_ssize_t, W.HWND, W.UINT, W.WPARAM, W.LPARAM)
post = api(user, 'PostMessageW', W.BOOL, W.HWND, W.UINT, W.WPARAM, W.LPARAM)
iconic = api(user, 'IsIconic', W.BOOL, W.HWND)
zoomed = api(user, 'IsZoomed', W.BOOL, W.HWND)
show = api(user, 'ShowWindow', W.BOOL, W.HWND, C.c_int)
set_pos = api(user, 'SetWindowPos', W.BOOL, W.HWND, W.HWND, C.c_int, C.c_int, C.c_int, C.c_int, W.UINT)
get_dpi = api(user, 'GetDpiForWindow', W.UINT, W.HWND)
api(user, 'SetProcessDpiAwarenessContext', W.BOOL, W.HANDLE)(W.HANDLE(-4))
peek = api(user, 'PeekMessageW', W.BOOL, C.POINTER(W.MSG), W.HWND, W.UINT, W.UINT, W.UINT)
dispatch = api(user, 'DispatchMessageW', C.c_ssize_t, C.POINTER(W.MSG))

def pump():
    message = W.MSG()
    while peek(C.byref(message), None, 0, 0, 1):
        dispatch(C.byref(message))

def rect(hwnd, client=False):
    r = W.RECT()
    (get_client if client else get_rect)(hwnd, C.byref(r))
    return [r.left, r.top, r.right, r.bottom]

def children(hwnd):
    found = []
    @callback
    def visit(child, _):
        name = C.create_unicode_buffer(256)
        get_class(child, name, len(name))
        found.append({'hwnd': child, 'class': name.value, 'rect': rect(child), 'visible': bool(visible(child))})
        return True
    enum_children(hwnd, visit, 0)
    return found

def until(check, description, timeout=12):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        pump()
        if check(): return
        time.sleep(.01)
    raise AssertionError(description)

def point_param(x, y):
    return (int(x) & 0xffff) | ((int(y) & 0xffff) << 16)

def capture(hwnd, filename):
    r = rect(hwnd)
    width, height = r[2]-r[0], r[3]-r[1]
    dc = api(user, 'GetWindowDC', W.HDC, W.HWND)(hwnd)
    memory = api(gdi, 'CreateCompatibleDC', W.HDC, W.HDC)(dc)
    bitmap = api(gdi, 'CreateCompatibleBitmap', W.HBITMAP, W.HDC, C.c_int, C.c_int)(dc, width, height)
    select = api(gdi, 'SelectObject', W.HANDLE, W.HDC, W.HANDLE)
    previous = select(memory, bitmap)
    class Info(C.Structure):
        _fields_ = [('size', W.DWORD), ('width', W.LONG), ('height', W.LONG), ('planes', W.WORD), ('bits', W.WORD), ('compression', W.DWORD), ('image_size', W.DWORD), ('xppm', W.LONG), ('yppm', W.LONG), ('used', W.DWORD), ('important', W.DWORD)]
    try:
        assert api(user, 'PrintWindow', W.BOOL, W.HWND, W.HDC, W.UINT)(hwnd, memory, 2), 'PrintWindow failed'
        info = Info(C.sizeof(Info), width, -height, 1, 32)
        pixels = C.create_string_buffer(width * height * 4)
        select(memory, previous)
        assert api(gdi, 'GetDIBits', C.c_int, W.HDC, W.HBITMAP, W.UINT, W.UINT, C.c_void_p, C.c_void_p, W.UINT)(memory, bitmap, 0, height, pixels, C.byref(info), 0)
        image = Image.frombytes('RGB', (width, height), pixels.raw, 'raw', 'BGRX')
        image.save(filename)
        assert len(image.getcolors(width * height)) > 30, 'Window capture is blank'
    finally:
        select(memory, previous)
        api(gdi, 'DeleteObject', W.BOOL, W.HANDLE)(bitmap)
        api(gdi, 'DeleteDC', W.BOOL, W.HDC)(memory)
        api(user, 'ReleaseDC', C.c_int, W.HWND, W.HDC)(hwnd, dc)

with tempfile.TemporaryDirectory(prefix='nightcord-window-') as temp:
    mode = ['-server', 'http://127.0.0.1:1'] if args.panel == 'login' else ['-demo', '-panel', args.panel]
    process = subprocess.Popen([str(args.exe.resolve()), *mode, '-width', str(args.width), '-data', str(Path(temp)/'state.json')], cwd=args.exe.resolve().parent, creationflags=subprocess.CREATE_NO_WINDOW)
    hwnd = None
    try:
        def find():
            global hwnd
            @callback
            def visit(candidate, _):
                global hwnd
                pid = W.DWORD()
                pid_of(candidate, C.byref(pid))
                if pid.value == process.pid and visible(candidate):
                    hwnd = candidate
                    return False
                return True
            enum_windows(visit, 0)
            return hwnd is not None
        until(find, 'No app window appeared')
        time.sleep(1)
        scale = get_dpi(hwnd) / 96
        initial = rect(hwnd)
        client = rect(hwnd, True)
        origin = W.POINT()
        to_screen(hwnd, C.byref(origin))
        # A system caption would add roughly 31 DIPs above this origin.
        assert origin.y - initial[1] <= 2 * scale, (initial, origin.y)
        assert abs(client[2] / scale - args.width) <= 1, client
        child_windows = children(hwnd)
        surface = next(c['hwnd'] for c in child_windows if 'Surface' in c['class'])
        report = {'panel': args.panel, 'dpi': get_dpi(hwnd), 'window': initial, 'client': client, 'client_origin': [origin.x, origin.y], 'children': child_windows, 'checks': ['no system caption']}

        for kind, name, size in [(1, 'taskbar', 32), (0, 'small', 16)]:
            handle = send(hwnd, 0x7F, kind, get_dpi(hwnd))  # WM_GETICON
            assert handle, f'Window has no {name} icon'
            icon_check.capture_icon(handle, out / f'window-icon-{name}.png', size)
        report['checks'].append('original Nightcord taskbar and Alt+Tab window icons')
        print(json.dumps(report, ensure_ascii=True), flush=True)
        capture(hwnd, out / f'{args.panel}-{args.width}.png')
        with Image.open(out / f'{args.panel}-{args.width}.png') as screenshot:
            left, top = origin.x-initial[0], origin.y-initial[1]
            screenshot.crop((left, top, left+client[2], top+client[3])).save(out / f'{args.panel}-{args.width}-client.png')

        def click_dot(index):
            width = rect(hwnd, True)[2]
            y = (20.5 if width/scale <= 768 else 24.5) * scale
            x = width - (62-index*20)*scale
            # Exercise the actual Win11 snap proxy for the maximize dot.
            p = W.POINT(round(x), round(y))
            to_screen(hwnd, C.byref(p))
            for c in children(hwnd):
                l,t,r,b = c['rect']
                if c['visible'] and 'Caption' in c['class'] and l <= p.x < r and t <= p.y < b:
                    lp = point_param(p.x, p.y)
                    assert send(c['hwnd'], 0x84, 0, lp) == 9, 'Maximize region must return HTMAXBUTTON'
                    send(c['hwnd'], 0xA1, 9, lp)
                    send(c['hwnd'], 0xA2, 9, lp)
                    return
            lp = point_param(x, y)
            send(surface, 0x200, 0, lp)
            send(surface, 0x201, 1, lp)
            send(surface, 0x202, 0, lp)

        click_dot(1)
        until(lambda: zoomed(hwnd), 'Yellow dot did not maximize')
        time.sleep(.3)
        class MonitorInfo(C.Structure):
            _fields_ = [('size', W.DWORD), ('monitor', W.RECT), ('work', W.RECT), ('flags', W.DWORD)]
        monitor = api(user, 'MonitorFromWindow', W.HANDLE, W.HWND, W.DWORD)(hwnd, 2)
        info = MonitorInfo(C.sizeof(MonitorInfo))
        assert api(user, 'GetMonitorInfoW', W.BOOL, W.HANDLE, C.POINTER(MonitorInfo))(monitor, C.byref(info))
        top_left = W.POINT()
        to_screen(hwnd, C.byref(top_left))
        maximized = rect(hwnd, True)
        assert abs(top_left.y-info.work.top) <= 2 and abs(top_left.y+maximized[3]-info.work.bottom) <= 2, 'Maximized content overlaps taskbar'
        report['checks'].append('maximized client respects taskbar work area')
        capture(hwnd, out / f'{args.panel}-{args.width}-maximized.png')
        click_dot(1)
        until(lambda: not zoomed(hwnd), 'Yellow dot did not restore')
        time.sleep(.3)
        report['checks'].append('yellow maximize/restore through native hit target')
        click_dot(0)
        until(lambda: iconic(hwnd), 'Blue dot did not minimize')
        show(hwnd, 9)
        until(lambda: not iconic(hwnd), 'Window did not restore after minimize')
        time.sleep(.3)
        report['checks'].append('blue minimize')

        if args.pointer:
            # A posted mouse message does not set the physical button state that
            # the OS move loop needs. Exercise it with a real press, restricted to
            # this process's foreground header, and always restore the pointer.
            cursor = W.POINT()
            api(user, 'GetCursorPos', W.BOOL, C.POINTER(W.POINT))(C.byref(cursor))
            set_cursor = api(user, 'SetCursorPos', W.BOOL, C.c_int, C.c_int)
            mouse = api(user, 'mouse_event', None, W.DWORD, W.DWORD, W.DWORD, W.DWORD, C.c_size_t)
            foreground = api(user, 'GetForegroundWindow', W.HWND)
            api(user, 'SetForegroundWindow', W.BOOL, W.HWND)(hwnd)
            until(lambda: foreground() == hwnd, 'Cannot focus test window')
            drag_x = 10 if args.panel in ('settings', 'profile', 'voice', 'login') else (600 if args.width > 768 else 160)
            header = W.POINT(round(drag_x*scale), round(24*scale))
            to_screen(hwnd, C.byref(header))
            try:
                set_cursor(header.x, header.y)
                target = api(user, 'WindowFromPoint', W.HWND, W.POINT)(header)
                target_pid = W.DWORD()
                pid_of(target, C.byref(target_pid))
                assert target_pid.value == process.pid and foreground() == hwnd
                before_drag = rect(hwnd)
                mouse(2, 0, 0, 0, 0)
                time.sleep(.1)
                set_cursor(header.x+60, header.y+30)
                time.sleep(.15)
                mouse(4, 0, 0, 0, 0)
                until(lambda: abs(rect(hwnd)[0]-before_drag[0]-60) <= 2 and abs(rect(hwnd)[1]-before_drag[1]-30) <= 2, 'Header drag did not move the window', timeout=3)
                report['checks'].append('header drag moves native window')
                time.sleep(.6)
                assert foreground() == hwnd
                for _ in range(2):
                    mouse(2, 0, 0, 0, 0)
                    time.sleep(.03)
                    mouse(4, 0, 0, 0, 0)
                    time.sleep(.03)
                until(lambda: zoomed(hwnd), 'Header double click did not maximize', timeout=3)
                time.sleep(.2)
                click_dot(1)
                until(lambda: not zoomed(hwnd), 'Restore after double click failed')
                time.sleep(.2)
                report['checks'].append('header double click maximizes')
            finally:
                mouse(4, 0, 0, 0, 0)
                set_cursor(cursor.x, cursor.y)

        # Native top-edge hit testing must still expose sizing handles.
        edge = next(c for c in children(hwnd) if c['visible'] and 'Caption' in c['class'] and c['rect'][3]-c['rect'][1] <= 10*scale)
        l,t,r,b = edge['rect']
        for x, want in [(l+1, 13), ((l+r)//2, 12), (r-1, 14)]:
            assert send(edge['hwnd'], 0x84, 0, point_param(x, t+1)) == want
        report['checks'].append('top edge and corner resize hit targets')
        # Resize through the window manager and ensure controls follow it.
        r = rect(hwnd)
        set_pos(hwnd, None, 0, 0, r[2]-r[0]+80, r[3]-r[1]+20, 0x16)
        time.sleep(.3)
        assert rect(hwnd, True)[2] > client[2]
        click_dot(2)
        process.wait(timeout=12)
        assert process.returncode == 0, process.returncode
        assert (Path(temp)/'state.json').is_file(), 'Close did not persist state'
        report['checks'] += ['resize preserves controls', 'red close persists state and exits cleanly']
        (out / f'{args.panel}-{args.width}.json').write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding='utf-8')
        print('PASS: ' + ', '.join(report['checks']), flush=True)
    finally:
        if process.poll() is None:
            if hwnd: post(hwnd, 0x10, 0, 0)
            try: process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
