# Architecture

nsop is one Go binary and one store of plain files, in a directory or a
bucket. The binary runs benchmarks (`nsop run`), imports their output
(`nsop import`), serves the site (`nsop serve`) and copies stores
(`nsop sync`). The site is a JSON API under `/api/v1` and the Svelte app
embedded in the binary. [product.md](product.md) describes what the site
shows; [design/](design/) holds the mockups.

```
a Go repository at a commit
        │  nsop run        go test per benchmark, profiles, source capture
        ▼
   run bundle (a directory)
        │  nsop import     parse output, index profiles, store sources
        ▼
   results store (a directory or a bucket)
        │  nsop serve      statistics, profile views, search
        ▼
   /api/v1 (JSON)  ──►  Svelte app
```

Micro benchmarks and suite results are served from the store: `nsop suite
run` and `nsop suite import` write suite results, and the API scores them
(`/api/v1/suites`). The Systems and Query screens, the suite columns of the
Releases page, the suite results of the Release page and the Systems group of
search draw from those endpoints, and stay hidden while the store has no suite
results.
[suites.md](suites.md) specifies suites.

## Results store

The store is a tree of plain files with no database, in a local directory or
in an S3 bucket under a prefix. Both kinds hold the same files at the same
paths, so a directory copied to a bucket with `aws s3 sync` or `rclone sync`
is a store, and so is a bucket copied back to disk.

```
<data>/
  changes.txt         one line naming the last write; rewritten by every writer
  runs/<id>/
    run.json          what was run, where and how, its environment; commits since the parent release   (runner)
    benchmarks.json   one entry per go test call: output file, profiles, status       (runner)
    log.txt           runner log, one "RFC3339 source message" line per event         (runner)
    raw/NNNN.txt      go test output of one call                                      (runner)
    profiles/NNNN.cpu.pprof, NNNN.mem.pprof                                           (runner)
    results.json      benchmark × metric × sample rows                                (importer)
    functions.json    functions of the run's profiles and captured files, for search  (importer)
    sources.json      source path → blob hash                                         (importer)
  blobs/<aa>/<sha256> source files, shared by all runs
  suites/<result id>/ one suite result: result.json, written last, and the files next to it
```

`internal/model` defines every JSON file. `nsop run` names a run by the UTC
start time and the short commit, `20261205T174702Z-e394d3a`, so its ids sort by
time and a commit can be run again. An imported bundle keeps the id in its
`run.json`, which may be any name of letters, digits, `.`, `_` and `-`.
Everything the importer writes can be rebuilt from what the runner wrote
(`nsop import --reindex`).

A store holds the runs of any number of repositories; each run records its
repository in `run.json` (`repo`: module path, GitHub `owner/name`, and the
origin URL or path it was cloned from). Blobs are shared across repositories.
Suite results under `suites/` are specified in [suites.md](suites.md#store-layout):
each is complete when its `result.json` exists, and its files are written once.

### Locations

Every command that takes a store (`--data`, both arguments of `nsop sync`)
takes a local path or `s3://bucket[/prefix]`. Options that are not secrets
ride in the query: `?endpoint=https://host`, `?region=`, `?path_style=true|false`
and `?profile=`, as in `s3://nsop/data?endpoint=https://minio.lan:9000`.
Credentials come from the standard AWS chain (environment, shared config and
credentials files, SSO, container and instance roles, web identity), and
`AWS_REGION`, `AWS_ENDPOINT_URL_S3` and `AWS_ENDPOINT_URL` work as in the AWS
SDK; the query overrides them. A location never carries a secret, and logs
name the bucket, prefix, endpoint host and region only.

With a custom endpoint, addressing is path-style and the region defaults to
`us-east-1`; on AWS the region must be set. Request checksums are sent only
when an operation requires them, because several S3-compatible services
reject the CRC32 trailers the SDK sends by default. The store uses GET, HEAD,
PUT, DELETE and ListObjectsV2 with a delimiter; objects under 16 MiB go up in
one PUT and larger ones in parts. It needs no versioning, tagging, ACLs,
object lock or conditional writes.

### Complete runs

A run is present when its `run.json` exists. Every writer writes `run.json`
as the last file of a run, and every reader skips a run directory without it,
so a reader never sees a run in part, on disk or in a bucket. An interrupted
sync, or an interrupted import into a bucket, leaves a run without
`run.json`, which stays invisible until the next import or sync of that run
completes it. Stores written before this rule hold `run.json` in every run,
so they read as before.

Blobs are content-addressed and written before the runs that name them. Each
file is written whole: on disk through a temporary name and a rename, in a
bucket by a single PUT or a completed multipart upload.

An import writes blobs first and builds the derived files from the bundle
before it writes the run. Into a directory it writes the run under a dot name
in `runs/` and renames it into place, so a run of the same id stays readable
until then and survives an import that fails or is killed. Into a bucket it
removes the `run.json` of an existing run of the same id first, so that run
disappears at once and is gone if the import fails, then writes the run's
files, deletes the files of the old run that the new one lacks, and writes
`run.json` last. Imports of the same run id within one process wait for each
other, and the last one wins. Two processes that import the same run id into
one bucket at the same time can mix the files of their bundles, which is
harmless when the bundles are the same, as with a retried upload. There is no
lock across processes: it would need conditional writes, which nsop does not
require of a service. A killed import into a directory leaves its dot-named
directory in `runs/`, which readers skip and which can be deleted.

`nsop sync <from> <to>` copies blobs first, then the files of each complete
run, `run.json` last. Blobs and the files the runner wrote are written once,
so a file that `to` has with the same size is skipped. The derived files and
`run.json` are compared by MD5 (an object's ETag when it is one, otherwise
the content) and replaced when they differ. Sync never deletes a file that
`from` lacks. When it must replace a file the runner wrote in a complete run
of `to` (a run imported again in `from`), it removes that run's `run.json`
first and writes it again last. Then it copies every complete suite result
that `to` lacks, `result.json` last; a result that `to` has is skipped whole.
`--run` and `--result` limit the copy to the runs and results named.

### Change detection

`nsop serve` rereads the list of runs when the store changes, at most once
per `--poll` (2 s for a directory, 30 s for a bucket). For a directory the
change token is a listing of `runs/`, a read of each run directory and a
walk of `suites/`. For a
bucket it is the ETag of `changes.txt`, one HEAD request, which every import,
reindex and sync rewrites after it wrote `run.json` or the derived files. A
bucket without `changes.txt`, filled by other tools, falls back to listing
the run directories with a delimiter and the files of `suites/`, one request
per thousand runs or files; that notices new and removed runs and results but
not rewritten derived files.

The server serves the newest 100 complete runs of the store by start time,
across all repositories, and ignores the older ones: it does not list them,
resolve refs to them or search them, and a repository whose runs are all older
is absent. An id that begins with the start time, as the ids of `nsop run` do,
gives that time, so the files of an older run with such an id are never read;
a run with another id is read on every load to learn it. When the token
changed, the server lists the top-level files of the runs from the newest
down, one request per run, until it has 100 complete runs, and reads again
only the runs whose `run.json`, `benchmarks.json` or derived files changed. A
run directory without `run.json` among those is checked again on every poll
until it is complete, because tools that copy files in no particular order,
such as `aws s3 sync`, can rewrite `changes.txt` before the run's `run.json`
arrives. A new run that pushes the oldest one out of the 100 takes its place
at the next load, and the comparisons and search indexes kept for the old run
are dropped.

Objects are fetched lazily: a run's `results.json` when a page or the
summary needs it, profiles and raw outputs when a page asks for them. Parsed
runs stay in memory while the run is unchanged and among the newest 100.
Comparisons of two runs, search indexes and profile trees are kept for the
most recently used only ([server.md](server.md#deploy) gives the numbers).
Over a bucket the server also keeps the small files it read (logs, raw
outputs, profiles, source files) in memory, up to 64 MiB, so a second view of
a page sends no request.

### Bundle

`nsop run` writes a bundle: the run directory as the runner leaves it, with the
captured source files under `sources/<path>` instead of in `blobs/`. `nsop
import <bundle>` copies it into the store, moves the sources into blobs and
writes the derived files. `nsop run --data <store>` does both.

### Source capture

Source shown on the site (benchmark code, profile source view, function
locations) comes from the store, never from the network, so it is always the
code of the run's commit.

The runner builds test binaries with `-trimpath`. Profiles then name files by
import path, which is also the key in `sources.json`:

| Path | Origin | Read from on the runner | Link |
|---|---|---|---|
| `github.com/lynxbase/lynxdb/pkg/vec/hash.go` | the benchmarked module | the checkout | `github.com/lynxbase/lynxdb/blob/<commit>/pkg/vec/hash.go#L10` |
| `github.com/klauspost/compress@v1.20.5/zstd/enc.go` | a dependency | the module cache | `github.com/klauspost/compress/blob/v1.20.5/zstd/enc.go#L10` for GitHub modules, else pkg.go.dev |
| `runtime/proc.go` | the standard library | `GOROOT/src` | `github.com/golang/go/blob/go1.27.0/src/runtime/proc.go#L10` |

The runner captures every file a profile names and every `_test.go` file of a
package with benchmarks.

### Repositories

A repository's **slug** is what the site shows and the `repo` parameter
carries: `owner/name` for a GitHub repository (`lynxbase/lynxdb`), otherwise
the Go module path (`gitlab.com/group/project`), otherwise the last two
elements of the origin URL or path (`/src/acme/pq` is `acme/pq`). Slugs are
compared without regard to case; runs with equal slugs belong to one
repository, which shows the slug of its newest run. Repositories are ordered
by the start of their newest run, the most recently active first.

Everything that relates runs to each other works within one repository and
among the runs the server serves: the previous run, the parent release,
history columns, commit ranges, "first shipped in", `latest`, branch refs, and
the rule that a run's ref falls back to its id. Two repositories can both
have a `0.9.0` and a `main`.

Within a repository, runs that measure relate only to runs of the same
environment, by the ID of `run.json`'s environment. Previous run, parent
release, history, `latest` and branch heads are those of the run's
environment. The suites key machines by `Environment.Machine` (machine type,
else name, else environment ID).

### Runs, refs and "previous"

- A **release** run has a version: the tag without `v` and `-stable`/`-lts`
  (`v26.12.2.9-stable` → `26.12.2.9`, `v0.2.5` → `0.2.5`). A **nightly** is a
  scheduled run on a branch. A **commit** run is anything else.
- A **ref** in a URL or API call resolves to one run of a repository among the
  runs the server serves: a version or tag, a full or short commit hash, a run
  id, or `latest` (the newest release with results), optionally followed by
  `@` and an environment ID or a prefix of 6 or more hex digits of one, which
  resolves the ref among that environment's runs (`SplitAddress` splits at
  the last `@`, and a suffix that names no environment leaves the whole ref
  a branch name). When several runs of an environment match, the newest by
  start time with results wins. Without an environment, a version, tag or
  commit resolves in the environment that measured it first (earliest start
  among the matches with results, else among all), and `latest` and a branch
  to the newest of each environment's. A run's `Address` is its version or
  short commit with `@` and its environment ID, or its id when that would
  name another run; the web app links every run by it, and the server
  redirects a page request for `/r/{ref}...` whose ref lacks the run's
  environment, or abbreviates it, to the same path with the given ref and
  the full ID (302, since `latest` and branches move). A ref that is none of these is a
  branch (`main`): the run with results of the newest commit on it, a nightly
  or commit run before a release; a run that names no branch is on `main`. A
  run's `ref` is unique within its repository; without the `repo` parameter,
  the runs each repository resolves a ref to compete by date, as the lists
  order them: with results first, then the later release date of a release or
  start of another run, then the later start.
- Releases are ordered by release date. The **previous** run of a release is the
  release before it; of a nightly, the nightly of the newest earlier commit on
  the same branch, or its parent release when there is none; of a commit run,
  the newest release among its ancestors (its `parent`), at an earlier commit:
  a release at the run's own commit would measure only noise against it.
- Runs with status `queued`, `running` or `failed` have no results; they are
  listed but are never a previous run or a point in a history.

### Commit ranges

`run.json` stores the commits between the run's commit and its parent release
tag. The commits between two releases are the union of those lists along the
parent chain, so Compare needs no git access. When head does not descend from
base in the stored chain, the range is unknown and only the GitHub compare link
is shown.

A commit's type comes from its subject, by the rules of LynxDB's changelog:
`type!:` is a backward incompatible change, `feat` a new feature, `perf` a
performance improvement, `fix` a bug fix, anything else `other`. Lists show the
first four; `other` commits are counted.

## Statistics

`internal/stats` follows benchstat (`golang.org/x/perf/benchmath`): the center
of a sample is its median, the interval is the 95% confidence interval of the
median, two samples differ when the Mann-Whitney U test gives p < 0.05, and a
summary over benchmarks is the geometric mean of the medians. Units are tidied
as benchstat does (`ns/op` → `sec/op`, `MB/s` → `B/s`) when rows are imported.

A benchmark counts as faster or slower by its `sec/op` delta when that delta is
significant. `ciPct` is the larger distance from the median to an interval
bound, in percent of the median, as benchstat prints after `±`.

## API

[`openapi.yaml`](../openapi.yaml) is the reference of the API: every endpoint,
parameter, field, unit, status and error, with examples. The server serves it at
`/api/v1/openapi.yaml`, and a test of `internal/api` fails when a route, a status
or a field of the server is not in it. [`web/src/lib/api/types.ts`](../web/src/lib/api/types.ts)
holds the same types for the web app and `internal/api/types.go` mirrors them.
This section keeps the rules behind the endpoints.

All responses are JSON unless noted. Errors are `{"error": "..."}`
with a 4xx or 5xx status. `{ref}` is a run ref as above. Benchmarks are named by
the `pkg` and `name` query parameters (`pkg/colstore/tokenfilter`,
`BenchmarkPhrase/phrase`).

Every run-scoped endpoint takes an optional `repo=<slug>`: `/runs/{ref}` and
everything under it, `/compare`, `/compare/benchstat` and `/compare/csv` (one
`repo` for both sides), and `/search`. Without it a ref is looked up in every
repository and the newest matching run wins; with it only that repository is
looked at, and an unknown slug is a 404 (`unknown repository "x/y"`). The
`base` of a profile diff is a run of the head's repository. Compare works
within one repository: a base and a head of different repositories are a 400
with the message `Compare works within one repository`. Every `RunRef` names
its repository's slug in `repo`.

| Method and path | Returns |
|---|---|
| `GET /api/v1/runs[?repo=]` | `RunsResponse`: every repository, most recently active first, and the runs of those in `repo` (a comma-separated list of slugs) or, without it, of the 20 most recently active, newest first |
| `GET /api/v1/runs/{ref}` | `RunDetail`: metadata, summary against previous, benchmark table |
| `GET /api/v1/runs/{ref}/benchmark?pkg=&name=` | `BenchmarkDetail` |
| `GET /api/v1/runs/{ref}/profile?pkg=&name=&type=[&base=]` | `ProfileResponse`: call tree and functions; with `base`, both runs merged |
| `GET /api/v1/runs/{ref}/profile/source?pkg=&name=&type=&func=` | `ProfileSourceResponse`: lines of one function with flat and cum |
| `GET /api/v1/runs/{ref}/source?path=&start=&end=` | `SourceResponse` |
| `GET /api/v1/compare?base=&head=&metric=` | `CompareResponse` |
| `GET /api/v1/search?q=&in=&repo=&scope=&limit=` | `SearchResponse` |
| `GET /api/v1/runs/{ref}/raw[?pkg=&name=][&inline=1]` | `text/plain`: all go test output of the run, as the download `nsop-{ref}-raw.txt`; with `pkg` and `name`, the output of that benchmark's go test call, `nsop-{ref}-{benchmark}-raw.txt`; with `inline=1`, shown in the browser |
| `GET /api/v1/runs/{ref}/log[?inline=1]` | `text/plain`: runner log, as the download `nsop-{ref}-log.txt`; with `inline=1`, shown in the browser |
| `GET /api/v1/runs/{ref}/csv` | `text/csv`: the benchmark table |
| `GET /api/v1/runs/{ref}/profiles.zip` | every profile of the run |
| `GET /api/v1/runs/{ref}/pprof?pkg=&name=&type=` | the `.pprof` file (`type` is `cpu`, `mem` or `mutex`) |
| `GET /api/v1/runs/{ref}/results.json` | the run's `results.json` as stored: every sample of every benchmark; 404 for a run without results |
| `GET /api/v1/runs/{ref}/run.json` | the run's `run.json` as stored, for a failed run too |
| `GET /api/v1/compare/benchstat?base=&head=` | `text/plain`: the comparison in benchstat's format, all units |
| `GET /api/v1/compare/csv?base=&head=&metric=` | `text/csv` |
| `POST /api/v1/runs` | imports a bundle (`application/gzip` tar); needs `Authorization: Bearer $NSOP_UPLOAD_TOKEN`, off when the variable is unset |
| `GET /api/v1/openapi.yaml` | `application/yaml`: the description of this API |
| `GET /api/v1/suites[?repo=]` | `SuitesResponse`: the repositories with suite results, their suites, scales, machines and queries |
| `GET /api/v1/suites/{suite}?repo=&scale=&machine=&systems=&types=&version=&second=` | `SuiteView`: the result that counts of every system at a scale and machine, scored and ranked |
| `GET /api/v1/suites/{suite}/queries/{query}?repo=&scale=&machine=&version=` | `QueryView`: one query across systems and the own system's revisions |
| `GET /api/v1/suites/{suite}/results/{id}/queries/{query}/profile?type=` | `QueryProfile`: the profile view of the pprof file the harness wrote for a query |
| `GET /api/v1/suites/{suite}/results/{id}/{path}` | a file of a stored suite result, such as `result.json` or `files/q2.explain.txt` |
| `POST /api/v1/suites/results` | stores a suite result directory (`application/gzip` tar) as [suites.md](suites.md#run-a-suite) describes; same token and limits |

`results.json` and `run.json` are the store's files as they are, byte for
byte, not a shape of the API: their format is the store layout of
[Results store](#results-store), and `RELEASING.md` versions them with it.

`GET /llms.txt` answers `llms.txt` of the repository root as `text/plain`: the
concepts, the requests that answer common questions, the downloads and the CLI,
for AI agents. The web app's HTML shell points to it.

`type` of a profile view is a sample type: `cpu` reads the CPU profile,
`alloc_space`, `alloc_objects` and `inuse_space` read the heap profile, `mutex`
the mutex profile. `BenchmarkRow.profiles` lists the types a benchmark has.

A profile diff (`base` given) compares cost per benchmark iteration. A
benchmark's profile covers every `-count` repetition of its go test call, so
its iterations are the sum of `b.N` over the benchmark's samples. The server
multiplies every base value by `baseScale` = `iterations` / `baseIterations`,
so both sides stand for the head's number of iterations: a base run with
`-benchtime 30ms` against a head with `100ms`, or a slower base that ran fewer
iterations in the same time, is not shown as more work in the head.
`inuse_space` is the heap live at one moment and is not scaled; neither is a
diff where either count is 0.

Search looks in the repositories of `repo` (a comma-separated list of slugs),
or in those whose slug holds a `repo:` filter of the query (`repo:lynxdb`; the
filter wins over the parameter), or in all. With no `in`, benchmarks and
functions are searched in the newest release of each repository in scope (its
newest run when it has no release with results) and commits along that run's
chain; with `in`, the run it names is the only one searched. Hits of all
repositories are ranked together. `SearchResponse.runs` are the runs searched,
`BenchmarkHit.run` and `FunctionHit.run` the run of a hit, `CommitHit.repo` the
repository of a commit.

The server caches parsed runs, comparisons and profile trees in memory and
rereads the list of runs when the store changes.

## Routes

The web app is a SvelteKit single-page app (static adapter, no server
rendering). Every view state that the product description lists lives in the
URL.

| Route | Screen | Query parameters |
|---|---|---|
| `/` | Releases | `repo` = slugs the reader chose; `q` filter, `show` = all, releases, nightly, failed; `sel` = two addresses |
| `/r/{ref}` | Release | `{ref}` = an address, `26.12.2.9@dc4942fac865`; `repo`; `tab` = all, changed, faster, slower, log; `pkg`; `q` regexp; `cols` hidden columns; `closed` collapsed packages |
| `/r/{ref}/b/{pkg}/{name}` | Benchmark | `repo`; `tab` = overview, profile, output; `metric`; `type`; `view` = flame, top, source, diff; `fn` function search; `zoom` frame path; `src` function of the source view; `base` run the profile diff compares with (default: the previous run) |
| `/compare` | Compare | `repo`, `base` and `head` addresses, `metric`, `show` = all, changed, faster, slower |
| `/systems` | Systems of the first repository with suite results, its first suite | `repo` |
| `/systems/{suite}` | Systems | `repo`; `scale`, `machine` (a machine key), `systems`, `types`, `version`, `second` as for `GET /api/v1/suites/{suite}`; `metric` = combined, cold, hot, load, storage |
| `/systems/{suite}/{query}` | Query | `repo`; `scale`, `machine`, `version` (the own system's, default: its newest result) as for `GET /api/v1/suites/{suite}/queries/{query}`; `lang` = the systems whose query texts show, two at most; `type` = a sample type of `QueryInsight.profileTypes` (default: the first) |
| `/search` | Full search results | `q`, `scope`, `in`, `repo` |

In `/r/{ref}/b/{pkg}/{name}` the package ends and the name starts at the first
path segment that begins with `Benchmark`:
`/r/26.12.2.9@dc4942fac865/b/pkg/colstore/tokenfilter/BenchmarkPhrase/phrase`. Each segment
is percent-encoded. A benchmark of the module's root package `.` has no package
segment: `/r/1.0.4@6ccec965df30/b/BenchmarkCacheGet`.

A link to a run-scoped or suite page carries `repo=<slug>` only when the store holds
more than one repository, so the URLs of a store with one repository have no
`repo`. The Releases page carries `repo=a,b` only when the reader chose
repositories; without it the page shows what `GET /runs` returns by default.

## Code layout

```
openapi.yaml        the API description; openapi.go embeds it for the binary
cmd/nsop            the binary: run, import, serve, sync, version
internal/model      types of the store's JSON files
internal/store      the results store: layout, directory and S3 backends, complete runs, blobs, sync
internal/bench      go test output → model.Results; benchmark functions in test files
internal/stats      medians, intervals, comparisons, geomeans, benchstat text
internal/profile    .pprof → call tree, functions, per-line source, diff, function index
internal/source     source paths → files, snippets and links
internal/release    git metadata for a run: tags, parent release, commits; commit types
internal/suite      suite formats: nsop.yaml, result.json, suite.json; matching, imports, result IDs, slots and scores
internal/suiterun   nsop suite run: checkout, the harness protocol, the result directory
internal/runner     the micro runner
internal/importer   bundle → store: validation, source blobs, derived files, reindex
internal/catalog    runs of the store by repository, ref and order, previous runs, commit ranges, suite results, caches
internal/search     query syntax, matching and ranking
internal/api        HTTP handlers and the Go side of the API types
internal/buildinfo  version, commit and date the linker stamps into the binary
web                 SvelteKit app; web/embed.go embeds web/build
tools               build, release and lint scripts that the mise tasks run
```
