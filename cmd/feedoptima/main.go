// Command feedoptima runs the FeedOptima web app: one process that serves the
// JSON API and the embedded frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Joshfyn/feedoptima/internal/api"
	"github.com/Joshfyn/feedoptima/internal/store"
	"github.com/Joshfyn/feedoptima/web"
)

// Set at build time by the Makefile.
var (
	version = "0.1.0"
	commit  = "unknown"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "FeedOptima could not start:", err)
		os.Exit(1)
	}
}

func run() error {
	addr, err := listenAddr(os.Getenv("FEEDOPTIMA_HOST"), os.Getenv("FEEDOPTIMA_PORT"))
	if err != nil {
		return err
	}
	dataDir := os.Getenv("FEEDOPTIMA_DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}

	// Take the port before touching the database, so that a second copy
	// started by mistake stops without opening the first one's files.
	listener, err := net.Listen("tcp", addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("%s is already in use. Stop the other program, or set FEEDOPTIMA_PORT to another port", addr)
	} else if err != nil {
		return fmt.Errorf("cannot listen on %s: %w", addr, err)
	}
	defer listener.Close()

	if err := store.PrepareDir(dataDir); err != nil {
		return err
	}
	db := store.Open(dataDir)
	defer db.Close()
	// An unusable file is explained on screen. A failed migration stops here.
	if db.Status(context.Background()).State == "ok" {
		if err := db.Prepare(context.Background()); err != nil {
			return err
		}
	}

	handler, err := api.New(api.Config{Version: version, Commit: commit, DB: db, Assets: web.Dist(), Pages: web.Pages})
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	slog.Info("FeedOptima is running", "url", "http://"+displayAddr(addr), "version", version, "commit", commit)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("stopping")
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

// listenAddr defaults to this computer only, because the app has no login.
func listenAddr(host, port string) (string, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "8080"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("FEEDOPTIMA_PORT is %q, but it must be a number from 1 to 65535", port)
	}
	return net.JoinHostPort(host, port), nil
}

func displayAddr(addr string) string {
	host, port, _ := net.SplitHostPort(addr)
	if host == "127.0.0.1" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
