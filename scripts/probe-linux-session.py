"""Disposable D-Bus notification/indicator fixture for the native Linux probe.
Run with /usr/bin/python3 inside dbus-run-session and Xvfb or Weston.
"""
import argparse
import importlib.util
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
        if not hints.get('suppress-sound') or 'image-data' not in hints or 'default' not in actions or hints.get('desktop-entry') != 'nightcord-desktop':
            errors.append('Notification missing image, launcher identity, silent hint or open action')
        GLib.timeout_add(100, self.activate)
        return 42
    def activate(self):
        self.ActivationToken(42, 'nightcord-fixture-token')
        self.ActionInvoked(42, 'default')
        return False
    @dbus.service.signal('org.freedesktop.Notifications', signature='us')
    def ActivationToken(self, ident, token): pass
    @dbus.service.signal('org.freedesktop.Notifications', signature='us')
    def ActionInvoked(self, ident, action): pass
    @dbus.service.method('org.freedesktop.Notifications', in_signature='u', out_signature='')
    def CloseNotification(self, ident): received.append('closed')

class Watcher(dbus.service.Object):
    present = True
    restore_menu = None
    item_proxy = None
    replacement = None
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def RestoreWindow(self):
        if self.restore_menu is None:
            GLib.timeout_add(50, lambda: (self.RestoreWindow(), False)[1])
            return
        proxy, item = self.restore_menu
        proxy.Event(dbus.Int32(item), 'clicked', dbus.Int32(0, variant_level=1), dbus.UInt32(0),
                    dbus_interface='com.canonical.dbusmenu',
                    reply_handler=lambda: received.append('menu-click'),
                    error_handler=lambda e: errors.append(str(e)))
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='s', out_signature='')
    def ClickIcon(self, method):
        if method not in ['Activate', 'SecondaryActivate'] or self.item_proxy is None:
            raise dbus.exceptions.DBusException('invalid icon operation')
        def activate():
            self.item_proxy.get_dbus_method(str(method), 'org.kde.StatusNotifierItem')(
                dbus.Int32(0), dbus.Int32(0), reply_handler=lambda: received.append(str(method)),
                error_handler=lambda e: errors.append(str(e)))
        self.item_proxy.ProvideXdgActivationToken('tray-fixture-token', dbus_interface='org.kde.StatusNotifierItem',
            reply_handler=activate, error_handler=lambda e: errors.append(str(e)))
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def RestartHost(self):
        bus.release_name('org.kde.StatusNotifierWatcher')
        def restart():
            connection = dbus.SessionBus(private=True)
            name = dbus.service.BusName('org.kde.StatusNotifierWatcher', connection)
            watcher = Watcher(connection, '/StatusNotifierWatcher')
            self.replacement = (connection, name, watcher)
            received.append('watcher-restart')
            return False
        GLib.timeout_add(3000, restart)
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def LoseHost(self): self.connection.release_name('org.kde.StatusNotifierWatcher')
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='b', out_signature='')
    def SetHost(self, present): self.present = bool(present)
    @dbus.service.method('org.kde.StatusNotifierWatcher', in_signature='s', out_signature='', sender_keyword='sender')
    def RegisterStatusNotifierItem(self, service, sender=None):
        received.append('tray')
        destination, path = (sender, service) if service.startswith('/') else (service, '/StatusNotifierItem')
        def inspect():
            proxy = bus.get_object(destination, path, introspect=False)
            self.item_proxy = proxy
            def icon_ready(properties):
                sizes = [(int(p[0]), int(p[1]), len(p[2])) for p in properties['IconPixmap']]
                if sizes != [(32,32,4096),(64,64,16384)] or properties['ItemIsMenu'] or properties['IconName']:
                    errors.append('Tray icon/activation properties incorrect: '+repr(sizes))
                else: received.append('pixmaps')
            proxy.GetAll('org.kde.StatusNotifierItem', dbus_interface='org.freedesktop.DBus.Properties',
                         reply_handler=icon_ready, error_handler=lambda e: errors.append(str(e)))
            def menu_ready(menu):
                menu_proxy = bus.get_object(destination, str(menu), introspect=False)
                def layout_ready(revision, layout):
                    labels = [str(item[1].get('label', '')) for item in layout[2]]
                    if labels != ['显示主窗口', '暂停桌面通知一小时／恢复', '退出 Nightcord']:
                        errors.append('Tray exported incorrect menu: '+repr(labels))
                    else:
                        received.append('menu')
                        self.restore_menu = (menu_proxy, int(layout[2][0][0]))
                menu_proxy.GetLayout(dbus.Int32(0), dbus.Int32(-1), dbus.Array([], signature='s'), dbus_interface='com.canonical.dbusmenu', reply_handler=layout_ready, error_handler=lambda e: errors.append(str(e)))
            proxy.Get('org.kde.StatusNotifierItem', 'Menu', dbus_interface='org.freedesktop.DBus.Properties', reply_handler=menu_ready, error_handler=lambda e: errors.append(str(e)))
            return False
        GLib.timeout_add(300, inspect)
    @dbus.service.method('org.kde.StatusNotifierWatcher', in_signature='s', out_signature='')
    def RegisterStatusNotifierHost(self, host): pass
    @dbus.service.method('org.freedesktop.DBus.Properties', in_signature='ss', out_signature='v')
    def Get(self, interface, prop):
        return {'IsStatusNotifierHostRegistered':self.present, 'ProtocolVersion':0, 'RegisteredStatusNotifierItems':dbus.Array([],signature='s')}[prop]

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('binary')
parser.add_argument('--no-panel', action='store_true')
parser.add_argument('--watcher-only', action='store_true', default=os.getenv('NIGHTCORD_PROBE_MODE') == 'watcher-only')
args=parser.parse_args()
args.no_panel = args.no_panel or os.getenv('NIGHTCORD_PROBE_MODE') == 'no-panel'
notify_name=dbus.service.BusName('org.freedesktop.Notifications',bus)
notifications=Notifications(bus,'/org/freedesktop/Notifications')
portal_enabled = os.getenv('NIGHTCORD_PROBE_PORTAL') == '1'
if portal_enabled:
    spec = importlib.util.spec_from_file_location('probe_portal', Path(__file__).with_name('probe-linux-portal.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    portal_name = dbus.service.BusName('org.freedesktop.portal.Desktop', bus)
    portal = module.Portal(bus, received, errors)
if not args.no_panel:
    watcher_name=dbus.service.BusName('org.kde.StatusNotifierWatcher',bus)
    watcher=Watcher(bus,'/StatusNotifierWatcher')
    watcher.present = not args.watcher_only
with tempfile.TemporaryDirectory(prefix='nightcord-probe-') as tmp:
    env=dict(os.environ, XDG_CONFIG_HOME=tmp, NIGHTCORD_LINUX_PROBE='1', NIGHTCORD_PROBE_PANEL='0' if args.no_panel or args.watcher_only else '1')
    child=subprocess.Popen([str(Path(args.binary).resolve())], env=env)
    def poll():
        if child.poll() is not None: loop.quit(); return False
        return True
    def timeout():
        errors.append('probe timed out'); child.kill(); loop.quit(); return False
    GLib.timeout_add(100,poll)
    GLib.timeout_add_seconds(60,timeout)
    loop.run()
    code=child.wait()
    if code: errors.append('native process exit '+str(code))
    for expected in (['notification','closed'] if args.no_panel else ['tray','menu','notification','closed']):
        if expected not in received: errors.append('missing '+expected)
    if not args.no_panel and not args.watcher_only:
        for expected in ['menu-click','pixmaps','Activate','SecondaryActivate','watcher-restart']:
            if expected not in received: errors.append('missing '+expected)
        if received.count('tray') < 2: errors.append('tray did not re-register')
    if list(Path(tmp).glob('autostart/*.desktop')): errors.append('autostart entry leaked')
if portal_enabled:
    for expected in ['portal-register', 'portal-denied', 'portal-bound', 'portal-rebind', 'portal-activate', 'portal-close']:
        if expected not in received: errors.append('missing '+expected)
if errors: raise SystemExit('\n'.join(errors))
print('PASS: D-Bus notification icon/action/silence and persistent tray menu', received)
