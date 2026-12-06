package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/lynxbase/nsop/internal/store"
)

func cmdSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage:
  nsop sync [--run id]... [--result id]... [--dry-run] [--concurrency n] <from> <to>

Copy the runs, blobs and suite results that store <to> lacks from store
<from>. A store is a directory or s3://bucket/prefix. Files that <to> has
already are skipped, so an interrupted sync can be run again. Nothing is
deleted.

`)
		fs.PrintDefaults()
	}
	var runs, results runList
	fs.Var(&runs, "run", "run `id` to copy; repeat for several (default every run and result)")
	fs.Var(&results, "result", "suite result `id` to copy; repeat for several (default every run and result)")
	dryRun := fs.Bool("dry-run", false, "print what would be copied and copy nothing")
	concurrency := fs.Int("concurrency", 16, "files copied at once")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return errors.New("sync: give a store to copy from and one to copy to")
	}
	if *concurrency < 1 {
		return errors.New("sync: --concurrency must be at least 1")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	from, err := store.Open(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	to, err := store.Open(ctx, fs.Arg(1))
	if err != nil {
		return err
	}
	verb := "copy"
	if *dryRun {
		verb = "dry run, would copy"
	}
	fmt.Fprintf(os.Stderr, "sync %s to %s\n", from, to)
	total, err := store.Sync(ctx, from, to, store.SyncOptions{
		Runs:        runs,
		Results:     results,
		DryRun:      *dryRun,
		Concurrency: *concurrency,
		Progress:    func(r store.SyncResult) { printSynced(r, verb) },
	})
	printSynced(total, verb)
	return err
}

func printSynced(r store.SyncResult, verb string) {
	line := fmt.Sprintf("%-26s %s %d files, %s, %d skipped", r.Name, verb, r.Files, formatBytes(r.Bytes), r.Skipped)
	if r.Err != nil {
		line += "; failed: " + strings.ReplaceAll(r.Err.Error(), "\n", "; ")
	}
	fmt.Println(line)
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v, i := float64(n)/unit, 0
	for ; v >= unit && i < 3; i++ {
		v /= unit
	}
	return fmt.Sprintf("%.1f %ciB", v, "KMGT"[i])
}

// runList is a flag that may be given several times.
type runList []string

func (l *runList) String() string { return strings.Join(*l, ",") }

func (l *runList) Set(v string) error {
	if err := store.CheckID(v); err != nil {
		return err
	}
	*l = append(*l, v)
	return nil
}
