package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestShutdownIdleAndTimeouts(t *testing.T) {
	t.Setenv("SHUTDOWN_HTTP_TIMEOUT", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	cfg := loadShutdownTimeouts()
	if cfg != (shutdownTimeouts{5 * time.Second, 8 * time.Second}) {
		t.Fatalf("defaults: %+v", cfg)
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	start := time.Now()
	err := shutdown(srv.Config, func() { t.Error("idle requests canceled") }, cfg, func(context.Context) error { return nil })
	if elapsed := time.Since(start); err != nil || elapsed > time.Second {
		t.Fatalf("idle shutdown took %s: %v", elapsed, err)
	}
	t.Setenv("SHUTDOWN_HTTP_TIMEOUT", "20")
	t.Setenv("SHUTDOWN_TIMEOUT", "2")
	if cfg := loadShutdownTimeouts(); cfg.http <= 0 || cfg.http >= cfg.total || cfg.total != 2*time.Second {
		t.Fatalf("missing quota reserve: %+v", cfg)
	}
}

func TestShutdownDrainsSSEAndStopsAdmission(t *testing.T) {
	release, drained := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(drained)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: start\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
			fmt.Fprint(w, "data: end\n\n")
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	// Shutdown closes the listener before dispatching this callback.
	srv.Config.RegisterOnShutdown(func() {
		if conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), 100*time.Millisecond); err == nil {
			conn.Close()
			t.Error("new connection accepted during shutdown")
		}
		close(release)
	})
	err = shutdown(srv.Config, func() { t.Error("SSE canceled before its budget") }, shutdownTimeouts{time.Second, 2 * time.Second}, func(context.Context) error {
		select {
		case <-drained:
			return nil
		default:
			return errors.New("cleanup started before SSE handler finished")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil || string(body) != "data: start\n\ndata: end\n\n" {
		t.Fatalf("stream %q: %v", body, err)
	}
}

func TestShutdownCancelsStalledRequest(t *testing.T) {
	requests, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan struct{})
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(returned)
	}))
	srv.Config.BaseContext = func(net.Listener) context.Context { return requests }
	srv.Start()
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	start := time.Now()
	cfg := shutdownTimeouts{50 * time.Millisecond, time.Second}
	err = shutdown(srv.Config, cancel, cfg, func(context.Context) error {
		select {
		case <-returned:
			return nil
		default:
			return errors.New("cleanup ran before cancellation")
		}
	})
	if elapsed := time.Since(start); err != nil || requests.Err() == nil || elapsed < cfg.http || elapsed >= cfg.total {
		t.Fatalf("shutdown took %s: %v, request context: %v", elapsed, err, requests.Err())
	}
}

func TestShutdownForcesUncooperativeConnectionClosed(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)
	res, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	start := time.Now()
	err = shutdown(srv.Config, func() {}, shutdownTimeouts{40 * time.Millisecond, 400 * time.Millisecond}, func(context.Context) error { return nil })
	if err != nil || time.Since(start) >= 400*time.Millisecond {
		t.Fatalf("failed to reserve cleanup time: %v", err)
	}
	if _, err := io.ReadAll(res.Body); err == nil {
		t.Fatal("expected premature stream close")
	}
}

func TestShutdownBoundsBlockedCleanup(t *testing.T) {
	blocked := make(chan struct{})
	defer close(blocked)
	start := time.Now()
	err := shutdown(&http.Server{}, func() {}, shutdownTimeouts{20 * time.Millisecond, 80 * time.Millisecond}, func(context.Context) error {
		<-blocked
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("cleanup deadline: %v", err)
	}
}
