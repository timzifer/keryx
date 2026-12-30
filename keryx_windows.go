package keryx

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/timzifer/keryx/internal/winrt"
)

// The classes and interfaces of Windows.UI.Notifications and Windows.Data.Xml.Dom in use.
const (
	classManager = "Windows.UI.Notifications.ToastNotificationManager"
	classToast   = "Windows.UI.Notifications.ToastNotification"
	classXML     = "Windows.Data.Xml.Dom.XmlDocument"
)

var (
	iidManager   = syscall.GUID{Data1: 0x50AC103F, Data2: 0xD235, Data3: 0x4598, Data4: [8]byte{0xBB, 0xEF, 0x98, 0xFE, 0x4D, 0x1A, 0x3A, 0xD4}}
	iidManager2  = syscall.GUID{Data1: 0x7AB93C52, Data2: 0x0E48, Data3: 0x4750, Data4: [8]byte{0xBA, 0x9D, 0x1A, 0x41, 0x13, 0x98, 0x18, 0x47}}
	iidFactory   = syscall.GUID{Data1: 0x04124B20, Data2: 0x82C6, Data3: 0x4229, Data4: [8]byte{0xB1, 0x09, 0xFD, 0x9E, 0xD4, 0x66, 0x2B, 0x53}}
	iidToast2    = syscall.GUID{Data1: 0x9DFB9FD1, Data2: 0x143A, Data3: 0x490E, Data4: [8]byte{0x90, 0xBF, 0xB9, 0xFB, 0xA7, 0x13, 0x2D, 0xE7}}
	iidXML       = syscall.GUID{Data1: 0xF7F3A506, Data2: 0x1E87, Data3: 0x42D6, Data4: [8]byte{0xBC, 0xFB, 0xB8, 0xC8, 0x09, 0xFA, 0x54, 0x94}}
	iidXMLIO     = syscall.GUID{Data1: 0x6CD0E74E, Data2: 0xEE65, Data3: 0x4489, Data4: [8]byte{0x9E, 0xBF, 0xCA, 0x43, 0xE8, 0x7B, 0xA6, 0x37}}
	iidActivated = syscall.GUID{Data1: 0xAB54DE2D, Data2: 0x97D9, Data3: 0x5528, Data4: [8]byte{0xB6, 0xAD, 0x10, 0x5A, 0xFE, 0x15, 0x65, 0x30}}
)

// group is the group of all notifications of keryx: Windows finds one by tag and group.
const group = "keryx"

// platformNew and platformSend have fields on macOS only.
type platformNew struct{} //nolint:unused // see above

type platformSend struct{} //nolint:unused // see above

type platformNotifier struct {
	app      string        // the AppUserModelID; empty in a packaged program
	release  func()        // lets go of the apartment
	notifier winrt.Object  // IToastNotifier
	history  winrt.Object  // IToastNotificationHistory
	clicks   chan struct{} // there is something in clicked
	done     chan struct{} // closed by close

	mu      sync.Mutex
	closed  bool
	shown   map[string]winrt.Object // by ID: an event arrives only while its toast is held
	clicked []string
}

// open is whether the process has an open Notifier.
var open atomic.Bool

func newPlatformNotifier(opts Options, cfg newConfig) (*platformNotifier, error) {
	if !open.CompareAndSwap(false, true) {
		return nil, ErrInUse
	}
	p := &platformNotifier{clicks: make(chan struct{}, 1), done: make(chan struct{}), shown: map[string]winrt.Object{}}
	var err error
	if p.release, err = winrt.Hold(); err == nil {
		if err = winrt.Thread(func() error { return p.open(cfg.windows) }); err != nil {
			p.letGo()
		}
	}
	if err != nil {
		open.Store(false)
		if winrt.Missing(err) {
			return nil, ErrUnsupported
		}
		return nil, systemError("opening the notification service", err)
	}
	go p.deliver(opts.OnClick)
	return p, nil
}

func (p *platformNotifier) open(app *WindowsApp) error {
	if !packaged() {
		a := appOf(app)
		if err := register(a); err != nil {
			return err
		}
		p.app = a.ID
	}
	m, err := winrt.Factory(classManager, &iidManager)
	if err != nil {
		return err
	}
	defer m.Release()
	if p.app == "" {
		p.notifier, err = m.Get(6)
	} else {
		err = withStrings(func(s ...uintptr) (err error) {
			p.notifier, err = m.Get(7, s[0])
			return err
		}, p.app)
	}
	if err != nil {
		return err
	}
	m2, err := m.As(&iidManager2)
	if err != nil {
		return err
	}
	defer m2.Release()
	p.history, err = m2.Get(6)
	return err
}

// deliver runs onClick, one call at a time, until close.
func (p *platformNotifier) deliver(onClick func(id string)) {
	for {
		select {
		case <-p.done:
			return
		case <-p.clicks:
		}
		for {
			p.mu.Lock()
			if p.closed || len(p.clicked) == 0 {
				p.mu.Unlock()
				break
			}
			id := p.clicked[0]
			p.clicked = p.clicked[1:]
			p.mu.Unlock()
			if onClick != nil {
				onClick(id)
			}
		}
	}
}

// click runs on a thread of the system's.
func (p *platformNotifier) click(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.clicked = append(p.clicked, id)
	select {
	case p.clicks <- struct{}{}:
	default:
	}
}

// do runs f, unless the notifier is closed; close waits for it.
func (p *platformNotifier) do(ctx context.Context, what string, f func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	return systemError(what, winrt.Thread(f))
}

func systemError(what string, err error) error {
	var e winrt.Error
	if !errors.As(err, &e) {
		return err
	}
	return &SystemError{Domain: "HRESULT", Code: int(int32(e)), Message: what + ": " + e.Error()}
}

func (p *platformNotifier) authorize(ctx context.Context) error {
	var setting int32                        // 0: enabled; others say who has turned them off
	const notFound = winrt.Error(0x80070490) // no setting yet: the program has never sent one
	err := p.do(ctx, "reading the setting", func() error {
		err := p.notifier.Call(8, uintptr(unsafe.Pointer(&setting)))
		if errors.Is(err, notFound) {
			return nil
		}
		return err
	})
	if err == nil && setting != 0 {
		return ErrDenied
	}
	return err
}

func (p *platformNotifier) send(ctx context.Context, note Notification, _ sendConfig) (string, error) {
	if note.ID == "" {
		note.ID = rand.Text()
	}
	err := p.do(ctx, "sending a notification", func() error {
		t, err := p.toast(note)
		if err != nil {
			return err
		}
		if err := p.notifier.Call(6, t.Arg()); err != nil {
			t.Release()
			return err
		}
		p.shown[note.ID].Release()
		p.shown[note.ID] = t
		return nil
	})
	if err != nil {
		return "", err
	}
	return note.ID, nil
}

// toast makes the IToastNotification of a note.
func (p *platformNotifier) toast(note Notification) (t winrt.Object, err error) {
	doc, err := winrt.New(classXML)
	if err != nil {
		return t, err
	}
	defer doc.Release()
	io, err := doc.As(&iidXMLIO)
	if err != nil {
		return t, err
	}
	defer io.Release()
	if err := withStrings(func(s ...uintptr) error { return io.Call(6, s[0]) }, toastXML(note)); err != nil {
		return t, err
	}
	x, err := doc.As(&iidXML)
	if err != nil {
		return t, err
	}
	defer x.Release()
	f, err := winrt.Factory(classToast, &iidFactory)
	if err != nil {
		return t, err
	}
	defer f.Release()
	if t, err = f.Get(6, x.Arg()); err != nil {
		return t, err
	}
	defer func() {
		if err != nil {
			t.Release()
		}
	}()
	t2, err := t.As(&iidToast2)
	if err != nil {
		return t, err
	}
	defer t2.Release()
	if err := withStrings(func(s ...uintptr) error {
		if err := t2.Call(6, s[0]); err != nil {
			return err
		}
		return t2.Call(8, s[1])
	}, tag(note.ID), group); err != nil {
		return t, err
	}
	h := winrt.Handler(iidActivated, func() { p.click(note.ID) })
	defer h.Release()
	token := new(int64)
	return t, t.Call(11, h.Arg(), uintptr(unsafe.Pointer(token)))
}

func (p *platformNotifier) remove(ids []string) error {
	return p.do(context.Background(), "removing a notification", func() error {
		var errs []error
		for _, id := range ids {
			errs = append(errs, withStrings(func(s ...uintptr) error {
				if p.app == "" {
					return p.history.Call(9, s[0], s[1])
				}
				return p.history.Call(8, s...)
			}, tag(id), group, p.app))
			p.shown[id].Release()
			delete(p.shown, id)
		}
		return errors.Join(errs...)
	})
}

func (p *platformNotifier) close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	close(p.done)
	p.letGo()
	open.Store(false)
	return nil
}

func (p *platformNotifier) letGo() {
	_ = winrt.Thread(func() error {
		for _, t := range p.shown {
			t.Release()
		}
		p.notifier.Release()
		p.history.Release()
		return nil
	})
	p.shown = nil
	p.release()
}

// withStrings calls f with the strings as arguments for a method.
func withStrings(f func(s ...uintptr) error, ss ...string) error {
	args := make([]uintptr, len(ss))
	for i, s := range ss {
		h, err := winrt.NewString(s)
		if err != nil {
			return err
		}
		defer h.Free()
		args[i] = uintptr(h)
	}
	return f(args...)
}

// tag is the tag for an ID. Windows takes up to 64 characters.
func tag(id string) string {
	if len(id) <= 64 {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

// toastXML is a note as Windows wants it: the first text is the title.
func toastXML(note Notification) string {
	var b strings.Builder
	b.WriteString(`<toast><visual><binding template="ToastGeneric">`)
	for i, s := range []string{note.Title, note.Subtitle, note.Body} {
		if s == "" && i > 0 {
			continue
		}
		b.WriteString("<text>")
		_ = xml.EscapeText(&b, []byte(strings.ReplaceAll(s, "\r\n", "\n")))
		b.WriteString("</text>")
	}
	b.WriteString("</binding></visual>")
	if note.Silent {
		b.WriteString(`<audio silent="true"/>`)
	}
	b.WriteString("</toast>")
	return b.String()
}

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	packageName    = kernel32.NewProc("GetCurrentPackageFullName")
	shell32        = syscall.NewLazyDLL("shell32.dll")
	explicitAppID  = shell32.NewProc("GetCurrentProcessExplicitAppUserModelID")
	ole32          = syscall.NewLazyDLL("ole32.dll")
	taskMemFree    = ole32.NewProc("CoTaskMemFree")
	advapi32       = syscall.NewLazyDLL("advapi32.dll")
	regSetKeyValue = advapi32.NewProc("RegSetKeyValueW")
)

// packaged reports whether the program was installed as a package, which has a name of its own.
func packaged() bool {
	const noPackage = 15700
	var n uint32
	r, _, _ := packageName.Call(uintptr(unsafe.Pointer(&n)), 0)
	return r != noPackage
}

// appOf fills in what the program has not said.
func appOf(app *WindowsApp) (a WindowsApp) {
	if app != nil {
		a = *app
	}
	exe, _ := os.Executable()
	name := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	if a.ID == "" {
		a.ID = processAppID()
	}
	if a.ID == "" {
		sum := sha256.Sum256([]byte(strings.ToLower(exe)))
		a.ID = fmt.Sprintf("keryx.%.60s.%x", strings.ReplaceAll(name, " ", ""), sum[:4])
	}
	if a.Name == "" {
		a.Name = name
	}
	return a
}

// processAppID is the AppUserModelID that the program has set for itself, or empty.
func processAppID() string {
	p := new(*uint16)
	if hr, _, _ := explicitAppID.Call(uintptr(unsafe.Pointer(p))); hr != 0 || *p == nil {
		return ""
	}
	defer func() { _, _, _ = taskMemFree.Call(uintptr(unsafe.Pointer(*p))) }()
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(*p), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(*p, n))
}

// register tells Windows, for this user, the name and the icon of the program.
func register(a WindowsApp) error {
	if strings.ContainsAny(a.ID, `\ `) || len(a.ID) > 128 {
		return fmt.Errorf("keryx: %q cannot be an AppUserModelID: it has at most 128 characters, no space and no backslash", a.ID)
	}
	values := [][2]string{{"DisplayName", a.Name}}
	if a.Icon != "" {
		icon, err := filepath.Abs(a.Icon)
		if err != nil {
			return err
		}
		values = append(values, [2]string{"IconUri", icon})
	}
	key, err := syscall.UTF16PtrFromString(`Software\Classes\AppUserModelId\` + a.ID)
	if err != nil {
		return err
	}
	for _, v := range values {
		name, err := syscall.UTF16PtrFromString(v[0])
		if err != nil {
			return err
		}
		data, err := syscall.UTF16FromString(v[1])
		if err != nil {
			return err
		}
		const sz = 1
		if r, _, _ := regSetKeyValue.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(name)),
			sz, uintptr(unsafe.Pointer(&data[0])), uintptr(2*len(data))); r != 0 {
			return fmt.Errorf("keryx: registering the program: %w", syscall.Errno(r))
		}
	}
	return nil
}
