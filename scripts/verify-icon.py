"""Check embedded PE icon payloads and the actual icons returned by Windows."""
from pathlib import Path
import ctypes as C
from ctypes import wintypes as W
import struct
from PIL import Image

root = Path(__file__).resolve().parents[1]

def api(dll, name, result, *params):
    fn = getattr(dll, name)
    fn.restype, fn.argtypes = result, params
    return fn

def capture_icon(handle, filename, size=32):
    user, gdi = C.WinDLL('user32', use_last_error=True), C.WinDLL('gdi32', use_last_error=True)
    class BitmapInfo(C.Structure):
        _fields_ = [('size', W.DWORD), ('width', W.LONG), ('height', W.LONG), ('planes', W.WORD), ('bits', W.WORD), ('compression', W.DWORD), ('image_size', W.DWORD), ('xppm', W.LONG), ('yppm', W.LONG), ('used', W.DWORD), ('important', W.DWORD)]
    dc = api(gdi, 'CreateCompatibleDC', W.HDC, W.HDC)(None)
    info = BitmapInfo(C.sizeof(BitmapInfo), size, -size, 1, 32)
    pixels = C.c_void_p()
    bitmap = api(gdi, 'CreateDIBSection', W.HBITMAP, W.HDC, C.c_void_p, W.UINT, C.POINTER(C.c_void_p), W.HANDLE, W.DWORD)(dc, C.byref(info), 0, C.byref(pixels), None, 0)
    assert bitmap and pixels.value, 'Cannot create icon capture bitmap'
    select = api(gdi, 'SelectObject', W.HANDLE, W.HDC, W.HANDLE)
    old = select(dc, bitmap)
    try:
        C.memset(pixels, 0, size * size * 4)
        assert api(user, 'DrawIconEx', W.BOOL, W.HDC, C.c_int, C.c_int, W.HICON, C.c_int, C.c_int, W.UINT, W.HBRUSH, W.UINT)(dc, 0, 0, handle, size, size, 0, None, 3), 'Cannot draw Windows icon'
        image = Image.frombytes('RGBA', (size, size), C.string_at(pixels, size * size * 4), 'raw', 'BGRA')
        colors = list(image.get_flattened_data())
        # Check the real purple and white logo, not merely a non-null HICON.
        purple = sum(130 < r < 175 and 60 < g < 110 and 130 < b < 180 for r, g, b, _ in colors)
        white = sum(min(r, g, b) > 230 for r, g, b, _ in colors)
        filename = Path(filename)
        filename.parent.mkdir(parents=True, exist_ok=True)
        image.save(filename)
        assert purple > size * size * .2 and white > size * size * .07, f'Windows returned a generic or blank icon: purple={purple}, white={white}'
    finally:
        select(dc, old)
        api(gdi, 'DeleteObject', W.BOOL, W.HANDLE)(bitmap)
        api(gdi, 'DeleteDC', W.BOOL, W.HDC)(dc)

def verify_executable(executable, output=None):
    executable = Path(executable).resolve()
    kernel = C.WinDLL('kernel32', use_last_error=True)
    load = api(kernel, 'LoadLibraryExW', W.HMODULE, W.LPCWSTR, W.HANDLE, W.DWORD)
    module = load(str(executable), None, 0x22)  # data/image resources only; never execute the module
    assert module, f'Cannot read PE resources: {C.get_last_error()}'
    def resource(kind, identifier):
        found = api(kernel, 'FindResourceW', W.HANDLE, W.HMODULE, C.c_void_p, C.c_void_p)(module, identifier, kind)
        assert found, f'Missing Windows resource {kind}/{identifier}'
        size = api(kernel, 'SizeofResource', W.DWORD, W.HMODULE, W.HANDLE)(module, found)
        loaded = api(kernel, 'LoadResource', W.HANDLE, W.HMODULE, W.HANDLE)(module, found)
        ptr = api(kernel, 'LockResource', C.c_void_p, W.HANDLE)(loaded)
        assert ptr and size
        return C.string_at(ptr, size)
    try:
        group = resource(14, 101)
        _, kind, count = struct.unpack_from('<HHH', group)
        assert kind == 1 and count == 9, (kind, count)
        expected = (root / 'internal/desktop/assets/application/nightcord.ico').read_bytes()
        sizes = []
        for index in range(count):
            w, h, _, _, _, _, size, identifier = struct.unpack_from('<BBBBHHIH', group, 6 + index * 14)
            ew, eh, _, _, _, _, esize, offset = struct.unpack_from('<BBBBHHII', expected, 6 + index * 16)
            assert (w, h, size) == (ew, eh, esize)
            assert resource(3, identifier) == expected[offset:offset + size], f'Wrong icon artwork for {w or 256}px'
            sizes.append(w or 256)
        assert sizes == [16, 20, 24, 32, 40, 48, 64, 128, 256], sizes
    finally:
        api(kernel, 'FreeLibrary', W.BOOL, W.HMODULE)(module)
    user, shell = C.WinDLL('user32'), C.WinDLL('shell32')
    large, small = W.HICON(), W.HICON()
    count = api(shell, 'ExtractIconExW', W.UINT, W.LPCWSTR, C.c_int, C.POINTER(W.HICON), C.POINTER(W.HICON), W.UINT)(str(executable), 0, C.byref(large), C.byref(small), 1)
    try:
        assert count in (1, 2) and large.value and small.value, 'Explorer icon extraction failed'
        output = Path(output or root / '.qa/window')
        capture_icon(large, output / 'exe-icon-32.png', 32)
        capture_icon(small, output / 'exe-icon-16.png', 16)
    finally:
        destroy = api(user, 'DestroyIcon', W.BOOL, W.HICON)
        if large.value: destroy(large)
        if small.value: destroy(small)
    return sizes

if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser()
    parser.add_argument('exe', type=Path, nargs='?', default=root / 'build/nightcord-desktop.exe')
    args = parser.parse_args()
    print('EXE icon verified: exact original artwork at', verify_executable(args.exe))
