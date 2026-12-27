// Package server serves HTTP until the process is told to stop, and then lets
// the work in progress finish.
package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ShutdownLimit is the most a stopping process waits for its work in progress.
// A comprobante takes about 2 s, 5 s when the SRI is slow. The deploy has no
// API meanwhile, so it is not longer: whatever is cut is recovered as after a
// crash. The container's stop_grace_period (deploy/docker-compose.prod.yaml)
// must be longer, or Docker kills the process first.
const ShutdownLimit = 10 * time.Second

// Run serves srv until ctx is done. Then it stops accepting requests, calls
// every drain at once, and returns when the open requests and the drains have
// finished, or after limit. A drain stops its background work from taking
// anything new and returns when what it had in progress is done.
// The error is only that of a server that could not serve.
func Run(ctx context.Context, srv *http.Server, limit time.Duration, logger *zap.Logger, drains ...func()) error {
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	start := time.Now()
	logger.Info("shutting down, finishing the work in progress", zap.Duration("limit", limit))
	limited, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	var pending sync.WaitGroup
	pending.Go(func() { _ = srv.Shutdown(limited) }) // only fails at the limit, logged below
	for _, drain := range drains {
		pending.Go(drain)
	}
	finished := make(chan struct{})
	go func() {
		pending.Wait()
		close(finished)
	}()

	select {
	case <-finished:
	case <-limited.Done():
	}
	if limited.Err() != nil {
		logger.Warn("shutdown limit reached, leaving work unfinished", zap.Duration("after", time.Since(start)))
	} else {
		logger.Info("work in progress finished", zap.Duration("after", time.Since(start)))
	}
	return nil
}
