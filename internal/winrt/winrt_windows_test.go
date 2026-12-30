package winrt

import (
	"syscall"
	"testing"
	"unsafe"
)

func TestString(t *testing.T) {
	for _, s := range []string{"", "a", "Grüße 🦉"} {
		h, err := NewString(s)
		if err != nil || h.String() != s {
			t.Errorf("%q became %q, %v", s, h.String(), err)
		}
		h.Free()
	}
	if _, err := NewString("a\x00b"); err == nil {
		t.Error("a string with a NUL was taken")
	}
}

func TestMissing(t *testing.T) {
	if err := Thread(func() error { _, err := New("Windows.Not.There"); return err }); !Missing(err) {
		t.Errorf("a class that is not there: %v", err)
	}
	if Missing(nil) || Missing(Error(0x80004005)) {
		t.Error("Missing is true for something else")
	}
}

// TestHandler uses a handler as the system does.
func TestHandler(t *testing.T) {
	iid := syscall.GUID{Data1: 1}
	calls := 0
	h := Handler(iid, func() { calls++ })
	for _, want := range []*syscall.GUID{&iid, &iidUnknown, &iidAgile} {
		o, err := h.As(want)
		if err != nil || o != h {
			t.Errorf("the interface %v: %v, %v", want, o, err)
		}
		o.Release()
	}
	if o, err := h.As(&syscall.GUID{Data1: 2}); err == nil {
		t.Errorf("another interface: %v", o)
	}
	if err := h.Call(3, 0, 0); err != nil || calls != 1 {
		t.Errorf("Invoke: %v, called %d times", err, calls)
	}
	h.Release()
	mu.Lock()
	defer mu.Unlock()
	if handlers[uintptr(unsafe.Pointer(h.p))] != nil {
		t.Error("the handler is still held")
	}
}
