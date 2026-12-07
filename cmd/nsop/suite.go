package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

const suiteUsage = `Usage: nsop suite <command> [flags]

Commands:
  run     run one suite at one scale for one revision and store the result
  import  store result directories and result files of nsop, ClickBench and JSONBench
  list    list the suite results of a store
  check   validate nsop.yaml and its query texts, or result files

docs/suites.md describes suites. Run "nsop suite <command> -h" for the
flags of a command.
`

func cmdSuite(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, suiteUsage)
		return errors.New("suite: no command given")
	}
	switch cmd, args := args[0], args[1:]; cmd {
	case "run":
		return cmdSuiteRun(args)
	case "import":
		return cmdSuiteImport(args)
	case "list":
		return cmdSuiteList(args)
	case "check":
		return cmdSuiteCheck(args)
	case "-h", "-help", "--help", "help":
		fmt.Print(suiteUsage)
		return nil
	default:
		return fmt.Errorf("suite: unknown command %q\n\n%s", cmd, suiteUsage)
	}
}

func cmdSuiteImport(args []string) error {
	fs := flag.NewFlagSet("suite import", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: nsop suite import --data <store> [flags] <result directory or file>...

Store suite results. A directory is a result directory as nsop suite run
--out writes it. A file is a result.json of nsop, or a result file that
ClickBench or JSONBench publish, which is converted and stored with the
original next to it. A result the store holds already is skipped; a result
of the same slot and date is refused unless --replace is given.

`)
		fs.PrintDefaults()
	}
	data := fs.String("data", "", "results `store`: a directory or s3://bucket/prefix")
	format := fs.String("format", "", "nsop, clickbench or jsonbench (default recognized by the fields of a file)")
	repo := fs.String("repo", "", "slug of the repository whose suite the results join (default the repository of nsop results; required for the others)")
	suiteKey := fs.String("suite", "", "suite key (default from the file, or clickbench or jsonbench)")
	system := fs.String("system", "", "system key (default from the file)")
	systemName := fs.String("system-name", "", "name the system is shown under (default from the file)")
	systemVersion := fs.String("system-version", "", "system version, when the file names none")
	scale := fs.String("scale", "", "scale: a key such as 1000m, which means 1000000000 rows, or key=rows")
	queryKeys := fs.String("query-keys", "", "comma-separated names of the queries of a ClickBench or JSONBench file, in order (default the declared queries of the suite, else q1 to qN)")
	url := fs.String("url", "", "where the file was published")
	license := fs.String("license", "", "SPDX identifier of the file's licence (default CC-BY-NC-SA-4.0 for ClickBench and JSONBench)")
	commit := fs.String("commit", "", "make the result one of the repository's own system at this full commit hash")
	tag := fs.String("tag", "", "make the result one of the repository's own system at this release tag")
	envFromRun := fs.String("env-from-run", "", "record the environment of this run of the store (an id, tag or version) as the result's")
	replace := fs.Bool("replace", false, "delete a result of the same slot and date")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *data == "" || fs.NArg() == 0 {
		fs.Usage()
		return errors.New("suite import: give --data and at least one result")
	}
	switch *format {
	case "", suite.FormatNsop, suite.FormatClickBench, suite.FormatJSONBench:
	default:
		return fmt.Errorf("suite import: --format %q is not nsop, clickbench or jsonbench", *format)
	}
	if *commit != "" && !regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`).MatchString(*commit) {
		return fmt.Errorf("suite import: --commit %q is not a full commit hash", *commit)
	}
	var sc *suite.Scale
	if *scale != "" {
		s, err := parseScale(*scale)
		if err != nil {
			return fmt.Errorf("suite import: --scale: %w", err)
		}
		sc = &s
	}
	st, err := store.Open(context.Background(), *data)
	if err != nil {
		return err
	}
	var env *model.Environment
	if *envFromRun != "" {
		run, err := findRun(st, *envFromRun)
		if err != nil {
			return fmt.Errorf("suite import: --env-from-run: %w", err)
		}
		e := run.Env()
		env = &e
	}
	adder := suite.NewAdder(st)

	storeRuns := sync.OnceValues(func() ([]*model.Run, error) { return completeRuns(st) })
	// noRun is set by change when it moves a result to a revision the store
	// has no run of.
	var noRun bool

	// change applies the flags that override what a result says to r, read
	// from the result directory dir.
	change := func(r *suite.Result, dir string) error {
		noRun = false
		// An own result of another repository, which nsop suite run wrote in
		// the repository that holds the suite, becomes one of repo at the
		// revision the flags give.
		var moved *suite.Revision
		if *repo != "" && (*commit != "" || *tag != "") && r.Revision != nil && !strings.EqualFold(r.Repository, *repo) {
			moved = r.Revision
			r.Revision = nil
			if r.Source.Scripts == "" {
				scripts, err := scriptsOf(r.Repository, moved.Commit, dir)
				if err != nil {
					return err
				}
				r.Source.Scripts = scripts
			}
			// nsop suite run's default, of the other repository's revision.
			if r.System.Version == cmpOr(moved.Version, shortCommit(moved.Commit)) {
				r.System.Version = ""
			}
		}
		if *repo != "" {
			r.Repository = *repo
		}
		if *suiteKey != "" {
			r.Suite = *suiteKey
		}
		if *system != "" {
			r.System.Key = *system
		}
		if *systemName != "" {
			r.System.Name = *systemName
		}
		if *systemVersion != "" {
			r.System.Version = *systemVersion
		}
		if sc != nil {
			r.Scale = *sc
		}
		if *commit != "" || *tag != "" {
			if r.Revision == nil {
				r.Revision = new(suite.Revision)
			}
			if *commit != "" {
				r.Revision.Commit = *commit
			}
			if *tag != "" {
				r.Revision.Tag, r.Revision.Version = *tag, release.Version(*tag)
			}
			if moved != nil {
				runs, err := storeRuns()
				if err != nil {
					return err
				}
				if run := runAt(runs, *repo, *commit, *tag); run != nil {
					r.Revision.Branch, r.Revision.CommitDate = run.Branch, &run.CommitDate
				} else {
					noRun = true
				}
			}
			// As nsop suite run records it: the revision's version, else
			// its short commit.
			if r.System.Version == "" {
				r.System.Version = cmpOr(r.Revision.Version, shortCommit(r.Revision.Commit))
			}
		}
		if env != nil {
			r.Environment = *env
		}
		return nil
	}
	failed := 0
	warner := &slugWarner{st: st}
	for _, arg := range fs.Args() {
		a, err := importOne(st, adder, arg, *format, change, suite.ImportOptions{
			Repository: *repo, Suite: *suiteKey, System: *system, SystemName: *systemName, SystemVersion: *systemVersion, Scale: sc,
			QueryKeys: splitList(*queryKeys), URL: *url, License: *license,
		}, *replace)
		if errors.Is(err, suite.ErrSlotTaken) {
			err = fmt.Errorf("%w; give --replace to replace it", err)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "nsop: %s: %s\n", arg, strings.ReplaceAll(err.Error(), "\n", "\n  "))
			failed++
			continue
		}
		printAdded(a, st)
		warner.check(a.Result.Repository)
		if noRun {
			rev := *tag
			if *commit != "" {
				rev = shortCommit(*commit)
			}
			fmt.Fprintf(os.Stderr, "nsop: warning: %s: no run of %s in %s: the result is stored without branch and commit date, so the site orders it among the revisions by the date it was measured; import it again with --replace once the store holds the run\n", arg, rev, *data)
		}
		if (*commit != "" || *tag != "") && *systemVersion == "" {
			if w := versionWarning(a.Result); w != "" {
				fmt.Fprintf(os.Stderr, "nsop: warning: %s: %s; --system-version overrides it\n", arg, w)
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("suite import: %d of %d not imported", failed, fs.NArg())
	}
	return nil
}

// importOne stores one result directory or file. A file is copied into a
// temporary result directory first, converted when it is not nsop's.
func importOne(st *store.Store, adder *suite.Adder, arg, format string, change func(*suite.Result, string) error, opt suite.ImportOptions, replace bool) (*suite.Added, error) {
	fi, err := os.Stat(arg)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "nsop-result-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	var r *suite.Result
	var original []byte
	if fi.IsDir() {
		if err := os.CopyFS(tmp, os.DirFS(arg)); err != nil {
			return nil, err
		}
		b, err := os.ReadFile(filepath.Join(tmp, store.ResultFile))
		if err != nil {
			return nil, err
		}
		if r, err = suite.ParseResult(b); err != nil {
			return nil, fmt.Errorf("%s: %w", store.ResultFile, err)
		}
	} else {
		b, err := os.ReadFile(arg)
		if err != nil {
			return nil, err
		}
		if format == "" {
			if format, err = suite.Format(b); err != nil {
				return nil, err
			}
		}
		if format == suite.FormatNsop {
			if r, err = suite.ParseResult(b); err != nil {
				return nil, err
			}
		} else {
			if opt.Repository == "" {
				return nil, fmt.Errorf("a %s file needs --repo, the repository whose suite it joins", format)
			}
			if len(opt.QueryKeys) == 0 {
				stored, err := adder.Stored()
				if err != nil {
					return nil, err
				}
				suiteKey := cmpOr(opt.Suite, format)
				if opt.QueryKeys, err = suite.DeclaredQueries(st, stored, opt.Repository, suiteKey); err != nil {
					return nil, err
				}
			}
			if r, err = suite.Convert(format, b, opt); err != nil {
				return nil, err
			}
			original = b
		}
	}
	if err := change(r, tmp); err != nil {
		return nil, err
	}
	if err := suite.WriteDir(tmp, r, original); err != nil {
		return nil, err
	}
	return adder.Add(tmp, replace)
}

func printAdded(a *suite.Added, st *store.Store) {
	r := a.Result
	what := fmt.Sprintf("%s %s on %s %s, %s, %s", r.System.Key, cmpOr(r.System.Version, "(no version)"), r.Suite, r.Scale.Key, r.Environment.Machine(), r.Date)
	fmt.Printf("nsop: %s: %s, %d queries\n", what, r.Status, len(r.Queries))
	for _, id := range a.Replaced {
		fmt.Printf("nsop: deleted %s, which it replaces\n", id)
	}
	if a.Existed {
		fmt.Printf("nsop: %s is stored already in %s; skipped\n", a.ID, st)
		return
	}
	if len(a.Rewritten) > 0 {
		fmt.Printf("nsop: replaced %s in %s; %s differed\n", a.ID, st, strings.Join(a.Rewritten, ", "))
		return
	}
	fmt.Printf("nsop: stored %s in %s\n", a.ID, st)
}

// scriptsOf is where the scripts of a result that nsop suite run wrote in
// repository repo at commit are: the suite's directory, which the
// suite.json in dir names, at that commit on GitHub, as the server links
// the scripts of a result of its own repository. It is "" when repo is not
// a GitHub owner/name or dir holds no suite.json.
func scriptsOf(repo, commit, dir string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, suite.DefinitionFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var def suite.Definition
	if err := json.Unmarshal(b, &def); err != nil {
		return "", fmt.Errorf("%s: %w", suite.DefinitionFile, err)
	}
	if commit == "" || def.Dir == "" || release.GitHubRepo("https://github.com/"+repo) != repo {
		return "", nil
	}
	return "https://github.com/" + repo + "/tree/" + commit + "/" + def.Dir, nil
}

// runAt returns the newest of runs, newest first, of repository repo at
// commit, or at tag when commit is empty; nil when there is none.
func runAt(runs []*model.Run, repo, commit, tag string) *model.Run {
	for _, run := range runs {
		if strings.EqualFold(catalog.Slug(run.Repo), repo) && (commit != "" && run.Commit == commit || commit == "" && run.Tag == tag) {
			return run
		}
	}
	return nil
}

// versionWarning says what is wrong with the system version of own result
// r: it is not the version of the result's tag, or without a tag, it is
// neither the short commit nor anything with a digit, as "dev", which a
// build without a version reports; "" when nothing is.
func versionWarning(r *suite.Result) string {
	v, rev := r.System.Version, r.Revision
	switch {
	case rev.Tag != "" && v != rev.Version:
		return fmt.Sprintf("system.version %q is not %s, the version of %s", v, rev.Version, rev.Tag)
	case rev.Tag == "" && v != shortCommit(rev.Commit) && !strings.ContainsAny(v, "0123456789"):
		return fmt.Sprintf("system.version %q is no version", v)
	}
	return ""
}

// slugWarner warns once per repository when a result's repository slug is
// none of the slugs of the store's runs: such a result is never shown next
// to a run, which a misspelt slug or a module path given for an
// owner/name slug causes.
type slugWarner struct {
	st     *store.Store
	slugs  []string // of the store's runs; nil until read
	warned map[string]bool
}

func (w *slugWarner) check(repo string) {
	if w.slugs == nil {
		runs, err := completeRuns(w.st)
		if err != nil {
			return
		}
		w.slugs = []string{}
		for _, run := range runs {
			if s := catalog.Slug(run.Repo); !slices.Contains(w.slugs, s) {
				w.slugs = append(w.slugs, s)
			}
		}
		w.warned = make(map[string]bool)
	}
	key := strings.ToLower(repo)
	if len(w.slugs) == 0 || w.warned[key] || slices.ContainsFunc(w.slugs, func(s string) bool { return strings.EqualFold(s, repo) }) {
		return
	}
	w.warned[key] = true
	fmt.Fprintf(os.Stderr, "nsop: warning: the store holds runs of %s but none of %s; its results match no run\n", strings.Join(w.slugs, ", "), repo)
}

// findRun returns the newest complete run of st whose id, tag or version
// is ref.
func findRun(st *store.Store, ref string) (*model.Run, error) {
	runs, err := completeRuns(st)
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		if run.ID == ref || run.Tag == ref || (run.Version != "" && run.Version == ref) {
			return run, nil
		}
	}
	return nil, fmt.Errorf("no run %q in %s", ref, st)
}

// completeRuns returns the complete runs of st, newest first.
func completeRuns(st *store.Store) ([]*model.Run, error) {
	ids, err := st.RunIDs()
	if err != nil {
		return nil, err
	}
	var runs []*model.Run
	for _, id := range slices.Backward(ids) {
		state, err := st.RunState(id)
		if err != nil || !state.Complete {
			continue
		}
		run, err := st.Run(id)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// parseScale reads "1000m", which is 1000000000 rows, or "key=rows".
func parseScale(s string) (suite.Scale, error) {
	if key, rows, ok := strings.Cut(s, "="); ok {
		n, err := strconv.ParseInt(rows, 10, 64)
		if err != nil || n <= 0 {
			return suite.Scale{}, fmt.Errorf("%q: rows must be a positive number", s)
		}
		return suite.Scale{Key: key, Rows: n}, nil
	}
	if m, ok := strings.CutSuffix(s, "m"); ok {
		if n, err := strconv.ParseInt(m, 10, 64); err == nil && n > 0 {
			return suite.Scale{Key: s, Rows: n * 1_000_000}, nil
		}
	}
	return suite.Scale{}, fmt.Errorf("%q is not a key such as 1000m or key=rows", s)
}

func splitList(s string) []string {
	var out []string
	for v := range strings.SplitSeq(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func shortCommit(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func cmdSuiteList(args []string) error {
	fs := flag.NewFlagSet("suite list", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "Usage: nsop suite list --data <store> [--repo slug] [--suite key] [--json]\n\nList the suite results of a store, each with the run of the store it\nmatches: same repository, revision and environment.\n\n")
		fs.PrintDefaults()
	}
	data := fs.String("data", "", "results `store`: a directory or s3://bucket/prefix")
	repo := fs.String("repo", "", "only the results of this repository")
	suiteKey := fs.String("suite", "", "only the results of this suite")
	asJSON := fs.Bool("json", false, "print the results as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *data == "" || fs.NArg() > 0 {
		fs.Usage()
		return errors.New("suite list: give --data and no arguments")
	}
	st, err := store.Open(context.Background(), *data)
	if err != nil {
		return err
	}
	stored, errs, err := suite.LoadStored(st)
	if err != nil {
		return err
	}
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "nsop:", err)
	}
	stored = slices.DeleteFunc(stored, func(s suite.Stored) bool {
		return (*repo != "" && !strings.EqualFold(s.Result.Repository, *repo)) || (*suiteKey != "" && s.Result.Suite != *suiteKey)
	})
	slices.SortStableFunc(stored, func(a, b suite.Stored) int {
		ra, rb := a.Result, b.Result
		for _, c := range []int{
			strings.Compare(strings.ToLower(ra.Repository), strings.ToLower(rb.Repository)),
			strings.Compare(ra.Suite, rb.Suite),
			compareBool(ra.Revision == nil, rb.Revision == nil),
			strings.Compare(ra.System.Key, rb.System.Key),
			strings.Compare(ra.Scale.Key, rb.Scale.Key),
			-strings.Compare(ra.Date, rb.Date),
		} {
			if c != 0 {
				return c
			}
		}
		return strings.Compare(a.ID, b.ID)
	})
	runs, err := completeRuns(st)
	if err != nil {
		return err
	}
	matched := func(r *suite.Result) string {
		for _, run := range runs {
			if suite.MatchRun(r, suite.FactsOfRun(run, catalog.Slug(run.Repo))) == suite.Matched {
				return run.ID
			}
		}
		return ""
	}
	if *asJSON {
		type entry struct {
			ID     string        `json:"id"`
			Run    string        `json:"run,omitempty"`
			Result *suite.Result `json:"result"`
		}
		out := make([]entry, len(stored))
		for i, s := range stored {
			out[i] = entry{s.ID, matched(s.Result), s.Result}
		}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "REPOSITORY\tSUITE\tSCALE\tSYSTEM\tVERSION\tMACHINE\tDATE\tSTATUS\tID\tRUN")
	for _, s := range stored {
		r := s.Result
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Repository, r.Suite, r.Scale.Key, r.System.Key,
			r.System.Version, r.Environment.Machine(), r.Date, r.Status, s.ID, cmpOr(matched(r), "-"))
	}
	return tw.Flush()
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func cmdSuiteCheck(args []string) error {
	fs := flag.NewFlagSet("suite check", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: nsop suite check [--repo dir] [result.json...]

Validate nsop.yaml of the repository at --repo with the query texts of
every suite, or the result files given, and print every problem with its
field path.

`)
		fs.PrintDefaults()
	}
	repo := fs.String("repo", ".", "repository `directory` whose nsop.yaml to check")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	failed := 0
	report := func(name string, err error) {
		failed++
		fmt.Fprintf(os.Stderr, "%s: %s\n", name, strings.ReplaceAll(err.Error(), "\n", "\n"+name+": "))
	}
	if fs.NArg() > 0 {
		for _, f := range fs.Args() {
			b, err := os.ReadFile(f)
			if err != nil {
				report(f, err)
				continue
			}
			r, err := suite.ParseResult(b)
			if err != nil {
				report(f, err)
				continue
			}
			fmt.Printf("%s: %s %s on %s %s, %s: %s, %d queries\n", f, r.System.Key, cmpOr(r.System.Version, "(no version)"),
				r.Suite, r.Scale.Key, r.Environment.Machine(), r.Status, len(r.Queries))
		}
	} else {
		b, err := os.ReadFile(filepath.Join(*repo, suite.DeclarationFile))
		if err != nil {
			return err
		}
		d, err := suite.ParseDeclaration(b)
		if err != nil {
			report(suite.DeclarationFile, err)
		} else {
			for _, s := range d.Suites {
				def, err := d.Definition(s.Key, os.DirFS(*repo))
				if err != nil {
					report(suite.DeclarationFile+": suite "+s.Key, err)
					continue
				}
				var systems []string
				for _, t := range def.Texts {
					if !slices.Contains(systems, t.System) {
						systems = append(systems, t.System)
					}
				}
				fmt.Printf("%s: suite %s: %d scales, %d queries, texts of %s\n", suite.DeclarationFile, s.Key,
					len(def.Scales), len(def.Queries), strings.Join(systems, ", "))
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("suite check: %d with problems", failed)
	}
	return nil
}
