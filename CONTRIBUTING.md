# Contributing

Issues and pull requests are welcome. For a larger change, open an issue
first so we can agree on the API before you write the code.

## Before you open a pull request

CI runs the same checks on macOS, Windows and Linux:

```sh
gofmt -l .                     # prints nothing
go mod tidy -diff              # prints nothing
go vet ./...
CGO_ENABLED=1 go test -race -count=1 ./...
golangci-lint run              # v2; GOOS=darwin, windows, linux
```

keryx must keep building with `CGO_ENABLED=0` for every target. The tests
send no notification: that needs a bundle and somebody who allows it, or on
Windows a desktop (`KERYX_SHOW=1 go test ./...` shows some there). Try a
change by hand with [`examples/console`](examples/console/main.go) and say in
the pull request on which system.

## Conventions

- `keryx.go` is the portable API; `keryx_darwin.go` passes on to
  `macapp/notify`; `keryx_windows.go` shows toasts through `internal/winrt`;
  `keryx_other.go` stands in for platforms without a backend.
- What only one platform knows goes in an option of its own.
- Callbacks run on a goroutine of the library's, never on the main thread.
- Design decisions are recorded in [docs/design.md](docs/design.md).
