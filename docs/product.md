# nsop: product description

## What nsop is

nsop is the public benchmark site of LynxDB. It answers two questions for every
release: did any hot path in the code get slower, and how does LynxDB compare
with other databases on the same data and machine. The name comes from `ns/op`,
the unit `go test -bench` prints.

It has two halves:

- **Micro benchmarks.** The Go `Benchmark*` functions in the LynxDB repo, run on
  every tag and every night on `main`, with a CPU and heap profile per benchmark
  and benchstat statistics between any two runs.
- **Systems benchmarks.** Whole-database suites (JSONBench, ClickBench, LogBench,
  SearchBench) that load the same dataset into LynxDB and other databases
  (ClickHouse, VictoriaLogs, SereneDB, Elasticsearch, OpenSearch, GreptimeDB,
  StarRocks, Doris, DuckDB, Quickwit) and time load, storage and each query.

Who uses it:

| Reader | What they come for |
|---|---|
| LynxDB maintainer at release time | Check the new tag for regressions before announcing it; find the commit range that caused one |
| Contributor working on a hot path | See where a benchmark spends CPU, compare a branch or nightly with the last release, open the exact source line |
| Reviewer of a performance PR | Check the claimed speedup against the statistics and the profile diff |
| Evaluator of LynxDB | See how LynxDB ranks against other databases on a named suite, data size and machine, and how that changed across releases |

Every number on the site names the run it came from: release or commit, machine,
data size, run count. Nothing is shown without a link to the raw output.

## Parts and data sources

nsop is a static-looking site over one results store. Runners write raw output
and profiles; an importer parses them into rows; the site and the search index
read only those rows and files.

| Part | What it does | Reads from | Writes |
|---|---|---|---|
| Micro runner | CI job on every tag and nightly on `main`. Runs each benchmark on its own (`go test -run '^$' -bench '^BenchmarkX$' -benchmem -count 10 -cpuprofile -memprofile`) on a dedicated machine with turbo off | The LynxDB repo at the commit | Raw `go test` text, one CPU and one heap `.pprof` per benchmark, run metadata |
| Systems runner | Runs a suite per system from the lynxbase/ClickBench fork: install, load, one cold run after dropping the page cache, three hot runs, answer check | Suite scripts per system, the dataset | `results.json` per system, logs, LynxDB query profiles (`LYNXDB_BENCH_PROFILE`) and `explain analyze` output |
| External results | Imports published results of other systems for the same suite, scale and machine type | Upstream JSONBench and ClickBench result files | The same rows as our own runs, marked as imported |
| Importer | Parses Go benchmark lines (`name-procs N value unit …`), including `MB/s` from `b.SetBytes` and custom units from `b.ReportMetric` | Runner output | One row per benchmark × run × metric × sample |
| Statistics | benchstat rules: median, 95% confidence interval, Mann-Whitney U test at alpha 0.05, geomean over benchmarks and packages | Rows of two runs | Deltas, p-values, "~" for no significant change |
| Profile service | Builds flame graph, top table, source listing and diff from `.pprof` files | Profiles, source at the run's commit | Rendered views; function → file:line links |
| Release metadata | Tags, release dates, commits between tags, CHANGELOG entries | Git and GitHub, release-please | Releases list, commit ranges for Compare |
| Search index | Indexes benchmarks, profile functions, releases, commits and queries | All of the above | Search results |

Run metadata stored with every run: version or commit, branch, start and end
time, machine name and type, CPU model, GOMAXPROCS, Go version, GOOS/GOARCH,
flags, run count, status (ok, partial, failed, queued).

Why one benchmark per `go test` call: `-cpuprofile` writes one profile per
package run, so a profile per benchmark needs a run per benchmark. The micro run
takes longer as a result (one process start per benchmark at `-count 10`), but
every benchmark gets its own profile.

## Screens

Seven screens. Four belong to micro benchmarks, two to systems benchmarks, and
search opens over any of them.

### Releases (start page)

Shows every release and the nightly runs on `main` among the newest 100 runs of
the store as one list, newest first: version, date, commit, number of micro
benchmarks, geomean change against the previous run, counts of faster and
slower benchmarks, a column per suite of the repositories shown with the score
and place of that commit's suite result, the run status (ok, partial,
failed with its log, queued), and the machine on one line: the machine type,
else the runner's note, else the environment name or ID, with its vCPUs or
cores and memory ("AWS m6i.8xlarge, eu-north-1 · 32 vCPU · 124 GiB"). The
note truncates when the table is narrow; the environment, CPU, platform, disk
and note in full are in the cell's tooltip.

A suite cell shows the score of a result measured at the run's commit in the
run's environment and its place in grey after it ("×1.95 2 of 4"), with a
partial or failed chip when the result is one; "on
m6i.8xlarge" in grey when the commit was measured only in another environment;
"not run" for a release without a result; "–" for other runs; "no suites" for a
repository without suite results. A figure opens the Systems screen at that
version and machine.

Use cases:

- See at a glance whether the newest release is faster or slower than the one before.
- Open a release to read its micro benchmarks.
- Tick any two rows (two releases, a release and a nightly, two nightlies) and press Compare selected releases.
- Spot a failed or partial run and open its log.

A store with several repositories lists the runs of the 20 most recently active
ones by date, each row with its repository under the version. The Repositories
chooser picks which repositories the list shows: chips of the chosen ones, and a
menu of the recently active others (those with a run in the last 30 days unless
that box is cleared) or of those matching the typed text. The choice is the
`repo` parameter of the URL. Compare takes two runs of the same repository.

When the runs were measured in several environments, the list holds them
all: a version measured in two has two adjacent rows, in the order the
environments first appeared, each with its machine in the Machine column and
its geomean, faster and slower counts against the run before it in its own
environment. Every row links the run by its version and environment,
`/r/26.12.2.9@dc4942fac865`.

### Release: micro benchmarks

One run, one version. The title row holds the version picker. The meta block
lists the run: release, commit, date, trigger, runner, Go version, CPU,
GOMAXPROCS, flags, duration, the environment ID (its facts in the tooltip), the
suite results of the commit at every scale ("JSONBench 1000m ×1.83, 2 of 9 on
m6i.8xlarge", or "measured on m6i.8xlarge, another environment"), and a summary
against the previous release (geomean sec/op, B/op, allocs/op; faster,
unchanged, slower). Tabs filter the table: All,
Changed, Faster, Slower, plus Run log.

The table is grouped by package, each group collapsible with its count and
geomean. One row per benchmark and sub-benchmark, in `go test` terms: name with
the `-procs` suffix, N, ns/op, ± (95% CI), MB/s, B/op, allocs/op, custom
metrics, Δ against the previous release, a sparkline of the last six releases,
and links to source, test and profile.

Use cases:

- Scan a new release for regressions before announcing it.
- Filter to one package or a regexp of names.
- Jump to a benchmark's page, or straight to its profile.
- Download raw output, CSV or all profiles.

The previous run, the history, every Δ and the version picker are of the
run's own environment.

### Benchmark: history and CPU profile

One benchmark in one run, reached from a row. Tabs: Overview, CPU profile,
Output and source.

- **Overview:** what it measures (the test file and line, the functions under
  test), the command to run it locally, the median with ±, throughput,
  allocations and custom metrics, a table of its sub-benchmarks (clicking one
  switches the page to it), a chart of sec/op by release with confidence
  intervals and a marker on the commit that caused a step, and a dot chart of
  the 10 samples of base and head.
- **CPU profile:** profile type (cpu, alloc_space, alloc_objects, mutex), view
  (flame graph, top, source, diff against base), a function search that outlines
  the matching frames, zoom on click, and the sample total. The top table lists
  flat, flat%, sum%, cum, cum% with links to file:line. The source view shows
  the hottest function with per-line flat and cum time.
- **Output and source:** the raw `go test` output of the run and the benchmark's
  code, both linked to GitHub at the run's commit.

Use cases: find where a benchmark spends CPU; see whether a change in sec/op is
real (samples, CI); open the hot line on GitHub; reproduce the run locally with
the copied command.

### Compare versions

Any base against any head: release, nightly or commit. When base and head ran
in two environments, such as one version measured on two instance types, the
title names the machine of each, and a one-line note says that no change is
coloured as better or worse. The pickers name each run's machine when the
repository has runs of several environments. Base and Head pickers sit
in the toolbar, with Swap versions. Tabs pick the metric: sec/op, B/op,
allocs/op, B/s, custom metrics. The summary shows geomean change by package as
diverging bars and the five largest slowdowns and speedups.

The table follows benchstat: per benchmark the base value ±, the head value ±,
the change, p and n, and the samples of both runs as dots. By default it shows
only changed benchmarks, with unchanged ones counted per package. Below: the
commits between base and head from the CHANGELOG, linked to GitHub.

In a store with several repositories, a Repository select comes before the
pickers, and the pickers offer the runs of that repository.

Use cases: check a release against the previous one or an older one; check a
nightly against the last release; review a performance PR; find which commits
fall in the range of a regression; copy the benchstat text into a PR or issue.

### Systems: one suite

Tabs pick a suite of the repository; a Repository select comes first when more
than one repository has suite results. Filters: scale (the suite's scales, 1m to
1000m rows for JSONBench), systems, type (the systems' tags: column-oriented,
search, time-series, embedded, language), machine (by its label; a machine
without a cloud type shows its CPU, cores and memory), metric (combined, cold
run, hot run, load time, storage size), and the version of the repository's own
system, with an option to show a second version as its own row.

The server computes every score, place and ratio; the metric reorders the bars
by the scores it sent. Shows a relative bar per system (the same score at 1x,
10x and 100x zoom, so small differences stay visible) with the queries it
completed ("62/67"), failed systems with the reason, a matrix of load time,
storage size, data quality, completed queries and each query with the ratio to
the best system (n/a where a system had no successful attempt), and a table of
runs: version (the date for an
imported result that records none), type, settings, date, source (run by nsop,
with nsop linked to its repository, or imported with its source and licence),
scripts, the result file, the original file of an import, and the log. When a filter leaves no system, or the
scale, machine or version has no result, the screen says so and links to the
suite at its default.

A suite is scored by nsop's own rules unless it names a benchmark whose
published rules it follows. `scoring: clickbench` scores as ClickBench's page
does: hot times only where every hot attempt succeeded, a weighted Combined
score (hot 60%, cold 20%, load 10%, storage 10%), and each metric ranking
only the systems ClickBench ranks by it, the others listed last.
`scoring: jsonbench` scores as JSONBench's page does: ClickBench's rules with
a 3600 s floor for a missing time, any known load time and size ranked, and
Combined divided by the share of the documents loaded.
`scoring: searchbench` ranks as SearchBench does: a missing time is left out of
the scores, results with more completed queries rank first, and there is no
Combined score, so the screen opens on Hot and the Releases page shows the hot
score. The count next to each score explains an order that is not by score
alone.

Use cases: see where LynxDB ranks on a suite; see which queries hold it back;
check the settings and scripts behind any number; follow a LynxDB version to its
release page.

### Query: one query, all systems

One query of a suite, with tabs for its sibling queries, at the scale, machine
and LynxDB version the Systems screen showed (the newest LynxDB result without
a version). Shows the query text in
each system's language (PPL for LynxDB, SQL for ClickHouse, LogsQL, ES|QL and so
on; two side by side, picked by toggles), the cold run and the hot attempts per
system with the best, the ratio to the fastest, the answer check, LynxDB's time
and peak memory on this query by version with the fastest system as a reference
line, and, when the harness wrote them for the result shown, where LynxDB spends
the time by stage, its explain output and its profile as a flame graph and a
top table with the `.pprof` download. The profile shows CPU time when the pprof
holds it; a toggle offers the other sample types the file holds, such as
`alloc_space` and `inuse_space` of a heap profile.

Use cases: see why LynxDB is slow or fast on one query; compare how each system
writes it; track one query across LynxDB releases; open the profile behind a
regression.

### Search (overlay)

Opens over any page with `/`. Described in its own section below.

## Navigation

Releases is the way in to micro benchmarks; Systems is the way in to
whole-database results. The header carries both, plus Compare, Docs and search,
on every page.

Rules that hold on every screen:

- The header sections are Releases, Compare and Systems; Docs opens BENCHMARKS.md on GitHub. The active section is underlined.
- The version picker in a page's title row changes the version and stays on the same page. Base and head are picked only on Compare.
- On a Release page the Δ column always compares with the previous release; any other pair goes through Compare.
- A benchmark name opens its Benchmark page; the row's profile link opens the same page at the CPU profile tab.
- On Compare, a row opens its Benchmark page; profile diff opens the profile against base.
- On Systems, a query label opens its Query page; the LynxDB version in the runs table opens that Release page.
- Search results open the Benchmark page, a function's profile, Compare for a commit's range, or a Query page.

## Search

Search is one field in the header on every page, focused with `/`. It searches
four kinds of things and shows them in groups as you type; each result opens the
screen that answers it.

| Group | Indexed from | Each result shows | Opens |
|---|---|---|---|
| Benchmarks | Benchmark and sub-benchmark names, package paths, test file names | Name, package, current sec/op, change against the previous release | The Benchmark page |
| Functions in CPU profiles | Function names in every profile of the run, with file and line | Function, file:line, how many benchmark profiles contain it, its highest cum% | The CPU profile of the benchmark where it weighs most, with the function search filled in; a function with no samples opens its source on GitHub |
| Releases and commits | Versions, commit hashes, CHANGELOG entries | Hash, message, the release it first shipped in, date | Compare from the release before it to the release with it |
| Systems | Suite names, query names, query text in each system's language, system names | Suite and query, a short form of the query, the own system's ratio to the fastest | The Query page |

How it behaves:

- Results come from the release shown on the current page; on pages with no release, the newest one. `in:` picks another.
- In a store with several repositories, the In select at the right of the scope chips picks one repository or all of them; across repositories the search looks in the latest release of each, and each result names its repository. `repo:filetrace` narrows to repositories whose slug holds the text.
- Plain words match names by prefix and by parts of camel case (`setadd` finds `HashSet128Add`).
- Filters narrow it: `repo:filetrace`, `pkg:tokenfilter`, `func:span`, `is:slower`, `is:faster`, `in:26.12.1.106`, `suite:jsonbench`, and `re:^Hash` for a regular expression.
- Scope chips at the top of the panel limit it to one group and show each group's count.
- Each group shows three results; its "all N" link and Shift+Enter open a full results page.
- Up and down arrows move, Enter opens, Esc closes. The matched part of each name is set bold.

The index is rebuilt after each run is imported. Profile functions are the
largest part of it, so it stores each function once per run with the list of
benchmarks that contain it.

## Required UX features

These are needed for the first version; without them a number on the site cannot
be trusted or acted on.

### Trust in every number

- Every figure names its run: version or commit, machine, run count, date. Systems figures also name the suite, scale and data quality.
- Micro values are medians with a 95% confidence interval. A change counts only at p < 0.05 and shows "~" otherwise.
- Every page links to its raw output: `go test` text, `.pprof` files, `results.json`, run logs.
- Imported results of other systems are marked as imported, with their source.
- Change is shown by sign and number as well as colour: "+7.9%" on red, "−12.4%" on green, "~" in grey.

### Links and state

- Every view has a URL that restores it: version, base and head, tab, filters, metric, selected sub-benchmark, profile view and zoom. Copy link is in every title row.
- The version picker in a title row changes the version and keeps the same page, tab and filters.
- Source, test and function links open GitHub at the run's exact commit and line. A code-search link opens GitHub search for the benchmark name.
- Breadcrumbs on deeper pages: Releases › version › package › benchmark › sub-benchmark.

### Comparison

- Base and head can be any two runs: releases, nightlies or commits. Swap versions flips them.
- Changed-only by default, with the number of hidden unchanged benchmarks per package.
- Copy benchstat text gives the same comparison in benchstat's plain-text format for PRs and issues.
- Profile diff against base on every Benchmark page.

### Profiles

- Flame graph top-down, click to zoom, Reset zoom to return, search outlines matching frames and shows their share.
- Top table and source view next to the flame graph; each function links to its line.
- The local command to reproduce the run, ready to copy, and `go tool pprof -http=:` for the downloaded file.

### Density and look

- White theme only, no dark theme and no theme switch.
- Dense tables: 12 px monospace figures with equal-width digits, so columns line up; 13 px interface text; nothing under 12 px.
- One link look, one button look, one toggle look across all screens. Hover and press states on every control; none when the system asks for reduced motion.
- Wide tables scroll inside their own box; the page never scrolls sideways.

### States

- Runs in progress show as queued or running; failed runs show the reason and the log; partial runs show how many benchmarks finished.
- A system that failed a suite shows the reason in place of its bar.

### Keyboard and export

- `/` focuses search; arrows, Enter and Esc work in its results.
- Downloads: raw output, CSV of any table, all profiles of a run, `results.json` of any system.

## Out of scope and open questions

Out of scope for the first version: a dark theme, accounts and sign-in (the site
is public and read-only), running benchmarks from the site, and editing results
by hand.

Open questions:

- Whether a significant slowdown on a tag should block the release or only post a notice (GitHub check, Slack).
- How to keep the micro machine quiet enough: dedicated host, CPU pinning, turbo off, and a repeat of any run whose noise exceeds a limit.
- Whether to import other systems' published results or rerun them ourselves on the same machine.
- Which machine types to run systems suites on, given sponsored compute.
- How long to keep profiles of nightly runs.
- Whether the name nsop and its domain are free.
