"""Isolated GlobalShortcuts portal fixture; never grants a real system shortcut.
Implements the public request/session protocol used by MyGo on Wayland.
"""
import dbus
import dbus.service
from gi.repository import GLib

BASE = '/org/freedesktop/portal/desktop'
SHORTCUTS = 'org.freedesktop.portal.GlobalShortcuts'

class Request(dbus.service.Object):
    @dbus.service.signal('org.freedesktop.portal.Request', signature='ua{sv}')
    def Response(self, code, results): pass

class Session(dbus.service.Object):
    def __init__(self, bus, path, received):
        super().__init__(bus, path)
        self.received = received
    @dbus.service.method('org.freedesktop.portal.Session', in_signature='', out_signature='')
    def Close(self): self.received.append('portal-close')

class Portal(dbus.service.Object):
    def __init__(self, bus, received, errors):
        super().__init__(bus, BASE)
        self.bus, self.received, self.errors = bus, received, errors
        self.objects, self.session, self.shortcut = [], '', ''
        self.bindings = 0
    @dbus.service.method('org.freedesktop.host.portal.Registry', in_signature='sa{sv}', out_signature='')
    def Register(self, app_id, options):
        if str(app_id) != 'nightcord-desktop':
            self.errors.append('wrong portal application identity: '+str(app_id))
        self.received.append('portal-register')
    @dbus.service.method('org.freedesktop.DBus.Properties', in_signature='ss', out_signature='v')
    def Get(self, interface, prop):
        if interface == SHORTCUTS and prop == 'version': return dbus.UInt32(1)
        raise dbus.exceptions.DBusException('unknown property', name='org.freedesktop.DBus.Error.UnknownProperty')
    @dbus.service.method('org.freedesktop.portal.Settings', in_signature='as', out_signature='a{sa{sv}}')
    def ReadAll(self, namespaces): return {}
    def respond(self, sender, options, code, results):
        owner = sender.lstrip(':').replace('.', '_')
        path = BASE + '/request/' + owner + '/' + str(options['handle_token'])
        request = Request(self.bus, path)
        self.objects.append(request)
        def finish(): request.Response(code, results); return False
        GLib.timeout_add(100, finish)
        return dbus.ObjectPath(path)
    @dbus.service.method(SHORTCUTS, in_signature='a{sv}', out_signature='o', sender_keyword='sender')
    def CreateSession(self, options, sender=None):
        owner = sender.lstrip(':').replace('.', '_')
        # Unique sessions let the probe detect signals from a closed session.
        self.session = BASE + '/session/' + owner + '/probe' + str(len(self.objects))
        self.objects.append(Session(self.bus, self.session, self.received))
        return self.respond(sender, options, 0, {'session_handle': dbus.String(self.session)})
    @dbus.service.method(SHORTCUTS, in_signature='oa(sa{sv})sa{sv}', out_signature='o', sender_keyword='sender')
    def BindShortcuts(self, session, shortcuts, parent, options, sender=None):
        self.bindings += 1
        self.shortcut = str(shortcuts[0][0])
        if str(shortcuts[0][1].get('description', '')) != '显示 Nightcord 主窗口':
            self.errors.append('portal description missing')
        if self.bindings == 1:
            self.received.append('portal-denied')
            return self.respond(sender, options, 1, {})
        self.received.append('portal-bound')
        return self.respond(sender, options, 0, {'shortcuts': self.keys('Super+N')})
    def keys(self, label):
        return dbus.Array([(self.shortcut, {'trigger_description': dbus.String(label)})], signature='(sa{sv})')
    @dbus.service.signal(SHORTCUTS, signature='oa(sa{sv})')
    def ShortcutsChanged(self, session, shortcuts): pass
    @dbus.service.signal(SHORTCUTS, signature='osta{sv}')
    def Activated(self, session, shortcut, timestamp, options): pass
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def Rebind(self):
        self.received.append('portal-rebind')
        self.ShortcutsChanged(self.session, self.keys('Super+M'))
    @dbus.service.method('net.de5.nightcord.Probe', in_signature='', out_signature='')
    def Activate(self):
        self.received.append('portal-activate')
        self.Activated(self.session, self.shortcut, dbus.UInt64(1), {})
