"""Disposable D-Bus notification/indicator fixture for the native Linux probe.
Run with /usr/bin/python3 inside dbus-run-session and Xvfb or Weston.
"""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile
import dbus
import dbus.service
from dbus.mainloop.glib import DBusGMainLoop
from gi.repository import GLib

DBusGMainLoop(set_as_default=True)
bus = dbus.SessionBus()
loop = GLib.MainLoop()
errors = []
received = []
class Notifications(dbus.service.Object):
    @dbus.service.method('org.freedesktop.Notifications', in_signature='', out_signature='as')
    def GetCapabilities(self): return ['actions', 'body', 'icon-static']
    @dbus.service.method('org.freedesktop.Notifications', in_signature='', out_signature='ssss')
    def GetServerInformation(self): return ('fixture', 'Nightcord', '1', '1.2')
    @dbus.service.method('org.freedesktop.Notifications', in_signature='susssasa{sv}i', out_signature='u')
    def Notify(self, app, replaces, icon, title, body, actions, hints, timeout):
        received.append('notification')
        if not hints.get('suppress-sound') or 'image-data' not in hints or 'default' not in actions:
            errors.append('Notification missing image, silent hint or open action')
        GLib.timeout_add(100, self.activate)
        return 42
    def activate(self): self.ActionInvoked(42, 'default'); return False
    @dbus.service.signal('org.freedesktop.Notifications', signature='us')
    def ActionInvoked(self, ident, action): pass
    @dbus.service.method('org.freedesktop.Notifications', in_signature='u', out_signature='')
    def CloseNotification(self, ident): received.append('closed')

class Watcher(dbus.service.Object):
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def LoseHost(self): bus.release_name('org.kde.StatusNotifierWatcher')
    @dbus.service.method('org.kde.StatusNotifierWatcher', in_signature='s', out_signature='', sender_keyword='sender')
    def RegisterStatusNotifierItem(self, service, sender=None):
        received.append('tray')
        destination, path = (sender, service) if service.startswith('/') else (service, '/StatusNotifierItem')
        def inspect():
            proxy = bus.get_object(destination, path, introspect=False)
            def menu_ready(menu):
                menu_proxy = bus.get_object(destination, str(menu), introspect=False)
                def layout_ready(revision, layout):
                    labels = [str(item[1].get('label', '')) for item in layout[2]]
                    if labels != ['显示主窗口', '暂停桌面通知一小时／恢复', '退出 Nightcord']:
                        errors.append('Tray exported incorrect menu: '+repr(labels))
                    else: received.append('menu')
                menu_proxy.GetLayout(dbus.Int32(0), dbus.Int32(-1), dbus.Array([], signature='s'), dbus_interface='com.canonical.dbusmenu', reply_handler=layout_ready, error_handler=lambda e: errors.append(str(e)))
            proxy.Get('org.kde.StatusNotifierItem', 'Menu', dbus_interface='org.freedesktop.DBus.Properties', reply_handler=menu_ready, error_handler=lambda e: errors.append(str(e)))
            return False
        GLib.timeout_add(300, inspect)
    @dbus.service.method('org.kde.StatusNotifierWatcher', in_signature='s', out_signature='')
    def RegisterStatusNotifierHost(self, host): pass
    @dbus.service.method('org.freedesktop.DBus.Properties', in_signature='ss', out_signature='v')
    def Get(self, interface, prop):
        return {'IsStatusNotifierHostRegistered':True, 'ProtocolVersion':0, 'RegisteredStatusNotifierItems':dbus.Array([],signature='s')}[prop]

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('binary')
parser.add_argument('--no-panel', action='store_true')
args=parser.parse_args()
notify_name=dbus.service.BusName('org.freedesktop.Notifications',bus)
notifications=Notifications(bus,'/org/freedesktop/Notifications')
if not args.no_panel:
    watcher_name=dbus.service.BusName('org.kde.StatusNotifierWatcher',bus)
    watcher=Watcher(bus,'/StatusNotifierWatcher')
with tempfile.TemporaryDirectory(prefix='nightcord-probe-') as tmp:
    env=dict(os.environ, XDG_CONFIG_HOME=tmp, NIGHTCORD_LINUX_PROBE='1', NIGHTCORD_PROBE_PANEL='0' if args.no_panel else '1')
    child=subprocess.Popen([str(Path(args.binary).resolve())], env=env)
    def poll():
        if child.poll() is not None: loop.quit(); return False
        return True
    def timeout():
        errors.append('probe timed out'); child.kill(); loop.quit(); return False
    GLib.timeout_add(100,poll)
    GLib.timeout_add_seconds(30,timeout)
    loop.run()
    code=child.wait()
    if code: errors.append('native process exit '+str(code))
    for expected in (['notification'] if args.no_panel else ['tray','menu','notification']):
        if expected not in received: errors.append('missing '+expected)
    if list(Path(tmp).glob('autostart/*.desktop')): errors.append('autostart entry leaked')
if errors: raise SystemExit('\n'.join(errors))
print('PASS: D-Bus notification icon/action/silence and persistent tray menu', received)
