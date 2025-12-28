package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"time"
)

func NewServer(
	logger *log.Logger,
	gs GoshortlyService,
) http.Handler {
	mux := http.NewServeMux()
	AddRoutes(
		mux,
		logger,
		gs,
	)
	var handler http.Handler = mux
	return handler
}

func RunServer(
	ctx context.Context,
	w io.Writer,
	args []string) error {
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	var logger *log.Logger = log.New(w, "", log.Ldate|log.Ltime|log.Lmicroseconds|log.Lshortfile)

	logger.Print("Establishing connection to the database...")
	pgconn := NewPostgresConnection(ctx, logger)
	logger.Print("Establishing connection to redis...")
	rdb := NewRedisClient(ctx, logger)
	logger.Print("Done.")

	bootstrapper := NewBootstraper(rdb, pgconn, logger)
	bootstrapper.Init(ctx)

	broker := NewRedisBroker(rdb)
	store := NewPgStore(pgconn)
	cache := NewRedisStore(rdb)

	goShortlyService := NewGoshortlyService(
		&broker,
		&cache,
		&store,
		logger,
	)

	srv := NewServer(logger, goShortlyService)

	httpServer := &http.Server{
		Addr:    net.JoinHostPort("0.0.0.0", "8080"),
		Handler: srv,
	}

	serverSetupError := make(chan error)

	go func() {
		logger.Printf("listening on %s", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverSetupError <- err
		}
	}()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()

		select {
		case <-ctx.Done():
			logger.Print("Shutdown signal received. Terminating the server")
			shutdownCtx := context.Background()
			shutdownCtx, cancel := context.WithTimeout(shutdownCtx, 5*time.Second)
			defer cancel()
			if err := httpServer.Shutdown(shutdownCtx); err != nil {
				fmt.Fprintf(os.Stderr, "Error shutting down http server : %s\n", err)
			}
		case err := <-serverSetupError:
			logger.Print("Server Error :", err)
		}

	}()
	wg.Wait()
	return nil
}
