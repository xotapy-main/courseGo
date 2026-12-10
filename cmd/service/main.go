// Package main provides main functionality.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	"github.com/xotapy-main/courseGo/internal/config"
	"github.com/xotapy-main/courseGo/internal/container"
)

func main() {
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", slog.String("error", err.Error()))
		stop()
		os.Exit(1)
	}

	c, err := container.New(rootCtx, cfg)
	if err != nil {
		slog.Error("container init error", slog.String("error", err.Error()))
		stop()
		os.Exit(1)
	}

	c.Poller.Start(context.WithoutCancel(rootCtx))
	c.CmdConsumer.Start(context.WithoutCancel(rootCtx))

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           c.Router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		c.Logger.Info("starting http server", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go func() {
		if err := c.GRPCServer.Serve(); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- err
		}
	}()

	select {
	case <-rootCtx.Done():
		c.Logger.Info("shutdown signal received")
	case srvErr := <-errCh:
		if srvErr != nil {
			c.Logger.Error("server error", slog.String("error", srvErr.Error()))
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	// 1. Stop accepting new requests on both transports.
	if err := srv.Shutdown(shutdownCtx); err != nil {
		c.Logger.Error("http server shutdown error", slog.String("error", err.Error()))
	}
	c.GRPCServer.GracefulStopWithTimeout(cfg.ShutdownTimeout)

	// 2. Consumer: finish the in-flight message, then stop fetching.
	if err := c.CmdConsumer.Shutdown(shutdownCtx); err != nil {
		c.Logger.Error("trip commands consumer shutdown", slog.String("error", err.Error()))
	}

	// 3. Background workers.
	if err := c.Poller.Shutdown(shutdownCtx); err != nil {
		c.Logger.Error("position poller shutdown error", slog.String("error", err.Error()))
	}
	c.PosHub.Shutdown()

	// 4. Outbound clients and DB pool.
	if err := c.Producer.Close(); err != nil {
		c.Logger.Error("kafka producer close", slog.String("error", err.Error()))
	}
	if err := c.DLQPublisher.Close(); err != nil {
		c.Logger.Error("dlq publisher close", slog.String("error", err.Error()))
	}
	c.PushClient.Close()
	c.Pool.Close()

	// 5. Telemetry last, so shutdown logs still get exported.
	if c.TracerProvider != nil {
		_ = c.TracerProvider.Shutdown(shutdownCtx)
	}
	if c.MeterProvider != nil {
		_ = c.MeterProvider.Shutdown(shutdownCtx)
	}
	c.Logger.Info("service stopped cleanly")
}
