# Design

- **A portable facade, kept small:** title, subtitle, body, silent, click. What only one platform knows is an
  option of its own type, such as `MacOS(MacOSNote{…})`. Options are accepted everywhere and ignored on the other
  platforms, so programs need no build tags.
- **macOS lives in go-macapp.** The notification center has one delegate per process, and the requirements on
  bundle and signature are those of the program as a whole. keryx passes on to `macapp/notify`; `AppKitOptions`,
  `AppKitNote` and `Notifier.AppKit` reach through to it and exist on darwin only.
- **keryx does not know systray,** and systray does not know keryx. A program without a tray can notify.
- **Windows: `Windows.UI.Notifications`, by hand.** It is part of Windows, so there is no runtime to install, and
  the few calls need no generated binding: `internal/winrt` has them. An unpackaged program only needs an
  AppUserModelID with a `DisplayName` in the registry of the user; no shortcut in the start menu. Without a COM
  server to start the program, a click reaches only a running one, which is what `OnClick` promises.
- **No cgo,** on any platform.

## Open

- **Windows:** starting the program with a click after it has ended needs a COM server that is registered.
- **Linux, BSD:** `org.freedesktop.Notifications` over D-Bus. Servers differ in what they support (actions, body
  markup, replacing); `GetCapabilities` tells.
- Whether actions become part of the portable API is decided when a second platform has them.
