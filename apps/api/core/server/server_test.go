package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"go.uber.org/zap"
)

// freeAddr is a local address nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// running is a server under Run whose requests to /slow wait for release.
type running struct {
	addr    string
	stop    context.CancelFunc
	started chan struct{} // a slow request arrived
	release chan struct{}
	done    chan error // Run returned
}

func run(t *testing.T, limit time.Duration, drains ...func()) *running {
	t.Helper()
	r := &running{addr: freeAddr(t), started: make(chan struct{}, 1), release: make(chan struct{}), done: make(chan error, 1)}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		r.started <- struct{}{}
		<-r.release
		_, _ = io.WriteString(w, "finished")
	})
	ctx, cancel := context.WithCancel(context.Background())
	r.stop = cancel
	t.Cleanup(cancel)
	go func() { r.done <- Run(ctx, &http.Server{Addr: r.addr, Handler: mux}, limit, zap.NewNop(), drains...) }()
	for range 200 {
		if resp, err := http.Get("http://" + r.addr); err == nil {
			resp.Body.Close()
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the server did not start")
	return nil
}

func (r *running) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

func (r *running) stillRunning(t *testing.T) {
	t.Helper()
	select {
	case <-r.done:
		t.Fatal("Run returned with work in progress")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRun_IdleStopsAtOnce(t *testing.T) {
	r := run(t, time.Minute, func() {})
	r.stop()
	r.wait(t)
}

func TestRun_FinishesTheOpenRequestAndRefusesNewOnes(t *testing.T) {
	r := run(t, time.Minute)
	body := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + r.addr + "/slow")
		if err != nil {
			body <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-r.started
	r.stop()
	r.stillRunning(t)
	if conn, err := net.Dial("tcp", r.addr); err == nil {
		conn.Close()
		t.Fatal("accepted a connection while stopping")
	}
	close(r.release)
	r.wait(t)
	if got := <-body; got != "finished" {
		t.Fatalf("the open request got %q", got)
	}
}

func TestRun_WaitsForTheDrains(t *testing.T) {
	called, finish := make(chan struct{}), make(chan struct{})
	r := run(t, time.Minute, func() { close(called); <-finish })
	r.stop()
	<-called
	r.stillRunning(t)
	close(finish)
	r.wait(t)
}

func TestRun_GivesUpAtTheLimit(t *testing.T) {
	never := make(chan struct{})
	defer close(never)
	r := run(t, 50*time.Millisecond, func() { <-never })
	r.stop()
	r.wait(t)
}

func TestRun_StoppedBeforeItStarts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, &http.Server{Addr: freeAddr(t)}, time.Minute, zap.NewNop()) }()
	r := &running{done: done}
	r.wait(t)
}

func TestRun_FailsWhenItCannotListen(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := Run(context.Background(), &http.Server{Addr: l.Addr().String()}, time.Minute, zap.NewNop()); err == nil {
		t.Fatal("no error with the port taken")
	}
}
