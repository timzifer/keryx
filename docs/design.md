# Design

- **A portable facade, kept small:** title, subtitle, body, silent, click. What only one platform knows is an
  option of its own type, such as `MacOS(MacOSNote{…})`. Options are accepted everywhere and ignored on the other
  platforms, so programs need no build tags.
- **macOS lives in go-macapp.** The notification center has one delegate per process, and the requirements on
  bundle and signature are those of the program as a whole. keryx passes on to `macapp/notify`; `AppKitOptions`,
  `AppKitNote` and `Notifier.AppKit` reach through to it and exist on darwin only.
- **keryx does not know systray,** and systray does not know keryx. A program without a tray can notify.
- **No cgo,** on any platform.

## Open

- **Windows:** toasts through WinRT. To be tried first: whether they work without the runtime of WinUI, and what
  an unpackaged program has to register. The fallback is the balloon of a tray icon, which needs an icon.
- **Linux, BSD:** `org.freedesktop.Notifications` over D-Bus. Servers differ in what they support (actions, body
  markup, replacing); `GetCapabilities` tells.
- Whether actions become part of the portable API is decided when a second platform has them.
