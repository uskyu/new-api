package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/QuantumNous/new-api/common"
)

type shutdownTimeouts struct {
	http  time.Duration
	total time.Duration
}

func loadShutdownTimeouts() shutdownTimeouts {
	seconds := func(name string, fallback int) time.Duration {
		n := common.GetEnvOrDefault(name, fallback)
		if n <= 0 || int64(n) > int64((1<<63-1)/time.Second) {
			common.SysError(fmt.Sprintf("invalid %s; using %ds", name, fallback))
			n = fallback
		}
		return time.Duration(n) * time.Second
	}
	cfg := shutdownTimeouts{seconds("SHUTDOWN_HTTP_TIMEOUT", 5), seconds("SHUTDOWN_TIMEOUT", 8)}
	if cfg.http >= cfg.total {
		cfg.http = min(5*time.Second, cfg.total/2)
		common.SysError(fmt.Sprintf("SHUTDOWN_HTTP_TIMEOUT must be shorter than SHUTDOWN_TIMEOUT; using %s", cfg.http))
	}
	return cfg
}

func runHTTPServer(addr string, handler http.Handler, finishShutdown func(context.Context) error) error {
	stop, unregister := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer unregister()
	cfg := loadShutdownTimeouts()
	// The signal stops admission, not active SSE requests. Cancel those only
	// after their separate drain budget has expired.
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := &http.Server{
		Addr: addr, Handler: handler,
		BaseContext: func(net.Listener) context.Context { return requests },
	}
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe() }()
	var serveErr error
	select {
	case <-stop.Done():
		common.SysLog(fmt.Sprintf("shutdown requested: HTTP drain %s, total %s", cfg.http, cfg.total))
	case serveErr = <-served:
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
	}
	return errors.Join(serveErr, shutdown(srv, cancel, cfg, finishShutdown))
}

func shutdown(srv *http.Server, cancelRequests context.CancelFunc, cfg shutdownTimeouts, finish func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), cfg.total)
	defer cancel()
	// Keep the listener closed while canceled handlers enqueue their final
	// refunds. Call Shutdown just once: it dispatches every registered hook.
	grace := min(250*time.Millisecond, (cfg.total-cfg.http)/4)
	drain, cancelDrain := context.WithTimeout(ctx, cfg.http+grace)
	abort := time.AfterFunc(cfg.http, func() {
		cancelRequests()
		common.SysError(fmt.Sprintf("HTTP drain timed out after %s; canceled active requests", cfg.http))
	})
	err := srv.Shutdown(drain)
	abort.Stop()
	cancelDrain()
	if err != nil {
		cancelRequests()
		common.SysError("forcing remaining HTTP connections closed: " + err.Error())
		if err := srv.Close(); err != nil {
			common.SysError("HTTP close failed: " + err.Error())
		}
	}
	// sql.DB.Close has no context. Bound even an unresponsive driver, and
	// allow the cleanup goroutine to return if the caller has already left.
	done := make(chan error, 1)
	go func() { done <- finish(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("shutdown deadline %s reached; quota flush or database close may be incomplete: %w", cfg.total, ctx.Err())
	}
}
