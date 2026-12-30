//go:build !darwin && !windows

package keryx

import "context"

// platformNew and platformSend get fields with the Linux backend.
type platformNew struct{} //nolint:unused // see above

type platformSend struct{} //nolint:unused // see above

// platformNotifier is a placeholder until Linux lands.
type platformNotifier struct{}

func newPlatformNotifier(Options, newConfig) (*platformNotifier, error) {
	return nil, ErrUnsupported
}

func (*platformNotifier) authorize(context.Context) error { return ErrUnsupported }
func (*platformNotifier) send(context.Context, Notification, sendConfig) (string, error) {
	return "", ErrUnsupported
}
func (*platformNotifier) remove([]string) error { return ErrUnsupported }
func (*platformNotifier) close() error          { return nil }
