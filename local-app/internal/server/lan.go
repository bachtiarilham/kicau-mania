package server

import (
	"context"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"kicau.local/edge/config"
	"kicau.local/edge/internal/app"
	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/infra/storage/filesystem"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

func runLAN(c config.Config) error {
	for _, dir := range []string{c.DataDir, c.RuntimeDir} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			return e
		}
	}
	lock, e := filesystem.Lock(filepath.Join(c.DataDir, "edge.lock"))
	if e != nil {
		return fmt.Errorf("another local-app instance is running")
	}
	defer lock.Close()
	mediaLock, e := filesystem.Lock(filepath.Join(c.RuntimeDir, "mediamtx.lock"))
	if e != nil {
		return fmt.Errorf("media runtime directory is in use")
	}
	defer mediaLock.Close()
	listener, e := net.Listen("tcp", c.Listen)
	if e != nil {
		return fmt.Errorf("cannot bind HTTP_ADDR; check that the configured port is free")
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager, e := app.NewCoordinator(ctx, c)
	if e != nil {
		return e
	}
	restoreCtx, stopRestore := context.WithCancel(ctx)
	restoreDone := make(chan struct{})
	defer func() { stopRestore(); manager.Close(); <-restoreDone }()
	server := &http.Server{Handler: manager, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	httpListener := &lanHTTP{server: server, done: make(chan error, 1)}
	httpListener.serve(listener)
	go func() {
		defer close(restoreDone)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		manager.Restore()
		for restoreCtx.Err() == nil {
			manager.ApplyArenaSettings(httpListener.rebind)
			select {
			case <-restoreCtx.Done():
				return
			case <-manager.ArenaUpdates():
			case <-ticker.C:
				manager.Restore()
			}
		}
	}()
	_, port, _ := net.SplitHostPort(c.Listen)
	address := "http://127.0.0.1:" + port
	logger.Info("LAN API available; frontend is provided separately", zap.String("url", address))
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	select {
	case <-signals:
	case e = <-httpListener.done:
		if errors.Is(e, http.ErrServerClosed) {
			e = nil
		}
	}
	stopRestore()
	<-restoreDone
	shutdown, stop := context.WithTimeout(context.Background(), 40*time.Second)
	defer stop()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		if e == nil {
			e = err
		}
	}
	return e
}

type lanHTTP struct {
	mu       sync.Mutex
	server   *http.Server
	listener net.Listener
	done     chan error
}

func (h *lanHTTP) serve(listener net.Listener) {
	h.listener = listener
	go func() {
		err := h.server.Serve(listener)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.listener == listener {
			h.done <- err
		}
	}()
}

func (h *lanHTTP) rebind(address string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.listener
	if old.Addr().String() == address {
		return nil
	}
	replacement, err := net.Listen("tcp", address)
	if err == nil {
		h.serve(replacement)
		_ = old.Close()
		return nil
	}
	_, oldPort, _ := net.SplitHostPort(old.Addr().String())
	_, nextPort, splitErr := net.SplitHostPort(address)
	if splitErr != nil || nextPort != oldPort {
		return err
	}
	// A wildcard bind can overlap the existing loopback bind on the same port.
	prior := old.Addr().String()
	h.listener = nil
	_ = old.Close()
	next, err := net.Listen("tcp", address)
	if err == nil {
		h.serve(next)
		return nil
	}
	restored, restoreErr := net.Listen("tcp", prior)
	if restoreErr != nil {
		h.done <- errors.Join(err, restoreErr)
		return errors.Join(err, restoreErr)
	}
	h.serve(restored)
	return err
}
