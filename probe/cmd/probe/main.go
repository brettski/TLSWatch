// SPDX-License-Identifier: AGPL-3.0-only

// Command probe serves the TLSWatch certificate check API.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/brettski/tlswatch/probe/internal/check"
)

// version is the commit of the build, set by the Dockerfile.
var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("probe stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Cloud Run supplies PORT.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// The deploy sets REGION.
	checker, err := newChecker(os.Getenv("REGION"))
	if err != nil {
		return err
	}

	srv := newServer(":"+port, newHandler(version, checker.Check))

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("probe listening", "port", port, "vantage", checker.Vantage())

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	// Cloud Run allows 10 seconds between SIGTERM and SIGKILL.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newChecker(region string) (*check.Checker, error) {
	return check.New(cmp.Or(region, "local"), version)
}

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:        addr,
		Handler:     handler,
		ReadTimeout: 5 * time.Second,
		// Starts before the body is read, and a check may take 15 seconds.
		WriteTimeout: 25 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

func newHandler(version string, run checkFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	mux.HandleFunc("POST /v1/check", handleCheck(run))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("encode response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeBody(w, status, body)
}

func writeBody(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		slog.Error("write response", "error", err)
	}
}
