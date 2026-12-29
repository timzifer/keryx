//go:build !darwin

package main

import (
	"context"
	"fmt"

	"github.com/timzifer/keryx"
)

func platformOptions() []keryx.Option    { return nil }
func requestOptions() []keryx.SendOption { return nil }

func listDelivered(context.Context, *keryx.Notifier) {
	fmt.Println("delivered: not available on this platform")
}
