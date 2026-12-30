// Package winrt is the little of the Windows Runtime that keryx needs: strings, classes, method
// calls and event handlers, without cgo and without any runtime to install.
package winrt

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	combase           = syscall.NewLazyDLL("combase.dll")
	roInitialize      = combase.NewProc("RoInitialize")
	roUninitialize    = combase.NewProc("RoUninitialize")
	roGetFactory      = combase.NewProc("RoGetActivationFactory")
	roActivate        = combase.NewProc("RoActivateInstance")
	incrementUsage    = combase.NewProc("CoIncrementMTAUsage")
	decrementUsage    = combase.NewProc("CoDecrementMTAUsage")
	createString      = combase.NewProc("WindowsCreateString")
	deleteString      = combase.NewProc("WindowsDeleteString")
	getStringRaw      = combase.NewProc("WindowsGetStringRawBuffer")
	iidUnknown        = syscall.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidAgile          = syscall.GUID{Data1: 0x94EA2B94, Data2: 0xE9CC, Data3: 0x49E0, Data4: [8]byte{0xC0, 0xFF, 0xEE, 0x64, 0xCA, 0x8F, 0x5B, 0x90}}
	errNoInterface    = uintptr(0x80004002)
	errClassNotFound  = Error(0x80040154)
	errModuleNotFound = Error(0x8007007E)
)

// Error is a failed HRESULT.
type Error uint32

func (e Error) Error() string {
	if e>>16 == 0x8007 { // a Win32 error
		return fmt.Sprintf("%v (0x%08X)", syscall.Errno(e&0xFFFF), uint32(e))
	}
	return fmt.Sprintf("HRESULT 0x%08X", uint32(e))
}

// Missing reports whether err says that this Windows does not have a class.
func Missing(err error) bool {
	return errors.Is(err, errClassNotFound) || errors.Is(err, errModuleNotFound)
}

func check(hr uintptr) error {
	if int32(hr) < 0 {
		return Error(uint32(hr))
	}
	return nil
}

// Hold keeps the multithreaded apartment, and with it all objects made in it, until release is
// called.
func Hold() (release func(), err error) {
	if err := incrementUsage.Find(); err != nil {
		return nil, errModuleNotFound
	}
	var cookie uintptr
	hr, _, _ := incrementUsage.Call(uintptr(unsafe.Pointer(&cookie)))
	return func() { _, _, _ = decrementUsage.Call(cookie) }, check(hr)
}

// Thread runs f on a thread of its own in the multithreaded apartment. The caller's may be in
// another: that of a window, for example.
func Thread(f func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		const multithreaded = 1
		hr, _, _ := roInitialize.Call(multithreaded)
		if err := check(hr); err != nil {
			done <- err
			return
		}
		err := f()
		_, _, _ = roUninitialize.Call() // before the caller goes on: it may end the apartment
		done <- err
	}()
	return <-done
}

// String is an HSTRING.
type String uintptr

// NewString makes a string; Free it.
func NewString(s string) (String, error) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err // a NUL in it
	}
	var h String
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, check(hr)
}

// Free gives the string back.
func (h String) Free() { _, _, _ = deleteString.Call(uintptr(h)) }

func (h String) String() string {
	var n uint32
	p, _, _ := getStringRaw.Call(uintptr(h), uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(pointer(p)), n))
}

// pointer is the memory of the system at p, which the collector does not know.
func pointer(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// Object is a pointer to an interface, or nil. Release it.
type Object struct{ p unsafe.Pointer }

// IsNil reports whether o is no object.
func (o Object) IsNil() bool { return o.p == nil }

// Arg is o as an argument of Call.
func (o Object) Arg() uintptr { return uintptr(o.p) }

// Call calls the method in slot i of the interface, counted from 0 for QueryInterface: the first
// method of a class's own interface is 6. A pointer among args is converted in the call itself,
// as for syscall.SyscallN: then what it points to does not move, even if the method calls back
// into Go and the stack grows.
//
//go:uintptrescapes
func (o Object) Call(i int, args ...uintptr) error {
	vtbl := *(*unsafe.Pointer)(o.p)
	m := *(*uintptr)(unsafe.Add(vtbl, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(m, append([]uintptr{uintptr(o.p)}, args...)...)
	return check(hr)
}

// Get calls a method whose last argument is a pointer to an object it returns; for args see Call.
//
//go:uintptrescapes
func (o Object) Get(i int, args ...uintptr) (Object, error) {
	r := new(Object)
	var pin runtime.Pinner // the conversion below is not in the call, so say it here
	pin.Pin(r)
	defer pin.Unpin()
	err := o.Call(i, append(args, uintptr(unsafe.Pointer(r)))...)
	return *r, err
}

// As is another interface of o.
func (o Object) As(iid *syscall.GUID) (Object, error) {
	return o.Get(0, uintptr(unsafe.Pointer(iid)))
}

// Release gives the object back.
func (o Object) Release() {
	if o.p != nil {
		_ = o.Call(2)
	}
}

// Factory is an interface with the static methods or constructors of a class.
func Factory(class string, iid *syscall.GUID) (Object, error) {
	var o Object
	h, err := NewString(class)
	if err != nil {
		return o, err
	}
	defer h.Free()
	hr, _, _ := roGetFactory.Call(uintptr(h), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&o)))
	return o, check(hr)
}

// New makes an object of a class that has a constructor without arguments.
func New(class string) (Object, error) {
	var o Object
	h, err := NewString(class)
	if err != nil {
		return o, err
	}
	defer h.Free()
	hr, _, _ := roActivate.Call(uintptr(h), uintptr(unsafe.Pointer(&o)))
	return o, check(hr)
}

// handler is an event handler: an object with the four methods of handlerTable. The system holds
// pointers to it, so handlers keeps it until its last reference is gone.
type handler struct {
	table *[4]uintptr
	refs  int
	iid   syscall.GUID
	f     func()
}

var (
	mu           sync.Mutex
	handlers     = map[uintptr]*handler{}
	handlerTable = sync.OnceValue(func() *[4]uintptr {
		return &[4]uintptr{
			syscall.NewCallback(func(this uintptr, iid *syscall.GUID, out *uintptr) uintptr {
				mu.Lock()
				defer mu.Unlock()
				h := handlers[this]
				if h == nil || *iid != h.iid && *iid != iidUnknown && *iid != iidAgile {
					*out = 0
					return errNoInterface
				}
				h.refs++
				*out = this
				return 0
			}),
			syscall.NewCallback(func(this uintptr) uintptr { return count(this, 1) }),
			syscall.NewCallback(func(this uintptr) uintptr { return count(this, -1) }),
			syscall.NewCallback(func(this, _, _ uintptr) uintptr {
				mu.Lock()
				h := handlers[this]
				mu.Unlock()
				if h != nil {
					h.f()
				}
				return 0
			}),
		}
	})
)

func count(this uintptr, d int) uintptr {
	mu.Lock()
	defer mu.Unlock()
	h := handlers[this]
	if h == nil {
		return 0
	}
	h.refs += d
	if h.refs <= 0 {
		delete(handlers, this)
	}
	return uintptr(h.refs)
}

// Handler makes a handler for events with two arguments, a sender and what happened, that calls
// f. iid is that of the event's delegate type. f runs on a thread of the system's and must not
// block. Release the handler once it is added to the event.
func Handler(iid syscall.GUID, f func()) Object {
	h := &handler{table: handlerTable(), refs: 1, iid: iid, f: f}
	mu.Lock()
	defer mu.Unlock()
	handlers[uintptr(unsafe.Pointer(h))] = h
	return Object{unsafe.Pointer(h)}
}
