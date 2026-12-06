package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/runner"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
	"github.com/lynxbase/nsop/internal/suiterun"
)

func cmdSuiteRun(args []string) error {
	fs := flag.NewFlagSet("suite run", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: nsop suite run --repo <path or URL> --ref <ref> --suite <key> --scale <key> (--out <dir> | --data <store>) [flags]

Run one suite of the repository's nsop.yaml at one scale for one revision
and write the result directory. With --data the result is stored, also when
it is partial or failed; without --out it is written to a temporary
directory, which is removed unless the store refuses the result or the
harness's result.json is invalid. It exits 0 when the result is ok.

`)
		fs.PrintDefaults()
	}
	var (
		opts          suiterun.Options
		data, queries string
		tag           string
		env           envFlags
		replace       bool
	)
	fs.StringVar(&opts.Repo, "repo", "", "git repository: a local path, an HTTPS URL or an SSH address; it is cloned, never modified")
	fs.StringVar(&opts.Ref, "ref", "", "tag, branch or commit to run")
	fs.StringVar(&opts.Suite, "suite", "", "suite key of nsop.yaml")
	fs.StringVar(&opts.Scale, "scale", "", "scale key of the suite")
	fs.StringVar(&opts.Out, "out", "", "result directory to write; must not exist or be empty")
	fs.StringVar(&data, "data", "", "results store to store the result in: a directory or s3://bucket/prefix")
	fs.StringVar(&queries, "queries", "", "comma-separated query keys to run; only with --out and without --data (default all)")
	fs.StringVar(&opts.Binary, "binary", "", "a built binary of the revision, passed to the harness as NSOP_BINARY")
	fs.DurationVar(&opts.Timeout, "timeout", 0, "time the harness has (default the suite's timeout, else 6h)")
	fs.StringVar(&opts.Branch, "branch", "", "branch the revision belongs to (default the branch --ref names, else main)")
	fs.StringVar(&opts.GitHub, "github", "", "GitHub owner/name (default parsed from the origin URL of --repo)")
	fs.StringVar(&tag, "release-tag", release.DefaultTagPattern, "regexp of release tags")
	fs.BoolVar(&replace, "replace", false, "store the result although its slot holds one of the same date, and delete that one")
	fs.StringVar(&opts.Workdir, "workdir", "", "directory for the checkout and the harness's output, reused across runs (default a temporary directory)")
	env.register(fs)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("suite run: unexpected arguments %q", fs.Args())
	}
	if opts.Repo == "" || opts.Ref == "" || opts.Suite == "" || opts.Scale == "" {
		return errors.New("suite run: --repo, --ref, --suite and --scale are required")
	}
	if opts.Out == "" && data == "" {
		return errors.New("suite run: give --out, --data or both")
	}
	if opts.Queries = splitList(queries); len(opts.Queries) > 0 && (opts.Out == "" || data != "") {
		return errors.New("suite run: --queries needs --out and no --data, so that a store holds whole suites")
	}
	if opts.Timeout < 0 {
		return errors.New("suite run: --timeout must not be negative")
	}
	var err error
	if opts.ReleaseTag, err = regexp.Compile(tag); err != nil {
		return fmt.Errorf("suite run: --release-tag: %w", err)
	}
	opts.Env = runner.EnvOptions(env)

	// The first SIGINT or SIGTERM stops the harness as a timeout does and
	// records what it measured; a second one kills nsop.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		signal.Reset(os.Interrupt, syscall.SIGTERM)
		fmt.Fprintln(os.Stderr, "nsop: interrupted, stopping the harness")
		cancel()
	}()

	keep := opts.Out != ""
	if !keep {
		tmp, err := os.MkdirTemp("", "nsop-result-")
		if err != nil {
			return err
		}
		// A result the store refused is kept, so that a run of hours can
		// still be imported.
		defer func() {
			if !keep {
				os.RemoveAll(tmp)
			}
		}()
		opts.Out = tmp
	}
	var st *store.Store
	if data != "" {
		if st, err = store.Open(ctx, data); err != nil {
			return err
		}
	}
	res, err := suiterun.Run(ctx, opts)
	if err != nil {
		return fmt.Errorf("suite run: %w", err)
	}
	// What the harness measured of an invalid result stays on this machine
	// too, to be made a valid result.
	if _, err := os.Stat(filepath.Join(opts.Out, suiterun.HarnessResultFile)); err == nil && !keep {
		keep = true
		fmt.Fprintf(os.Stderr, "nsop: the result directory is %s; %s holds what the harness measured\n", opts.Out, suiterun.HarnessResultFile)
	}
	if st != nil {
		a, err := suite.Add(st, opts.Out, replace)
		if err != nil {
			keep = true
			if errors.Is(err, suite.ErrSlotTaken) {
				err = fmt.Errorf("%w; give --replace to replace it", err)
			}
			fmt.Fprintf(os.Stderr, "nsop: the result directory is %s; import it with nsop suite import\n", opts.Out)
			return fmt.Errorf("suite run: store the result: %w", err)
		}
		printAdded(a, st)
		(&slugWarner{st: st}).check(a.Result.Repository)
	} else {
		fmt.Println(opts.Out)
	}
	if res.Status != suite.StatusOK {
		return fmt.Errorf("suite run: the result is %s: %s", res.Status, res.Failure)
	}
	return nil
}
