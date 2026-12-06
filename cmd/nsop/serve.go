package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lynxbase/nsop/internal/api"
	"github.com/lynxbase/nsop/internal/buildinfo"
	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/store"
)

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage:
  nsop serve [--data store] [--addr host:port] [--poll duration]

Serve the site and its API from the newest 100 runs of the results store,
by start time. POST /api/v1/runs imports bundles and POST
/api/v1/suites/results suite results when NSOP_UPLOAD_TOKEN is set; requests
must send it as a bearer token.

`)
		fs.PrintDefaults()
	}
	data := fs.String("data", "./data", "results `store`: a directory or s3://bucket/prefix")
	addr := fs.String("addr", ":8080", "`address` to listen on")
	poll := fs.Duration("poll", 0, "how often to check the store for new runs (default 2s for a directory, 30s for a bucket)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if *poll < 0 {
		return errors.New("serve: --poll must not be negative")
	}
	st, err := store.Open(context.Background(), *data)
	if err != nil {
		return err
	}
	if *poll == 0 {
		*poll = 2 * time.Second
		if st.Remote() {
			*poll = 30 * time.Second
		}
	}
	log.Info("opening store", "store", st.String(), "poll", *poll)
	cat, err := catalog.New(st, log, *poll)
	if err != nil {
		return err
	}
	snap, err := cat.Snapshot()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(cat, st, log, os.Getenv("NSOP_UPLOAD_TOKEN")),
		ReadHeaderTimeout: 10 * time.Second,
		// Uploads and zip downloads of whole runs can take minutes.
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  2 * time.Minute,
		ErrorLog:     slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	log.Info("serving", "version", buildinfo.Version, "commit", buildinfo.Commit, "addr", ln.Addr().String(), "runs", len(snap.Runs()))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
