package sse

import (
	"testing"
	"time"
)

// startBroadcaster returns a running broadcaster. Run has no stop mechanism,
// so its goroutine stays idle until the test binary exits.
func startBroadcaster() *Broadcaster {
	b := NewBroadcaster()
	go b.Run()
	return &b
}

// register adds c to the broadcaster and returns once Run has handled it.
// Register has a buffer of 1 and Run selects randomly among ready channels, so
// a single send can still be unprocessed when a broadcast is sent next. The
// second send completes only after Run received the first, and Run finishes one
// case before it selects again. Registering twice is harmless (map set).
func register(b *Broadcaster, c chan string) {
	b.Register <- c
	b.Register <- c
}

// unregister is the counterpart of register; deleting twice is harmless.
func unregister(b *Broadcaster, c chan string) {
	b.Unregister <- c
	b.Unregister <- c
}

func receive(t *testing.T, c chan string) string {
	t.Helper()
	select {
	case msg := <-c:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a broadcast message")
		return ""
	}
}

func TestBroadcasterRegister(t *testing.T) {
	b := startBroadcaster()
	c := make(chan string, 4)
	register(b, c)

	b.Broadcast <- "hello"

	if got := receive(t, c); got != "hello" {
		t.Errorf("got %q, want %q", got, "hello")
	}
}

func TestBroadcasterUnregister(t *testing.T) {
	b := startBroadcaster()
	a := make(chan string, 4)
	w := make(chan string, 4)
	register(b, a)
	register(b, w)
	unregister(b, a)

	b.Broadcast <- "first"
	b.Broadcast <- "second"

	// broadcasts are handled in order: once the witness has the second, the
	// first has been delivered to every registered client
	if got := receive(t, w); got != "first" {
		t.Errorf("witness got %q, want %q", got, "first")
	}
	if got := receive(t, w); got != "second" {
		t.Errorf("witness got %q, want %q", got, "second")
	}
	select {
	case msg := <-a:
		t.Errorf("unregistered client received %q", msg)
	default:
	}
}

func TestBroadcasterMultipleClients(t *testing.T) {
	b := startBroadcaster()
	clients := []chan string{make(chan string, 4), make(chan string, 4), make(chan string, 4)}
	for _, c := range clients {
		register(b, c)
	}

	b.Broadcast <- "all"

	for i, c := range clients {
		if got := receive(t, c); got != "all" {
			t.Errorf("client %d got %q, want %q", i, got, "all")
		}
	}
}
