// Command console sends notifications for the letters typed into the
// terminal. On Windows go run ./examples/console is all it takes. macOS only shows notifications for an application bundle, so
// build and wrap it, and start the binary inside:
//
//	go build -o build/keryx-demo ./examples/console
//	go run github.com/timzifer/go-macapp/cmd/bundle -id dev.example.keryx -o ~/Applications/KeryxDemo.app build/keryx-demo
//	~/Applications/KeryxDemo.app/Contents/MacOS/keryx-demo
//
// Not /tmp: macOS may refuse to register a bundle there, and Authorize then
// fails with "not allowed" without asking.
//
// The first start asks for permission; System Settings → Notifications →
// KeryxDemo changes it later.
//
// main.go uses the portable API; macos_darwin.go adds what only macOS
// offers (a category with actions and text input, the responses) through
// keryx.AppKitOptions and keryx.AppKitNote.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/timzifer/keryx"
)

const help = `n  notification            p  passive: in the list only
s  silent, with subtitle   t  time-sensitive, in 10 s
u  update "status"         a  request with actions
r  remove "status"         l  list delivered
q  quit`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, app); err != nil {
		log.Fatal(err)
	}
}

func app(ctx context.Context) error {
	n, err := keryx.New(keryx.Options{
		OnClick: func(id string) { fmt.Println("clicked:", id) },
	}, append(platformOptions(), keryx.Windows(keryx.WindowsApp{ID: "keryx.demo", Name: "KeryxDemo"}))...)
	if errors.Is(err, keryx.ErrNoBundle) {
		return fmt.Errorf("%w\nsee the comment at the top of examples/console/main.go", err)
	}
	if err != nil {
		return err
	}
	defer func() { _ = n.Close() }()

	authCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	err = n.Authorize(authCtx)
	cancel()
	fmt.Println("authorize:", err)
	fmt.Println(help)

	lines := make(chan string)
	go func() {
		defer close(lines)
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			lines <- strings.TrimSpace(in.Text())
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case line, ok := <-lines:
			if !ok || line == "q" {
				return nil
			}
			command(ctx, n, line)
		}
	}
}

func command(ctx context.Context, n *keryx.Notifier, letter string) {
	send := func(note keryx.Notification, opts ...keryx.SendOption) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		id, err := n.Send(ctx, note, opts...)
		fmt.Printf("sent %s: %v\n", id, err)
	}
	switch letter {
	case "n":
		send(keryx.Notification{Title: "Hello from keryx", Body: "Click it."})
	case "s":
		send(keryx.Notification{Title: "Quiet", Subtitle: "no sound", Body: "This one makes no sound.", Silent: true})
	case "u":
		send(keryx.Notification{ID: "status", Title: "Status", Body: "Updated at " + time.Now().Format(time.TimeOnly)})
	case "r":
		fmt.Println("removed:", n.Remove("status"))
	case "p":
		send(keryx.Notification{Title: "Passive", Body: "In the list only, no banner."},
			keryx.MacOS(keryx.MacOSNote{Level: keryx.LevelPassive}))
	case "t":
		// Breaks through a Focus only with the entitlement and a
		// provisioning profile (macapp/cmd/bundle -profile); without,
		// macOS delivers it as an ordinary notification.
		time.AfterFunc(10*time.Second, func() {
			send(keryx.Notification{Title: "Time sensitive", Body: "Sent 10 s ago, maybe during a Focus."},
				keryx.MacOS(keryx.MacOSNote{Level: keryx.LevelTimeSensitive}))
		})
	case "a":
		send(keryx.Notification{Title: "Request", Body: "Hover for Options, or switch the style to Alerts."}, requestOptions()...)
	case "l":
		listDelivered(ctx, n)
	default:
		fmt.Println(help)
	}
}
