package keryx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/timzifer/keryx/internal/winrt"
)

const testApp = "keryx.test"

// testNotifier is a Notifier for testApp, whose registration goes at the end.
func testNotifier(t *testing.T, opts Options) *Notifier {
	t.Helper()
	t.Cleanup(func() { _ = exec.Command("reg", "delete", `HKCU\Software\Classes\AppUserModelId\`+testApp, "/f").Run() })
	n, err := New(opts, Windows(WindowsApp{ID: testApp, Name: "keryx test"}))
	if errors.Is(err, ErrUnsupported) {
		t.Skip("this Windows has no toast notifications")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close() })
	return n
}

func TestOpenAndClose(t *testing.T) {
	n := testNotifier(t, Options{})
	if out, err := exec.Command("reg", "query", `HKCU\Software\Classes\AppUserModelId\`+testApp, "/v", "DisplayName").Output(); err != nil || !bytes.Contains(out, []byte("keryx test")) {
		t.Errorf("the registration is %q, %v", out, err)
	}
	if m, err := New(Options{}); !errors.Is(err, ErrInUse) {
		t.Errorf("a second Notifier: %v, %v; want ErrInUse", m, err)
	}
	if err := n.Remove("never sent"); err != nil {
		t.Errorf("removing what is not there: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := n.Send(ctx, Notification{Title: "never"}); !errors.Is(err, context.Canceled) {
		t.Errorf("Send with a canceled context: %v", err)
	}
	for range 2 {
		if err := n.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}
	if _, err := n.Send(context.Background(), Notification{Title: "never"}); !errors.Is(err, ErrClosed) {
		t.Errorf("Send after Close: %v; want ErrClosed", err)
	}
	if err := n.Authorize(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("Authorize after Close: %v; want ErrClosed", err)
	}
	if n, err := New(Options{}, Windows(WindowsApp{ID: testApp})); err != nil {
		t.Errorf("New after Close: %v", err)
	} else {
		_ = n.Close()
	}
}

// TestToast makes toasts without showing them, and clicks one as Windows does.
func TestToast(t *testing.T) {
	clicked := make(chan string, 1)
	n := testNotifier(t, Options{OnClick: func(id string) { clicked <- id }})
	for _, id := range []string{"a", strings.Repeat("long", 40), "ümläut 1"} {
		err := winrt.Thread(func() error {
			x, err := n.p.toast(Notification{ID: id, Title: `<b> & "c"`, Subtitle: "s", Body: "one\r\ntwo\x01", Silent: true})
			x.Release()
			return err
		})
		if err != nil {
			t.Errorf("a toast with the ID %q: %v", id, err)
		}
	}
	n.p.click("a")
	if id := <-clicked; id != "a" {
		t.Errorf("clicked %q", id)
	}
}

func TestToastXML(t *testing.T) {
	for _, c := range []struct {
		note Notification
		want string
	}{
		{Notification{Title: "T"}, "<text>T</text></binding></visual></toast>"},
		{Notification{Title: "T", Body: "a<b"}, "<text>T</text><text>a&lt;b</text></binding></visual></toast>"},
		{Notification{Body: "B", Silent: true}, `<text></text><text>B</text></binding></visual><audio silent="true"/></toast>`},
		{Notification{Title: "T", Subtitle: "S", Body: "B"}, "<text>T</text><text>S</text><text>B</text></binding></visual></toast>"},
	} {
		if got, want := toastXML(c.note), `<toast><visual><binding template="ToastGeneric">`+c.want; got != want {
			t.Errorf("%+v:\n%s, want\n%s", c.note, got, want)
		}
	}
}

func TestTag(t *testing.T) {
	long := strings.Repeat("x", 65)
	if tag("id") != "id" || len(tag(long)) != 64 || tag(long) == tag(long+"y") {
		t.Errorf("tags %q, %q", tag("id"), tag(long))
	}
}

func TestAppOf(t *testing.T) {
	a := appOf(nil)
	if own := processAppID(); own == "" && !strings.HasPrefix(a.ID, "keryx.keryx") || a.Name == "" || strings.HasSuffix(a.Name, ".exe") {
		t.Errorf("the program is %+v", a)
	}
	id, _ := syscall.UTF16PtrFromString("Example.Own")
	set := shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	if hr, _, _ := set.Call(uintptr(unsafe.Pointer(id))); hr != 0 {
		t.Fatalf("setting the ID of the process: %x", hr)
	}
	if a := appOf(&WindowsApp{Name: "N"}); a.ID != "Example.Own" || a.Name != "N" {
		t.Errorf("with an ID of the process the program is %+v", a)
	}
	if err := register(WindowsApp{ID: "with space"}); err == nil {
		t.Error("an ID with a space was taken")
	}
}

// TestShow shows notifications, so it runs only with KERYX_SHOW=1.
func TestShow(t *testing.T) {
	if os.Getenv("KERYX_SHOW") == "" {
		t.Skip("shows notifications: set KERYX_SHOW=1")
	}
	n := testNotifier(t, Options{})
	ctx := context.Background()
	if err := n.Authorize(ctx); err != nil {
		t.Fatal(err)
	}
	want := func(what string, count int) {
		t.Helper()
		if got := inHistory(t, n); got != count {
			t.Errorf("%s: %d notifications in the list, want %d", what, got, count)
		}
	}
	long := strings.Repeat("long", 40)
	for _, id := range []string{"one", "one", long} {
		if got, err := n.Send(ctx, Notification{ID: id, Title: "keryx test", Body: "ID " + id[:3], Silent: true}); err != nil || got != id {
			t.Fatalf("Send: %q, %v", got, err)
		}
	}
	id, err := n.Send(ctx, Notification{Title: "keryx test", Body: "without an ID", Silent: true})
	if err != nil || id == "" {
		t.Fatalf("Send without an ID: %q, %v", id, err)
	}
	want("after four, one of them replaced", 3)
	if err := n.Remove("one", long); err != nil {
		t.Errorf("Remove: %v", err)
	}
	want("after Remove", 1)
	if err := n.Remove(id); err != nil {
		t.Errorf("Remove: %v", err)
	}
	want("at the end", 0)
}

// inHistory counts what Windows has in the list for testApp.
func inHistory(t *testing.T, n *Notifier) (count int) {
	t.Helper()
	time.Sleep(500 * time.Millisecond)
	iid := syscall.GUID{Data1: 0x3BC3D253, Data2: 0x2F31, Data3: 0x4092, Data4: [8]byte{0x91, 0x29, 0x8A, 0xD5, 0xAB, 0xF0, 0x67, 0xDA}}
	if err := winrt.Thread(func() error {
		h, err := n.p.history.As(&iid)
		if err != nil {
			return err
		}
		defer h.Release()
		return withStrings(func(s ...uintptr) error {
			v, err := h.Get(7, s[0])
			if err != nil {
				return err
			}
			defer v.Release()
			var size uint32
			err = v.Call(7, uintptr(unsafe.Pointer(&size)))
			count = int(size)
			return err
		}, testApp)
	}); err != nil {
		t.Fatal(err)
	}
	return count
}
