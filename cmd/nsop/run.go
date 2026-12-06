package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/runner"
	"github.com/lynxbase/nsop/internal/store"
)

func cmdRun(args []string) error {
	hostname, _ := os.Hostname()
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: nsop run --repo <path or URL> --ref <tag, branch or commit> (--out <bundle dir> | --data <store>) [flags]

Benchmark one commit and write the run bundle. With --data the bundle is
imported into the results store, also when the run failed or is partial;
without --out it is then written to a temporary directory and removed.

`)
		fs.PrintDefaults()
	}
	var (
		opts                       runner.Options
		kind, packages, bench, tag string
		data                       string
		env                        envFlags
	)
	fs.StringVar(&opts.Repo, "repo", "", "git repository to benchmark: a local path, an HTTPS URL or an SSH address (git@host:owner/name.git); it is cloned, never modified")
	fs.StringVar(&opts.Ref, "ref", "", "tag, branch or commit to run")
	fs.StringVar(&opts.Out, "out", "", "bundle directory to write; must not exist or be empty")
	fs.StringVar(&data, "data", "", "results store to import the bundle into: a directory or s3://bucket/prefix")
	fs.StringVar(&kind, "kind", "", "release, nightly or commit (default release when a release tag points at the commit, else commit)")
	fs.StringVar(&opts.Branch, "branch", "", "branch the run belongs to (default the branch --ref names, else main)")
	fs.StringVar(&packages, "packages", "./...", "comma-separated package patterns")
	fs.StringVar(&bench, "bench", "", "regexp of the top-level benchmark names to run (default all)")
	fs.IntVar(&opts.Count, "count", 10, "samples per benchmark")
	fs.StringVar(&opts.Benchtime, "benchtime", "1s", "go test -benchtime")
	fs.DurationVar(&opts.Timeout, "timeout", 10*time.Minute, "timeout of one go test call")
	fs.BoolVar(&opts.MutexProfile, "mutexprofile", false, "also write a mutex profile per benchmark")
	fs.StringVar(&opts.RunnerName, "runner-name", hostname, "name of the runner")
	env.register(fs)
	fs.StringVar(&opts.Trigger, "trigger", "manual", `what started the run: "tag push", "schedule", "manual"`)
	fs.StringVar(&opts.TriggeredBy, "triggered-by", "", "who or what triggered the run")
	fs.StringVar(&opts.GitHub, "github", "", "GitHub owner/name (default parsed from the origin URL of --repo)")
	fs.StringVar(&tag, "release-tag", release.DefaultTagPattern, "regexp of release tags")
	fs.StringVar(&opts.Workdir, "workdir", "", "directory for the clone and test binaries, reused across runs (default a temporary directory)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("run: unexpected arguments %q", fs.Args())
	}
	opts.MachineType, opts.EnvName, opts.RunnerNote, opts.Disk = env.MachineType, env.Name, env.Note, env.Disk
	if opts.Repo == "" || opts.Ref == "" {
		return errors.New("run: --repo and --ref are required")
	}
	if opts.Out == "" && data == "" {
		return errors.New("run: give --out, --data or both")
	}
	switch k := model.RunKind(kind); k {
	case "", model.KindRelease, model.KindNightly, model.KindCommit:
		opts.Kind = k
	default:
		return fmt.Errorf("run: --kind %q is not release, nightly or commit", kind)
	}
	for p := range strings.SplitSeq(packages, ",") {
		if p = strings.TrimSpace(p); p != "" {
			opts.Packages = append(opts.Packages, p)
		}
	}
	if len(opts.Packages) == 0 {
		return errors.New("run: --packages is empty")
	}
	var err error
	if bench != "" {
		if opts.Bench, err = regexp.Compile(bench); err != nil {
			return fmt.Errorf("run: --bench: %w", err)
		}
	}
	if opts.ReleaseTag, err = regexp.Compile(tag); err != nil {
		return fmt.Errorf("run: --release-tag: %w", err)
	}
	if opts.Count < 1 || opts.Timeout <= 0 || opts.Benchtime == "" {
		return errors.New("run: --count, --timeout and --benchtime must be positive")
	}

	// The first SIGINT or SIGTERM lets the current go test call finish and
	// writes a partial bundle; a second one kills nsop.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		signal.Reset(os.Interrupt, syscall.SIGTERM)
		fmt.Fprintln(os.Stderr, "nsop: interrupted, finishing the current go test call")
		cancel()
	}()

	if opts.Out == "" {
		tmp, err := os.MkdirTemp("", "nsop-bundle-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		opts.Out = tmp
	} else if data == "" {
		defer func() { fmt.Println(opts.Out) }()
	}

	// Open the store first, so that a wrong location fails before the
	// benchmarks run.
	var st *store.Store
	if data != "" {
		if st, err = store.Open(ctx, data); err != nil {
			return err
		}
	}
	dir, err := runner.Run(ctx, opts)
	if dir == "" || st == nil {
		return err
	}
	im := &importer.Importer{Store: st, Functions: profile.IndexFunctions}
	imp, ierr := im.Import(dir)
	if ierr != nil {
		return errors.Join(err, ierr)
	}
	printImported(imp)
	return err
}
