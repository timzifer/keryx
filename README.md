# keryx

<p align="center">
  <img src="docs/images/gopher.png" alt="keryx gopher" width="280">
</p>

[![CI](https://github.com/timzifer/keryx/actions/workflows/ci.yml/badge.svg)](https://github.com/timzifer/keryx/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/timzifer/keryx.svg)](https://pkg.go.dev/github.com/timzifer/keryx)
[![Release](https://img.shields.io/github/v/release/timzifer/keryx?sort=semver)](https://github.com/timzifer/keryx/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/timzifer/keryx)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Desktop notifications for Go through one small API, without cgo.** In ancient
Greece the *keryx* was the herald who announced the news in public.

> **Status: early.** macOS and Windows work so far. The API may change until v1.

| Platform | |
|---|---|
| macOS | ✅ `UNUserNotificationCenter` (needs an app bundle) |
| Windows | ✅ toast notifications through WinRT, nothing to install |
| Linux, BSD | planned: `org.freedesktop.Notifications` |

Platforms without a backend build fine; `New` returns `ErrUnsupported` there.

```sh
go get github.com/timzifer/keryx
```

```go
n, err := keryx.New(keryx.Options{OnClick: func(id string) { ... }})
if err != nil {
    return err // macOS: keryx.ErrNoBundle unless the process runs from an .app
}
defer n.Close()
err = n.Authorize(ctx) // asks the user, the first time only
id, err := n.Send(ctx, keryx.Notification{Title: "Done", Body: "Build finished"})
```

A notification with the ID of an earlier one replaces it; `Remove` withdraws it.
Callbacks run one at a time on a goroutine of keryx's, never on the main thread.

## What only one platform knows

goes in an option, which the other platforms ignore, so no build tags are
needed:

```go
n.Send(ctx, note, keryx.MacOS(keryx.MacOSNote{
    Level:  keryx.LevelTimeSensitive, // breaks through a Focus (needs an entitlement, see below)
    Thread: "approvals",
}))
```

On Windows a program that is not installed as a package has to say who it is.
`New` registers that for the current user:

```go
n, err := keryx.New(opts, keryx.Windows(keryx.WindowsApp{
    ID:   "Example.Backup", // the AppUserModelID
    Name: "Backup",         // shown above the notifications and in the settings
    Icon: `C:\Program Files\Backup\backup.png`,
}))
```

Without it, keryx makes an ID from the path of the program and takes the name
of the executable. The registration, under
`HKCU\Software\Classes\AppUserModelId`, stays after `Close`, because
notifications may still be in the list; an uninstaller can delete it. Clicks
are reported while the Notifier that sent the notification is open.

On macOS, keryx is a thin layer over
[`macapp/notify`](https://github.com/timzifer/go-macapp/tree/main/notify), which
owns the notification center. For what goes beyond the portable API
(categories, actions, text input, responses, `Delivered`), darwin builds reach
through to it:

```go
//go:build darwin

n, err := keryx.New(opts, keryx.AppKitOptions(func(o *appnotify.Options) {
    o.Categories = []appnotify.Category{{ID: "request", Actions: []appnotify.Action{
        {ID: "approve", Title: "Approve", Icon: "checkmark"},
        {ID: "deny", Title: "Deny", Options: appnotify.Destructive},
    }}}
    o.OnResponse = func(r appnotify.Response) { ... }
}))
id, err := n.Send(ctx, note, keryx.AppKitNote(func(x *appnotify.Notification) { x.Category = "request" }))
ids, err := n.AppKit().Delivered(ctx)
```

A program that is macOS only can use `macapp/notify` directly.

## macOS needs a bundle

macOS only delivers notifications to application bundles. For development,
[`macapp/cmd/bundle`](https://github.com/timzifer/go-macapp/tree/main/cmd/bundle)
wraps a binary into a minimal `.app`:

```sh
go build -o build/keryx-demo ./examples/console
go run github.com/timzifer/go-macapp/cmd/bundle -id dev.example.keryx -o ~/Applications/KeryxDemo.app build/keryx-demo
~/Applications/KeryxDemo.app/Contents/MacOS/keryx-demo
```

Not in `/tmp`: macOS may not register a bundle there and then refuses
notifications without asking.

`LevelTimeSensitive` needs the entitlement
`com.apple.developer.usernotifications.time-sensitive`, and that needs a
provisioning profile: signed ad hoc with it, macOS kills the program at launch.
`macapp/cmd/bundle -sign IDENTITY -entitlements FILE -profile FILE` signs a
bundle accordingly. Without the entitlement the notification arrives as an
ordinary one.

## Related modules

Small modules for desktop programs in Go. Each can be used on its own, builds without cgo and is under MIT.

| Module | What |
|---|---|
| [systray](https://github.com/timzifer/systray) | A system tray icon with a menu, for macOS and Windows |
| [argos](https://github.com/timzifer/argos) | Sleep, wake, display, lock and screen saver events on macOS, Windows and Linux |
| [go-macapp](https://github.com/timzifer/go-macapp) | Your program as macOS sees it: `NSApp`, main loop, menus, bundle, start at login |
| [go-mactrust](https://github.com/timzifer/go-mactrust) | Secure Enclave, keychain, socket peers and code signatures on macOS |
| [go-objc](https://github.com/timzifer/go-objc) | The Objective-C runtime: checked binding tables, classes made in Go |

## More

- keryx was the package `notify` of [systray](https://github.com/timzifer/systray) up to its v0.8.0. To
  move, change the import path and `notify.` to `keryx.`; nothing else changed.
- Design: [docs/design.md](docs/design.md). Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
  Security: [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
