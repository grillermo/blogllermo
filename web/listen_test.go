package web

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestListenAndServeDrainsInFlightRequests(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	started, finished := make(chan struct{}), make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte("done"))
		close(finished)
	})
	s := New(Options{Handlers: map[string]http.Handler{"GET /slow": slow}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- s.ListenAndServe(ctx, addr) }()

	// Wait until the server accepts connections.
	for i := 0; ; i++ {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			c.Close()
			break
		}
		if i > 100 {
			t.Fatalf("server never listened: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	got := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + addr + "/slow")
		if err != nil {
			t.Errorf("request: %v", err)
			got <- 0
			return
		}
		resp.Body.Close()
		got <- resp.StatusCode
	}()
	<-started
	cancel()

	if err := <-served; err != nil {
		t.Fatalf("ListenAndServe: %v", err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("ListenAndServe returned while a request was still in flight")
	}
	if status := <-got; status != http.StatusOK {
		t.Fatalf("request: status %d, want 200", status)
	}
}
