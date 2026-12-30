//go:build !darwin

package keryx

import (
	"errors"
	"fmt"
)

var (
	// ErrUnsupported is returned on platforms without an implementation yet, and on a Windows
	// without toast notifications.
	ErrUnsupported = errors.New("keryx: not supported on this platform yet")
	// ErrNoBundle is returned by New on macOS when the process does not run
	// from an application bundle with a bundle identifier.
	ErrNoBundle = errors.New("keryx: macOS notifications need an application bundle with a bundle identifier (see github.com/timzifer/go-macapp/cmd/bundle)")
	// ErrDenied is returned by Authorize when notifications are not allowed.
	ErrDenied = errors.New("keryx: notifications are not allowed for this application")
	// ErrInUse is returned by New while another Notifier is open.
	ErrInUse = errors.New("keryx: another Notifier is open")
	// ErrClosed is returned by methods of a closed Notifier.
	ErrClosed = errors.New("keryx: notifier is closed")
)

// SystemError is an error the platform's notification service reported.
type SystemError struct {
	Domain  string
	Code    int
	Message string
}

func (e *SystemError) Error() string {
	return fmt.Sprintf("keryx: %s (%s %d)", e.Message, e.Domain, e.Code)
}
