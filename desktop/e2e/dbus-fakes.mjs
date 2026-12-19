// What the Linux run puts on its D-Bus session bus in place of a desktop, so
// the UI tests see the app's tray icon and notifications (WebDriver can't):
// - a notification server (org.freedesktop.Notifications) that writes down
//   every notification and can click one (the ActionInvoked signal);
// - a tray (org.kde.StatusNotifierWatcher) that the app's tray icon
//   (StatusNotifierItem) registers with, and through which the tests read
//   its tooltip, icon and menu, click the icon and choose menu items.
// The Windows build has neither: Windows' own tray and notifications.
import dbus from 'dbus-next'

const { Interface } = dbus.interface
const { Variant } = dbus

class Notifications extends Interface {
  constructor() {
    super('org.freedesktop.Notifications')
    this.shown = []
  }
  GetCapabilities() {
    return ['body', 'actions']
  }
  Notify(app, replaces, icon, summary, body, actions, hints, timeout) {
    const id = this.shown.length + 1
    this.shown.push({ id, app, summary, body, actions })
    return id
  }
  CloseNotification(id) {
    this.NotificationClosed(id, 3)
  }
  GetServerInformation() {
    return ['framepage-e2e', 'framepage', '1', '1.2']
  }
  ActionInvoked(id, key) {
    return [id, key]
  }
  NotificationClosed(id, reason) {
    return [id, reason]
  }
}
Notifications.configureMembers({
  methods: {
    GetCapabilities: { inSignature: '', outSignature: 'as' },
    Notify: { inSignature: 'susssasa{sv}i', outSignature: 'u' },
    CloseNotification: { inSignature: 'u', outSignature: '' },
    GetServerInformation: { inSignature: '', outSignature: 'ssss' },
  },
  signals: {
    ActionInvoked: { signature: 'us' },
    NotificationClosed: { signature: 'uu' },
  },
})

class Watcher extends Interface {
  constructor() {
    super('org.kde.StatusNotifierWatcher')
    this.items = []
  }
  RegisterStatusNotifierItem(service) {
    this.items.push(service)
    this.StatusNotifierItemRegistered(service)
  }
  RegisterStatusNotifierHost() {}
  get RegisteredStatusNotifierItems() {
    return this.items
  }
  get IsStatusNotifierHostRegistered() {
    return true
  }
  get ProtocolVersion() {
    return 0
  }
  StatusNotifierItemRegistered(service) {
    return service
  }
}
Watcher.configureMembers({
  methods: {
    RegisterStatusNotifierItem: { inSignature: 's', outSignature: '' },
    RegisterStatusNotifierHost: { inSignature: 's', outSignature: '' },
  },
  properties: {
    RegisteredStatusNotifierItems: { signature: 'as', access: 'read' },
    IsStatusNotifierHostRegistered: { signature: 'b', access: 'read' },
    ProtocolVersion: { signature: 'i', access: 'read' },
  },
  signals: { StatusNotifierItemRegistered: { signature: 's' } },
})

/** Starts the fakes on the session bus; resolves to the tests' handle on them. */
export async function startFakes() {
  const bus = dbus.sessionBus()
  const notifications = new Notifications()
  const watcher = new Watcher()
  bus.export('/org/freedesktop/Notifications', notifications)
  bus.export('/StatusNotifierWatcher', watcher)
  await bus.requestName('org.freedesktop.Notifications', dbus.NameFlag.DO_NOT_QUEUE)
  await bus.requestName('org.kde.StatusNotifierWatcher', dbus.NameFlag.DO_NOT_QUEUE)

  /** The tray icon registered last (the app's of this start). */
  async function item() {
    const service = watcher.items.at(-1)
    if (!service) throw new Error('no tray icon registered')
    const object = await bus.getProxyObject(service, '/StatusNotifierItem')
    return {
      object,
      props: object.getInterface('org.freedesktop.DBus.Properties'),
      sni: object.getInterface('org.kde.StatusNotifierItem'),
    }
  }
  const prop = async (name) => (await (await item()).props.Get('org.kde.StatusNotifierItem', name)).value

  async function menu() {
    const path = await prop('Menu')
    const object = await bus.getProxyObject(watcher.items.at(-1), path)
    return object.getInterface('com.canonical.dbusmenu')
  }
  const read = (v) => (v instanceof Variant ? v.value : v)
  /** The menu's items: their id, label, whether checked; separators as "-". */
  async function menuItems() {
    const [, layout] = await (await menu()).GetLayout(0, -1, [])
    return read(layout[2]).map((child) => {
      const [id, props] = read(child)
      const p = Object.fromEntries(Object.entries(props).map(([k, v]) => [k, read(v)]))
      return { id, label: p.type === 'separator' ? '-' : p.label, checked: p['toggle-state'] === 1 }
    })
  }

  return {
    notifications: () => notifications.shown,
    /** Clicks a notification, as the notification server reports a click. */
    click: (id) => notifications.ActionInvoked(id, 'default'),
    registered: () => watcher.items.length > 0,
    /** The tray icon's tooltip text (its description). */
    tooltip: async () => (await prop('ToolTip'))[3],
    /** The tray icon's picture: its width, height and ARGB bytes. */
    icon: async () => {
      const [[width, height, argb]] = await prop('IconPixmap')
      return { width, height, argb: Buffer.from(argb) }
    },
    /** A left click on the tray icon. */
    activate: async () => (await item()).sni.Activate(0, 0),
    menuItems,
    /** Chooses a menu item by its label. */
    choose: async (label) => {
      const items = await menuItems()
      const target = items.find((i) => i.label === label)
      if (!target) throw new Error(`no menu item "${label}" in ${JSON.stringify(items)}`)
      await (await menu()).Event(target.id, 'clicked', new Variant('s', ''), 0)
    },
    stop: () => bus.disconnect(),
  }
}
