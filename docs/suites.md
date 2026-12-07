# Suites

This document specifies suites: the declaration in `nsop.yaml`, the harness
protocol, the result format, the commands, the API and what the site shows.
The tests read the files in [suites/examples](suites/examples/). While the
store has no suite results, the site shows only the Systems item, whose page
says how to add them.

## What a suite is

A suite is a set of queries over one dataset that several database systems
answer, so that their times can be compared: JSONBench and ClickBench are
suites. nsop stores the result of each system, compares them on the Systems
and Query screens, and shows the project's score next to its releases.

A suite is worth declaring when the repository is itself a system that other
systems compete with, a database or a query engine, and its users ask how it
compares. Micro benchmarks say whether a function got slower; a suite says
whether the whole system is fast next to the others. Most repositories have
no suite, and nothing in nsop needs one: `nsop run` never runs suites, and a
store without suite results shows nothing about them.

Suites belong to a repository. The repository declares them in `nsop.yaml`
and keeps a harness, its own program that loads the dataset and times the
queries. nsop starts the harness, records where it ran, and stores what it
measured. Results of other systems are measured once per version, machine
and scale, often by other people, and come in with `nsop suite import`.

## Terms

| Term | Meaning |
|---|---|
| suite | A dataset and a list of queries over it, declared by a repository: `jsonbench` |
| query | One query of a suite, the same task in every system: `q2` |
| system | A database or engine that answers the queries: `lynxdb`, `clickhouse`. The repository's own system is the one the repository builds; every other is another system |
| system version | The version of a system a result measured: `25.11`. A result of the own system also names its revision |
| revision | The commit of the repository, with its release tag and version when it has them, that a result of the own system measured |
| scale | A size of the dataset: `1000m` is a billion rows |
| environment | Where a measurement ran: machine type, CPU, cores, memory, operating system and architecture, and an optional name. Micro benchmark runs and suite results record it the same way |
| environment ID | 12 hex digits derived from the identifying facts of an environment; two measurements ran in the same environment when their IDs are equal |
| machine | What the Systems screen compares systems on: the machine type of the environment, else its name, else its ID |
| result | One system at one version, in one environment, at one scale of one suite: one `result.json` |
| attempt | One execution of a query. The cold attempt runs first, with caches dropped; the hot attempts follow it |
| measure | A quantity a result reports. Time of each attempt, load time, storage size and loaded rows are built in; a suite declares others, such as peak memory |
| harness | The repository's program that runs a suite for nsop |

## Declare a suite

A repository declares its suites in `nsop.yaml` at its root. The own system
comes first, then each suite with its scales, queries, the other systems
whose texts the repository keeps, and its extra measures:

```yaml
schema: 1

system:
  key: lynxdb
  name: LynxDB
  language: PPL
  tags: [Go, column-oriented, search]

suites:
  - key: jsonbench
    title: JSONBench
    dataset: Bluesky events as JSON
    methodology: https://github.com/ClickHouse/ClickBench/tree/main/json
    dir: bench/jsonbench
    command: [./run.sh]
    timeout: 12h
    default-scale: 1000m
    scales:
      - { key: 1m, rows: 1000000 }
      - { key: 1000m, rows: 1000000000 }
    queries:
      - key: q2
        title: Events and distinct users by collection, creates only
        kind: aggregation query
    systems:
      - key: clickhouse
        name: ClickHouse
        language: SQL
        source: https://github.com/ClickHouse/ClickBench/blob/main/json/clickhouse/queries.sql
    measures:
      - key: memory
        title: Peak memory
        unit: bytes
        better: lower
        scope: query
```

[suites/examples/nsop.yaml](suites/examples/nsop.yaml) is a complete
declaration. It is YAML because people write it by hand, with comments, in
the format their CI and deployment files already use; everything nsop writes
is JSON.

The query texts live in the suite's directory, under `queries/`, one entry
per system named by the system key. A system's entry is either a directory
with one file per query, named by the query key with any extension, or one
file with one query per line in the order of the declared queries, as
ClickBench's `queries.sql` files are:

```
bench/jsonbench/
  run.sh                 the harness
  queries/
    lynxdb/q1.ppl        one file per query
    lynxdb/q2.ppl
    clickhouse.sql       one query per line
```

The own system has a text for every query. Another system lacks the queries
it cannot express: no file in its directory, or an empty line in its file. A
suite whose own texts are one file per line may leave out
`queries`; its queries are then `q1` to `qN`. The texts are part
of the repository, so they change with its commits and the Query screen
shows the texts of the revision it shows.

Check a declaration before the first run:

```
$ nsop suite check
nsop.yaml: suite jsonbench: 4 scales, 5 queries, texts of lynxdb, clickhouse, victorialogs
```

A mistake names the key and what is wrong:

```
$ nsop suite check
nsop.yaml: suites[0].default-scale: "10000m" is not a declared scale
```

## Write the harness

The harness is the repository's own program: nsop does not know how to build,
start, load or query a database. nsop runs the suite's `command` in the
suite's `dir` of a checkout of the revision, with the environment variables
of [the harness protocol](#harness-protocol), and waits for it to exit.

The harness

1. builds or finds the system (`NSOP_CHECKOUT` is the checkout, `NSOP_BINARY`
   a built binary when the operator gave one);
2. loads the dataset of `NSOP_SCALE`, timing the load, and measures the
   storage size and the rows loaded;
3. runs each query of `NSOP_QUERIES`: one cold attempt after dropping the
   caches and restarting the system, then the hot attempts, and checks the
   answer when it can;
4. writes `$NSOP_OUT/result.json`, and any profile or explain output under
   `$NSOP_OUT/files/`;
5. stops what it started and exits 0.

What it writes is a result without the facts nsop knows:

```json
{
  "schema": 1,
  "load": { "seconds": 3920, "rows": 999999258 },
  "storage": { "bytes": 141304768922 },
  "queries": [
    {
      "key": "q2",
      "cold": [9.237],
      "hot": [3.002, 2.904, 3.061],
      "answer": { "rows": 129, "check": "match" },
      "values": { "memory": 6549825126 },
      "files": { "explain": "files/q2.explain.txt" }
    }
  ]
}
```

Loading takes hours at the larger scales, and the harness may be stopped in
the middle of the queries, so it rewrites `result.json` after the load and
after each query (to a temporary name, then renamed). When it is stopped,
nsop records what the last `result.json` holds. Load and query times stay
apart: the load is in `load`, and a query's attempts never include it. A
harness that reuses data loaded earlier leaves `load.seconds` out; the site
then shows no load time for the result and leaves it out of the combined
score.

## Run a suite

`nsop suite run` takes the same repository and ref as `nsop run`, the suite
and the scale:

```
$ nsop suite run --repo https://github.com/lynxbase/lynxdb --ref v26.12.2.9-stable \
    --suite jsonbench --scale 1000m --machine-type m6i.8xlarge --data s3://nsop/data
git clone https://github.com/lynxbase/lynxdb into /tmp/nsop-suite-2544158520/src
git v26.12.2.9-stable is e394d3ab395c9349a2d738b6d3d7fcd45acdf3be; release tag v26.12.2.9-stable; parent release v26.12.1.4-stable, 23 commits since
nsop jsonbench 1000m of lynxbase/lynxdb at v26.12.2.9-stable (e394d3a)
nsop environment 7004ce3f6e02: m6i.8xlarge, Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz, 32 cores, 125 GiB, linux/amd64
nsop run ./run.sh in bench/jsonbench, timeout 12h0m0s
harness building lynxdb
harness loaded 999999258 rows in 3920.0 s
harness q1: cold 1.134, hot 0.316 0.312 0.315, 333 rows, match
...
nsop the harness exited with status 0 after 1h12m41s
nsop result ok: 5 of 5 queries measured, load 3920.0 s, storage 141304424038 bytes
nsop: lynxdb 26.12.2.9 on jsonbench 1000m, m6i.8xlarge, 2026-12-05: ok, 5 queries
nsop: stored 20261205-jsonbench-lynxdb-1000m-fc37cc5e in s3://nsop/data
```

The lines of nsop and the harness go to standard error and to the result's
`log.txt`. The result is stored whatever its status, so a run that stops
halfway keeps what it measured:

```
nsop stopped after 12h0m0s: SIGTERM to the harness, SIGKILL in 1m0s
nsop result partial: 3 of 5 queries measured, load 3920.0 s, storage 141304424038 bytes, stopped after 12h0m0s
nsop: lynxdb 26.12.2.9 on jsonbench 1000m, m6i.8xlarge, 2026-12-05: partial, 5 queries
nsop: stored 20261205-jsonbench-lynxdb-1000m-3e9b1d07 in s3://nsop/data
nsop: suite run: the result is partial: stopped after 12h0m0s
```

The first Ctrl-C (SIGINT) or SIGTERM to nsop stops the harness in the same
way and stores the result with the failure `interrupted`; a second one
stops nsop at once. When the store refuses the result, because its slot
holds one of the same date (see [Which result counts](#which-result-counts))
or the store cannot be written, nsop keeps the result directory and prints
its path, so the run can be imported later.

Before it starts the harness, nsop checks what it records of the run
itself: the repository's slug, the suite and scale, the revision and the
environment. A run whose result could only be invalid stops there, before
anything is measured, and exits 1. The slug is named as for `nsop run`
(see [Repositories](architecture.md#repositories)): `owner/name` when
`--github` gives it or the origin is a GitHub URL, else the Go module path
of the checkout, else the last two elements of the origin's URL or path. A
result needs a slug of two elements at least, so a clone whose origin is a
path of one element, such as `/repo`, is named by `--github`:

```
$ nsop suite run --repo /work --ref feat/lynxdb-nsop-suite --suite clickbench --scale 1m --out ./result
git clone /work into /tmp/nsop-suite-2380385548/src
git feat/lynxdb-nsop-suite is 1aa3d48887efd07b5cb6b33382bd39ab0a30a56b; release tag none; parent release none
nsop clickbench 1m of repo at 1aa3d48
nsop environment 484d9c43af26: 12 cores, 8 GiB, linux/arm64
nsop: suite run: the repository's slug "repo", from the origin /repo, is not one such as lynxbase/lynxdb, which a suite result needs; give --github owner/name
```

The run takes one machine for as long as the harness runs. Run suites on a
machine that runs nothing else, as for micro benchmarks.

A suite figure appears next to a release only when the suite ran in the same
environment as the release's micro benchmark run (see [Matching](#matching)).
Give both commands the same `--machine-type`, and the same `--env-name` if
you use one, and run them on the same kind of machine. `nsop env` prints the
environment of the machine it runs on and its ID, so two machines can be
compared before a run of several hours:

```
$ nsop env --machine-type m6i.8xlarge
environment 7004ce3f6e02
  machine type  m6i.8xlarge
  cpu           Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz
  cores         32
  memory        125 GiB
  os            linux/amd64, Ubuntu 24.04.1 LTS, kernel 6.8.0-1021-aws
```

To run on one machine and store on another, write the result directory with
`--out`, which nsop prints when it is done, and import or upload it, as with
run bundles:

```sh
nsop suite run --repo <path or URL> --ref <ref> --suite jsonbench --scale 1000m --out ./result
nsop suite import --data ./data ./result

tar -czf - -C ./result . | curl --data-binary @- \
  -H "Authorization: Bearer $NSOP_UPLOAD_TOKEN" -H "Content-Type: application/gzip" \
  https://<host>/api/v1/suites/results
```

Uploads use their own endpoint, with the token and the size limit of run
uploads: the archive holds a result directory, at its top level or in one
directory, not a run bundle, and the path says which. The answer is
`201 {"id": "...", "stored": true}`, or `200` with `"stored": false` when the
store holds the same result already; a result whose slot holds another of the
same date is refused with `409`, which `nsop suite import --replace` resolves,
and an invalid one with `400` and its problems.

### Recover an invalid result

When the `result.json` the harness wrote does not validate, as when it
writes a number as a string, nsop stores a `failed` result without
measurements and keeps the harness's file in it as
`files/harness-result.json`. With `--data` and without `--out`, nsop also
keeps the result directory and prints its path:

```
nsop the result is invalid:
nsop queries[1].hot[0]: is a JSON string, want a number
nsop result failed: 0 of 0 queries measured, invalid result.json: queries[1].hot[0]: is a JSON string, want a number; the harness's result.json is kept as files/harness-result.json
nsop: the result directory is /tmp/nsop-result-2927666244; files/harness-result.json holds what the harness measured
nsop: toy 07c99f0 on events 1k, 6ccec965df30, 2026-12-06: failed, 0 queries
nsop: stored 20261206-events-toy-1k-b6c80842 in ./data
```

To make it a valid result without measuring again, fix the harness so the
next run is right. Then, in the kept directory, fix
`files/harness-result.json`, merge it into `result.json`, set the status the
run reached, check the result and import it in place of the failed one. When
the directory is gone, `nsop sync --result <id> <store> <dir>` copies the
stored result to `<dir>/suites/<id>/`:

```sh
cd /tmp/nsop-result-2927666244
jq -s '.[0] * .[1] | .status = "ok" | del(.failure)' result.json files/harness-result.json > result.new
mv result.new result.json
nsop suite check result.json
nsop suite import --data <store> --replace .
```

`*` merges objects field by field, so the harness's measurements join what
nsop recorded. A run that stopped before its last query is `partial`, with
a `failure` that says why, instead of `ok`. `nsop suite check` names
anything still invalid, and `--replace` deletes the failed result.

## Run a suite kept in another repository

The harness and the texts of a suite can live outside the system's
repository: in a fork of the benchmark's own repository, on a branch, next
to the harnesses of the other systems. Run the suite there with a binary of
the system's revision and write the result directory, then import it as a
result of the system's repository at that revision:

```
$ nsop suite run --repo https://github.com/lynxbase/searchbench --ref feat/lynxdb-nsop-suite \
    --suite searchbench --scale 1b --binary ./lynxdb --machine-type c8g.4xlarge --out ./result
$ nsop suite import --data s3://nsop/data --repo lynxbase/lynxdb \
    --commit e394d3ab395c9349a2d738b6d3d7fcd45acdf3be --tag v26.12.2.9-stable ./result
nsop: lynxdb 26.12.2.9 on searchbench 1b, c8g.4xlarge, 2026-12-06: ok, 2 queries
nsop: stored 20261206-searchbench-lynxdb-1b-a6d94c95 in s3://nsop/data
```

`nsop suite run` records what it ran: the fork's slug as `repository`, the
fork's commit, branch and commit date as the revision. The import, given
`--repo` and `--commit`, `--tag` or both for a result whose `repository` is
another one, records it as a result of `--repo` at that revision:

| Field | What the import records |
|---|---|
| `repository` | `--repo` |
| `revision` | `commit` and `tag` as given and the tag's `version`; `branch` and `commitDate` of the newest complete run of the store at that commit, or at that tag without `--commit`, and none without such a run. Nothing of the fork's revision is kept |
| `system.version` | What the harness wrote, else `--system-version`, else the tag's version, else the short commit; the short commit of the fork that nsop writes when the harness writes no version is dropped |
| `source.scripts` | The suite's `dir` in the fork at the commit that ran, `https://github.com/lynxbase/searchbench/tree/<commit>/lynxdb`, unless the result names its scripts; none when the fork's slug is not a GitHub owner/name |
| The rest | As measured. `suite.json` and `log.txt` are kept as they are: the log names the fork, and `texts[].path` are paths in the fork |

Run the system's micro benchmarks at the revision before the import, in the
same environment, so that the import finds the run's branch and commit
date and the result [matches](#matching) the run: `nsop suite list` names
the run in `RUN`, and the release's row shows the suite's figure. The
Systems screen links the result's scripts, and the Query screen the own
system's texts, into the fork at the commit that ran. Without the run, the
site orders the result among the own system's revisions by the date it was
measured instead of the commit date, and the import warns:

```
nsop: warning: ./result: no run of e394d3a in s3://nsop/data: the result is stored without branch and commit date, so the site orders it among the revisions by the date it was measured; import it again with --replace once the store holds the run
```

A harness that writes `system.version` from a build without a version
records `dev`. The import stores what the harness wrote, and warns when it
is not the tag's version, or without a tag has no digit:

```
nsop: warning: ./result: system.version "dev" is not 26.12.2.9, the version of v26.12.2.9-stable; --system-version overrides it
```

## Bring in other systems' results

Results of other systems come in with `nsop suite import`. It takes nsop's own
format, ClickBench's and JSONBench's result files, and needs the repository
whose suite the result joins:

```
$ curl -sO https://raw.githubusercontent.com/ClickHouse/ClickBench/main/json/clickhouse/results/20261130/m6i.8xlarge_bluesky_1000m.json
$ nsop suite import --data ./data --repo lynxbase/lynxdb --format jsonbench \
    --url https://github.com/ClickHouse/ClickBench/blob/main/json/clickhouse/results/20261130/m6i.8xlarge_bluesky_1000m.json \
    m6i.8xlarge_bluesky_1000m.json
nsop: clickhouse 26.12.1.1069 on jsonbench 1000m, m6i.8xlarge, 2026-11-30: ok, 5 queries
nsop: stored 20261130-jsonbench-clickhouse-1000m-c5b9a4ed in ./data
```

The import keeps the file as published (`original.json`) next to its
conversion, so the site can offer the original for download and name its
source and licence. Files of both repositories that have published JSONBench
results are read: the first one, ClickHouse/JSONBench, writes `data_size` and
`index_size` and no load time; the ClickBench repository, where JSONBench
moved in 2026, writes `load_time` and `total_size`. A file with an `error`
field is stored as a failed result, which the Systems screen shows with its
reason.

ClickBench publishes some systems in several setups, each in a directory of
its own, whose files name the same system: `opteryx-parquet` and
`opteryx-skene` both say `"system": "Opteryx"`. Give each a key with
`--system` and a name with `--system-name`, so the site shows them apart:

```
$ nsop suite import --data ./data --repo lynxbase/lynxdb --system opteryx-skene \
    --system-name "Opteryx (Skene)" c6a.4xlarge.json
```

The site shows a system under the name of its newest result, whatever its
status, newest as [Which result counts](#which-result-counts) defines it.

The queries of a published file are a list in the suite's order. The import
names them by the declared queries of the suite, from the `suite.json` of the
repository's newest own result; without one they are `q1` to `qN`, and
`--query-keys` gives other names.

ClickBench and JSONBench publish their results under the Creative Commons
Attribution-NonCommercial-ShareAlike 4.0 licence. A result keeps its source
URL and licence, and the site shows both next to it.

## What the site shows

As long as the store holds no suite result, the site shows nothing about
suites: no columns on the Releases page, no figures on the Release page, no
Systems group in search. The Systems item stays in the header; its page says
"This store has no suite results yet", explains that a project declares its
suites and that they run separately from the micro benchmarks, and links to
this document. The web app does this today. Once results
exist, suite columns, figures and search results appear for the repositories
that have them, and only for those.

### Releases

The Releases page has a column per suite of the repositories it shows,
headed by the suite and its default scale ("JSONBench 1000m"). Each row
shows the result that [matches](#matching) its run at the default scale, and
the cell holds its place, so that every place sits next to the score of its
suite:

| The run and the store | Cell |
|---|---|
| A matching result, ok | `×1.83`, linked to the Systems screen at that version and machine, then `2 of 9` in grey; `hot ×12.17` for a suite scored as SearchBench, which has no combined score |
| A matching result, partial | `×1.83`, `2 of 9` and the chip `partial`, whose title names the failure |
| A matching result, failed | the chip `failed`, whose title names the failure |
| Results of the run's revision exist, in other environments only | `on m6i.8xlarge` in grey, linked to the Systems screen at that version and machine, titled "measured in another environment than this run" |
| No result of the run's revision, release run | `not run` |
| No result of the run's revision, nightly or commit run | `-` |
| The run's repository has no suite results | `no suites`, in the first suite column |

There is no "queued" state: nsop does not schedule suites, so it knows of a
run only once its result is stored.

A suite result of a tag whose micro benchmark run is not in the store has no
row on the Releases page. The Systems screen lists it among the versions, as
text instead of a link to the Release page.

### Release

The meta block of a Release page lists every result that matches the run, at
every scale: "JSONBench 1000m ×1.83, 2 of 9 on m6i.8xlarge" ("SearchBench 1b
hot ×12.17, 7 of 17" for a suite scored as SearchBench), each linked to
the Systems screen. Results of the run's revision in other environments are
listed as "JSONBench 1000m measured on m6i.8xlarge, another environment".
The Benchmark page shows nothing of suites: a micro benchmark and a suite
query measure different things.

### Systems and Query

The Systems screen shows one suite at one scale and one machine: the own
system's results there, one per revision, and the newest result of each other
system there. Failed results are shown with their reason in place of the bar.
Each bar shows the queries its result completed of the kind its score is over
(`62/67`), and the matrix's Queries row those of the kind shown.
The runs table names each result's version, settings, date, scripts and
source, and links to its `result.json`, its original file and its log. An
imported result is marked as imported, with its source and licence.

The Query screen shows one query: the texts of the own system and of the
other systems from the `suite.json` of the own result shown, the attempts and
answer of each result, the own system by revision, and, when the harness
wrote them, the stages, the explain output and the CPU profile of the own
system's newest result.

### Search

The Systems group searches the suites, queries, query texts and system names
of the repositories in scope, and shows the own system's ratio to the fastest
system on the query at the suite's default scale and the machine of the
newest own result. The server answers it in `queries` of `GET /api/v1/search`
(`scope=systems` for this group alone). A query matches when every word is
part of the suite's title, the query's label or title, one of its texts or
the name of a system with results there, ignoring case, and every `re:`
expression matches one of those. As for benchmarks, `re:` is case-sensitive
unless the expression starts with `(?i)`. `suite:<key>` keeps one
suite's queries and leaves out benchmarks, functions and commits; `pkg:`,
`func:` and `is:` leave out suite queries, and `in:` narrows the repositories
to the run's.

## Reference

### nsop.yaml

| Key | Type | Required | Meaning |
|---|---|---|---|
| `schema` | integer | yes | `1` |
| `system.key` | key | yes | The own system's key in results: `lynxdb` |
| `system.name` | string | yes | As the site names it: `LynxDB` |
| `system.language` | string | no | The language of its query texts: `PPL` |
| `system.tags` | list of strings | no | As ClickBench tags systems: language, kind, lineage |
| `suites[].key` | key | yes | `jsonbench`; unique in the file |
| `suites[].title` | string | yes | `JSONBench` |
| `suites[].dataset` | string | no | What the rows are, after their count: `Bluesky events as JSON` |
| `suites[].methodology` | URL | no | Where the suite and its rules are described |
| `suites[].dir` | path | yes | The suite's directory, relative to the repository root, inside it |
| `suites[].command` | list of strings | yes | The harness: program and arguments, run in `dir` without a shell |
| `suites[].timeout` | duration | no | `12h`; nsop stops the harness after it. Default `6h` |
| `suites[].default-scale` | key | no | The scale of the Releases columns and of search. Default the last scale |
| `suites[].scoring` | `clickbench`, `jsonbench` or `searchbench` | no | Score the suite by that benchmark's published rules; see [Derived figures](#derived-figures). Default nsop's own |
| `suites[].settings` | string | no | What the own system's setup changes from its defaults, shown in the runs table |
| `suites[].scales[]` | `{ key, rows }` | yes | Each scale: key and number of rows |
| `suites[].queries[]` | `{ key, title, kind }` | see above | Each query in order; `title` and `kind` (`aggregation query`) are optional |
| `suites[].systems[]` | `{ key, name, language, source }` | no | Other systems whose texts are under `queries/`; `name` and `language` are required, `source` is where their texts are published |
| `suites[].measures[]` | `{ key, title, unit, better, scope }` | no | Measures the harness reports beyond the built-in ones; see [result.json](#resultjson) |

A key is lowercase letters, digits, `.`, `_` and `-`, starting with a letter
or digit. Unknown keys are errors, so a misspelt key is reported, not
ignored.

The file is one YAML document whose top level is a mapping. Every field of
type key, string, URL, path or duration takes the text of its value as
written, quoted or not: `1.10`, `25.11`, `1000m`, `on`, `no` and `12h`
arrive as those characters, never as a number or a boolean, so there is
nothing to quote. Fields of type integer take whole numbers only (`1000000`
or `1e9`). A key written twice in one mapping, a tab in the indentation, a
second document and aliases that expand to more than 10,000 values are
errors. Errors name the field path, as `suites[0].scales[1].rows`, or the
line when the file is not valid YAML.

### Harness protocol

nsop runs `command` in `<checkout>/<dir>` with the environment of nsop plus:

| Variable | Value |
|---|---|
| `NSOP_SUITE` | The suite key: `jsonbench` |
| `NSOP_SCALE` | The scale key: `1000m` |
| `NSOP_SCALE_ROWS` | Its rows: `1000000000` |
| `NSOP_QUERIES` | The query keys to run, comma-separated, in order: `q1,q2,q3,q4,q5` |
| `NSOP_OUT` | An empty directory, absolute, for `result.json` and `files/` |
| `NSOP_CHECKOUT` | The checkout of the revision, absolute |
| `NSOP_COMMIT` | The full commit hash |
| `NSOP_TAG`, `NSOP_VERSION` | The release tag and version, when a release tag points at the commit; else unset |
| `NSOP_BINARY` | The binary given with `--binary`, absolute; else unset |
| `NSOP_TIMEOUT` | Seconds the harness has before nsop stops it |

nsop passes no arguments: the command is run as declared. Standard output
and standard error go to the result's `log.txt`, a line each, with the
source `harness`, and to nsop's standard error. A line longer than 64 KiB
is cut into lines of 64 KiB. The log keeps the first 4 MiB and the last
4 MiB of these lines, timestamps included, with a line saying how many
lines and bytes it left out between them, so that it stays within the
8 MiB that the server keeps of a file in its cache of small files.

| The harness | nsop records |
|---|---|
| exits 0 | the result, `ok`. A declared query missing from `result.json` gets the error `not run`, and the result is `partial` |
| exits 2 | nothing: the harness refused the suite or scale (an unknown scale, a dataset that is not there). nsop prints the last line of standard error and exits 1 |
| exits with another status | the result as `partial` when at least one query was measured, else `failed`; the failure is the harness's `failure` field, else the last line of standard error |
| runs longer than the timeout | nsop sends SIGTERM to its process group, waits one minute for it to write `result.json` and stop what it started, then sends SIGKILL; the result is `partial` or `failed` with the failure `stopped after 12h0m0s` |
| is interrupted (SIGINT or SIGTERM to nsop) | as for the timeout, with the failure `interrupted` |
| writes no `result.json` | a `failed` result |

nsop copies `result.json` and `files/` from `NSOP_OUT`; other files there,
and what `files/` holds besides directories and regular files, such as
symbolic links, are left out, with a line in the log. A query in `result.json` that is not
in `NSOP_QUERIES` makes the result invalid.

nsop stops only what stays in the harness's process group. A process that
leaves it, as one started with `setsid` or as a daemon does, keeps running
after nsop. A second SIGINT or SIGTERM stops nsop before the SIGKILL, so a
harness that ignores SIGTERM keeps running too.

The harness writes these fields of [result.json](#resultjson): `schema`,
`load`, `storage`, `queries`, `values`, `measures` (merged with the
declared ones), `notes`, `failure`, `system.version` (default the revision's
version, else its short commit), `system.settings` (default the suite's
`settings`), and `environment` when the system runs on other machines than
the harness. nsop sets the others: `repository`, `suite`, `scale`, the rest
of `system`, `revision`, `environment` unless the harness wrote it, `date`,
`startedAt`, `finishedAt`, `status`, `source` and `log`. A value the harness
writes for one of these is replaced, with a warning in the log. The result
is then validated as any other. A result that does not validate is stored as
`failed` with the validation error as its failure, and the `result.json`
the harness wrote is kept as `files/harness-result.json` of that result, so
a run of hours is not lost to a typo (see
[Recover an invalid result](#recover-an-invalid-result)).

### result.json

One file per result, in the result's directory. Times are seconds, sizes
bytes, as everywhere in nsop; a time is at most 1,000,000,000 seconds, so
that every ratio of the scores is a finite number. A missing value is an
absent field, never 0.

| Field | Type | Meaning |
|---|---|---|
| `schema` | integer | `1` |
| `repository` | string | Slug of the repository whose suite this is: `lynxbase/lynxdb` |
| `suite` | key | `jsonbench` |
| `scale` | `{ key, rows }` | The scale and the rows of the dataset at it |
| `system.key`, `system.name` | key, string | `clickhouse`, `ClickHouse` |
| `system.version` | string | The version measured; absent when the source does not say |
| `system.tags` | list of strings | `["C++", "column-oriented", "ClickHouse derivative"]` |
| `system.settings` | string | What the setup changes from the system's defaults |
| `system.proprietary`, `system.tuned`, `system.retainsStructure` | boolean | As ClickBench and JSONBench record them; absent when unknown |
| `system.hardware` | string | `cpu` or `gpu`, as ClickBench records it |
| `revision` | object | Only for the own system: `commit` (full hash), `tag`, `version`, `branch`, `commitDate`. At least `commit` or `tag` |
| `environment` | object | See [Environment](#environment) |
| `date` | `YYYY-MM-DD` | The UTC day the measurement finished |
| `startedAt`, `finishedAt` | RFC 3339 | When nsop started and stopped the harness |
| `status` | `ok`, `partial`, `failed` | `ok`: the harness finished, though single queries may have failed. `partial`: it stopped after measuring some queries. `failed`: nothing was measured |
| `failure` | string | One line; required for `partial` and `failed` |
| `source.kind` | `run`, `import` | Written by `nsop suite run` or brought in by `nsop suite import` |
| `source.format` | `nsop`, `clickbench`, `jsonbench` | The format it came in |
| `source.url`, `source.scripts` | URL | Where an imported file was published, and where the scripts that produced it are |
| `source.license` | SPDX identifier | `CC-BY-NC-SA-4.0` |
| `source.original` | path | `original.json`: the imported file as published |
| `source.ignored` | list of strings | Fields of the original that the import does not map |
| `load.seconds` | number | Load time |
| `load.rows` | integer | Rows the system holds after the load |
| `storage.bytes` | integer | All the system stores: data, indexes, logs |
| `storage.dataBytes`, `storage.indexBytes` | integer | The parts, when the source gives them |
| `measures[]` | `{ key, title, unit, better, scope }` | Every measure that `values` hold. `key` is a name in lower camel case, such as `memory`; `unit` is `seconds`, `bytes`, `rows`, `count`, `ratio` or `per-second`; `better` is `lower` or `higher`; `scope` is `result` or `query` |
| `values` | object | Measures of scope `result`, by key: `{ "concurrentQps": 3.873 }` |
| `queries[].key` | key | The query |
| `queries[].cold`, `queries[].hot` | list of numbers or null | Each attempt's time in the order run; `null` is an attempt that failed |
| `queries[].error` | string | Why no attempt succeeded, or why the query was not run; required when no attempt succeeded |
| `queries[].answer` | `{ rows, check }` | Rows of the answer, and `match` or `mismatch` when the harness compared it with the reference answer |
| `queries[].values` | object | Measures of scope `query`: `{ "memory": 6549825126 }` |
| `queries[].stages[]` | `{ label, seconds }` | Where the time of the best hot attempt went, by the system's own account |
| `queries[].files` | `{ profile, explain }` | A CPU profile (pprof) and explain output (text) of the query, paths in the result directory |
| `notes` | string | A remark of the source, such as ClickBench's `comment` |
| `log` | path | `log.txt` |

[suites/examples/results/lynxdb-26.12.2.9/result.json](suites/examples/results/lynxdb-26.12.2.9/result.json)
is a result of the own system and
[clickhouse-25.11](suites/examples/results/clickhouse-25.11/result.json) one
of another system. nsop writes result files as `json.MarshalIndent` with two
spaces and a final newline; the examples are in that encoding.

### suite.json

`nsop suite run` writes the suite as declared at the revision next to the own
system's result: the keys of `nsop.yaml` for that suite (`key`, `title`,
`dataset`, `methodology`, `dir`, `command`, `defaultScale`, `scoring` when
declared, `scales`, `system`, `systems`, `queries`, `measures`) and `texts`, every query text
read from `queries/`:

| Field of `texts[]` | Meaning |
|---|---|
| `system`, `query` | Whose text of which query |
| `path` | The file in the repository: `bench/jsonbench/queries/lynxdb/q2.ppl` |
| `line` | The line, for a file of one query per line |
| `text` | The text, trimmed |

The site takes a suite's titles, queries and texts from the `suite.json` of
the own result it shows, and the suite's catalogue and its `scoring` from
the newest own result by commit date that has a `suite.json`, at any scale and
machine. A `suite.json` without `scoring` is scored by nsop's own rules.
[suites/examples/results/lynxdb-26.12.2.9/suite.json](suites/examples/results/lynxdb-26.12.2.9/suite.json)
is what the example declaration gives.

### Import of ClickBench results

A ClickBench result is `<system>/results/<YYYYMMDD>/<machine>.json` in
github.com/ClickHouse/ClickBench, one machine, one dataset of 99,997,497
rows, each query run three times.

| ClickBench field | result.json |
|---|---|
| `system` | `system.name`, unless `--system-name` gives it; `system.key` is the name lowercased, with other characters than letters and digits replaced by `-`, unless `--system` gives it |
| `version` (rare) | `system.version`, else `--system-version` |
| `date` | `date` |
| `machine` | `environment.machineType` |
| `cluster_size` | `environment.nodes` |
| `proprietary`, `tuned` (`yes`, `no`) | `system.proprietary`, `system.tuned` |
| `hardware` | `system.hardware` |
| `tags` | `system.tags` |
| `load_time` | `load.seconds` |
| `data_size` | `storage.bytes` |
| `concurrent_qps` | `values.concurrentQps` (per-second, higher is better) |
| `concurrent_error_ratio` | `values.concurrentErrorRatio` (ratio, lower is better) |
| `startup_time` | `values.startupSeconds` (seconds, lower is better) |
| `comment` | `notes` |
| `result[i]` | `queries[i]`: the first time is `cold`, the others `hot`; `null` stays `null`, and a query without a time gets an error |
| `error` | `status` `failed`, `failure` |
| any other field | `source.ignored` |
| (none) | `scale` `100m` with 99,997,497 rows; `source` with the format, `--url`, the scripts directory above `results/` and the licence |

[suites/examples/results/clickbench-clickhouse](suites/examples/results/clickbench-clickhouse/)
holds a published file and its conversion.

### Import of JSONBench results

A JSONBench result is `json/<system>/results/<YYYYMMDD>/<machine>_bluesky_<N>m.json`
in github.com/ClickHouse/ClickBench, or `<system>/results/<machine>_bluesky_<N>m.json`
in github.com/ClickHouse/JSONBench, where it was published until 2026.

| JSONBench field | result.json |
|---|---|
| `system`, `version`, `date`, `tags`, `proprietary` | as for ClickBench |
| `retains_structure` (`yes`, `no`) | `system.retainsStructure` |
| `os` | `environment.osVersion`; `environment.os` is `linux` when it names a Linux distribution |
| `machine` | `environment.machineType`; in the first repository it also names the disk, `m6i.8xlarge, 10000gib gp3`, which goes to `environment.disk` |
| `dataset_size` | `scale`: 1,000,000,000 rows is `1000m` |
| `num_loaded_documents` | `load.rows` |
| `load_time` | `load.seconds` |
| `total_size` | `storage.bytes` |
| `data_size`, `index_size` (first repository) | `storage.dataBytes`, `storage.indexBytes` |
| `result[i]` | `queries[i]`, as for ClickBench |
| `error` | `status` `failed`, `failure` |

[jsonbench-clickhouse](suites/examples/results/jsonbench-clickhouse/) and
[jsonbench-legacy-clickhouse](suites/examples/results/jsonbench-legacy-clickhouse/)
hold a file of each repository and its conversion.

### Environment

| Field | Identifies | Recorded from |
|---|---|---|
| `name` | yes | `--env-name`; empty unless given |
| `machineType` | yes | `--machine-type` |
| `cpu` | yes | `/proc/cpuinfo` model name on Linux, `machdep.cpu.brand_string` on macOS |
| `cores` | yes | logical CPUs the process may use (`runtime.NumCPU`) |
| `memoryBytes` | yes, in whole GiB | `MemTotal` on Linux, `hw.memsize` on macOS |
| `os`, `arch` | yes | Go's names: `linux`, `amd64` |
| `nodes` | yes, 0 as 1 | machines of a cluster; set by imports and by a harness that measures a cluster |
| `osVersion` | no | `PRETTY_NAME` of `/etc/os-release`, `sw_vers` on macOS |
| `kernel` | no | `uname -r` |
| `disk` | no | imports; `--disk` |
| `note` | no | `--runner-note` |

The ID is the first 12 hex digits of the SHA-256 of the identifying facts in
a fixed text form, with text lowercased and runs of white space made one
space, and memory rounded to the nearest GiB, because the memory a kernel
reports moves by a few MiB between kernel versions. A fact that is not
recorded takes part as empty: an environment that records its CPU and one
that does not are different environments, because nothing says they are the
same. `Environment.ID` in `internal/model` is the definition; the example
environment's ID, `7004ce3f6e02`, is fixed by a test, since IDs appear in
URLs and logs.

The name is for the operator: two hosts of one model that differ in what the
facts do not show, such as turbo or a noisy neighbour, are told apart by
giving each a name. It cannot make different hardware the same environment.

Micro benchmark runs record the same facts in the `environment` object of
`run.json`, and the API returns it, with its ID, as `run.environment`.
`nsop run` takes `--env-name` and `--disk` as `nsop suite run` does. Runs
stored before `run.json` had `environment` have it derived from `machine`
(`type`, `cpu`, `cores`, `memoryBytes`) and `go` (`goos`, `goarch`), with no
name, OS version, kernel or disk (`Run.Env` in `internal/model`). Its ID is
the ID a new run on the same machine without a name gets, so old runs match
suite results measured on the same machine, and no store needs a reindex.
Runs given `--env-name` are in another environment than the runs before
them.

### Machine

The Systems screen compares systems by machine, not by environment: results
of other systems record the machine type and little else, as ClickBench
compares them. The machine of an environment is its machine type, with
`-x<nodes>` for a cluster (`c6a.4xlarge-x3`); without a machine type, its
name; without either, its ID. The key stays in URLs. The label the screen
shows is the key, except for a machine keyed by its ID, which is shown as its
CPU, cores and memory from the environment ("Apple M4 Pro, 12 cores, 24 GiB").
The machine's description, "32 cores, 125 GiB, gp3 1.5 TB", holds the cores,
memory and disk that every result on that machine records alike; a fact on
which two results differ, or that one lacks, is left out, and without a
shared fact there is no description. Each result's own hardware, with its
note and disk, is in the title of its row in the ranking and of its column in
the detailed comparison.

### Matching

`MatchRun` in `internal/suite` decides whether a result belongs next to a
micro benchmark run. It does when all of these hold, checked in this order:

1. The result is of the own system: it has a `revision`.
2. The result's `repository` equals the slug of the run's repository
   (`catalog.Slug`), compared without regard to case.
3. They measured the same revision: the result's commit equals the run's.
   A result with a tag and no commit, which an operator imports by hand,
   matches a run with that tag, or with that version when the tag is written
   as one (`26.12.2.9` for `v26.12.2.9-stable`).
4. They ran in the same environment: equal environment IDs.

The first check that fails names the case: `NotOwn`, `OtherRepository`,
`OtherRevision`, `OtherEnvironment`. Several results can match one run; for
each suite and scale the site uses the one the store picks for its slot
(see [Which result counts](#which-result-counts)). The tests of
`internal/suite` check a table of these cases, among them a result of the
right commit on another machine and a result recorded with only a machine
type, as imports are.

### Derived figures

The server computes these figures (`internal/suite/score.go`); the
formulas reproduce the mockups' figures (LynxDB 26.12.2.9 on JSONBench
1000m: ×1.83, 2 of 9), with a penalty for missing times taken from
ClickBench's. A suite's `scoring` key replaces them with the published rules
of a benchmark: `clickbench`, as ClickBench's page (`index.html`) computes its
summary, `jsonbench`, as JSONBench's page (`json/index.html`) does, or
`searchbench`, as SearchBench's site ranks engines.

nsop's own rules, without `scoring`:

| Figure | Formula |
|---|---|
| Hot time of a query | The smallest successful hot attempt |
| Cold time of a query | The smallest successful cold attempt |
| Time ratio | `(t + 0.01) / (best + 0.01)` in seconds, `best` the smallest time of that query among the results compared; 10 ms keeps a few milliseconds from making a large ratio |
| Missing time | A query with no successful attempt of a kind, or absent from the result, counts as `2 × max(300 s, the largest time of that kind among the result's queries)`, and its cell reads n/a, with the time it counts as in the score in its tooltip. A penalty never sets the best value of a row unless every result has one; a row where every result has one stays a term of the scores, unlike on ClickBench's page |
| Completed queries | The suite's queries with a time of each kind, shown as `62/67` |
| Load ratio | Time ratio of `load.seconds`; left out when absent |
| Storage ratio | `bytes / best`, `best` the smallest non-zero size compared; left out when absent |
| Cold score, hot score | Geometric mean of the cold or hot ratios over the suite's queries |
| Combined score | Geometric mean of the load ratio, the storage ratio and the hot ratios of every query, each one term |
| Order | The smaller score first |
| Place | 1 plus the number of compared results strictly before in the order of the combined score |
| Data quality | `load.rows / scale.rows`, in percent |

`scoring: searchbench` changes these:

| Figure | Formula |
|---|---|
| Missing time | Has no time and no ratio, is no term of any score and never sets a best value; its cell reads n/a |
| Cold score, hot score | Over the queries with a time; none without one |
| Combined score | None: the API gives none, and the Systems screen has no Combined metric and opens on Hot |
| Order | More completed queries first (cold ones for the cold score, hot ones for the hot score), then the smaller score, a result without one last; load time and storage size by the smaller ratio |
| Place, the figure on the Releases and Release pages | By the hot score in that order |

`scoring: clickbench` changes these:

| Figure | Formula |
|---|---|
| Hot time of a query | The smallest hot attempt when every hot attempt succeeded, else none; a cell missing for that reason says so in its tooltip |
| Cold time of a query | The first cold attempt |
| Ranked by | Each metric ranks only some results, as ClickBench's `metricExcludes` does: cold run not those tagged `in-memory` or `no-cold`; load time those with at least 5 s that are not tagged `stateless` or `in-memory`; storage size those with at least 10⁹ bytes; combined not those tagged `in-memory`; hot run every result. A result a metric does not rank has no score in it, no ratio in its cells and sets no best value; ClickBench's page hides it, nsop lists it last |
| Best value of a hot row | The smallest successful hot attempt of any ranked result, even of one whose hot time is missing |
| Missing time | Counts as `2 × max(300 s, the largest time of that kind among the result's queries)`; a row no ranked result has a value in is no term of any score, and its missing cells have no penalty |
| Load ratio, storage ratio | `value / best`, `best` the smallest of the results the metric ranks; no 10 ms term |
| Cold score, hot score | Geometric mean of the time ratios over the rows with a best value |
| Combined score | `exp(0.6 ln hot + 0.2 ln cold + 0.1 ln load + 0.1 ln storage)`, hot and cold being the scores and load and storage the ratios against best values taken only over the results combined ranks, so its hot term can differ from the hot score when an `in-memory` result is compared. Without a cold run (`no-cold`) the cold share goes to hot; without a load or storage ratio that term is left out and the sum is divided by 1 minus the shares left out. None when the result has no hot score, or no cold score though it is ranked by cold run (ClickBench's page would show 0) |
| Order, place | As nsop's, by the combined score, a result without one last |

The size metric of ClickBench's page also ranks the sizes of the dataset's
files (`hits.parquet` and the like) against the systems'; nsop does not hold
them, so its storage ratios differ from the page's when such a file is
smaller than every system compared. With every system at c8g.4xlarge
compared, a system is smaller than every file today.

`scoring: jsonbench` is ClickBench's rules with the constants of JSONBench's
page, whose code is ClickBench's:

| Figure | Formula |
|---|---|
| Ranked by | As `clickbench`, but load time every result with a load time above 0 that is not tagged `stateless` or `in-memory`, and storage size every result with a size above 0 |
| Missing time | Counts as `2 × max(3600 s, the largest time of that kind among the result's queries)`: some systems take hours for a query at 1000m |
| Combined score | As `clickbench`, then divided by the share of the documents loaded, `load.rows / scale.rows`, when that is known and below 1: ×1.25 for 800 million of 1000 million. `nsop suite import --format jsonbench` stores `num_loaded_documents` as `load.rows` and `dataset_size` as `scale.rows`, the quantities the page divides |

As on ClickBench's page, JSONBench's size metric ranks the sizes of the
dataset's files (`data.json.gz` and the like) that nsop does not hold; the
smallest system is smaller than every file at every scale today. The page
hides systems that flatten the documents until they are picked; nsop shows
every system.

The results compared are, at one suite, scale and machine, one own result
and the newest `ok` or `partial` result of each other system, filtered by the
System and Type filters of the Systems screen. "2 of 9" counts them. A second
own row ("and show ... as a second row") is ratioed against the same best
values and sets none, under the same rules; its load time or storage size is
left out when no compared result has one. Failed results are not compared. With only the three
example results, LynxDB 26.12.2.9 scores ×1.80 and is 2 of 3.

The server computes every figure; the web app only formats them, colours the
cells by ratio and draws the bars. The Releases page, the Release page,
search and the Systems screen then show the same number for the same
comparison by construction, and one Go implementation carries the tests. The
filters that change the baseline (systems, types, the own version and the
second row) are parameters of the request; the metric only reorders, so the
response carries all five scores and the completed queries of each kind.

The score on the Releases page is the combined score of the matching result
at the suite's default scale, the hot score under `scoring: searchbench`,
compared with every other system on its machine; its place is among them, in
the order of the Systems screen.

### Which result counts

A slot is what one result stands for: the repository, suite, scale, system
and environment ID, with the revision's commit (or tag) for the own system
and the system version for another. When a slot holds several results, the
site uses the newest `ok` or `partial` one. A `failed` result counts only
when the slot holds no `ok` or `partial` one, and the site then shows it as
failed with its reason; scores never include it. Newest is the latest
`date`, then the latest `finishedAt`, then the greatest ID. The other
results stay in the store and in `nsop suite list`. `Pick` in
`internal/suite` is the rule, and its tests check these cases.

On the Systems screen, each other system shows the result that counts among
all its results at the scale and machine, whatever its version, by the same
rule. A result of another system that records no version, as most ClickBench
files do, shows its date as its version.

`nsop suite import` refuses a result whose slot already holds one of the
same date, and says so; with `--replace` it stores the new result and then
deletes the old one. That is how a wrong import is corrected, and the only
way nsop deletes a result.

A directory whose `result.json` is stored already has the same ID, and the
import skips it: `stored already; skipped`. With `--replace` the import
compares its other files with the stored ones, and when one differs, as a
`suite.json` that gained `scoring` does, it writes the result again under
the same ID: every file, `result.json` last, files the directory no longer
holds removed, and `changes.txt` rewritten, so a running server rereads the
result at its next poll without a restart. It prints which files differed:

```
nsop: replaced 20261207-searchbench-lynxdb-1b-89bafdb7 in s3://nsop/data; suite.json differed
```

Uploads to the server never rewrite a stored result.

The server stores uploads one at a time, so two uploads of one slot and
date at once give one result and a `409`. Two writers of one store, such as
`nsop suite import` and a server, do not wait for each other: both can
store a result of one slot and date, of which the site uses the newer by
the rule above, and when both store the same result at once, one of them
fails with "result exists".

### Store layout

Results live in `suites/` at the root of the store, next to `runs/` and
`blobs/`, one directory per result:

```
<data>/
  changes.txt
  runs/<id>/...
  blobs/...
  suites/<result id>/
    result.json     the result; written last
    suite.json      the suite as declared at the revision    (own results)
    log.txt         nsop's and the harness's log              (nsop suite run)
    original.json   the file as published                     (imports of ClickBench and JSONBench)
    files/...       what the harness wrote: profiles, explain output;
                    harness-result.json, the harness's result.json that did not validate
```

A result ID is `<date>-<suite>-<system>-<scale>-<hash>`, the date without
dashes and the hash the first 8 hex digits of the SHA-256 of `result.json` as
stored: `20261205-jsonbench-lynxdb-1000m-fc37cc5e`. IDs sort by date, and an
import of the same file twice gives the same ID, which nsop then skips.
Results of the own system and of other systems share the directory; the
`revision` field tells them apart. Each result directory is complete in
itself, so a result is listed, copied, uploaded and deleted as one
directory.

The rules of runs apply:

| Rule | For results |
|---|---|
| Complete results | A result is present when its `result.json` exists. Writers write it last; readers skip a directory without it |
| Writing to a directory | Under a dot name in `suites/`, then renamed into place, replacing an incomplete result of that ID |
| Writing to a bucket | The files of an incomplete result of that ID deleted, then every other file, then `result.json`, each whole (one PUT or a completed multipart upload) |
| Write once | A result is replaced only by `--replace`: a result of the same slot and date and another ID is stored and the old one deleted, its `result.json` first; a result of the same ID whose other files differ is written again in place, on a bucket its `result.json` deleted first and written last |
| `changes.txt` | Rewritten after every result written or deleted, so a server over a bucket notices it with one HEAD request |
| Change detection | On disk, the token covers every complete result and the version of its files; a store without results has the token it had before suites. A bucket without `changes.txt` is listed, one request per thousand files of `suites/`. The server rereads a result when the version of any of its files changed |
| `nsop sync` | Copies, after the blobs and runs, every complete result that the target lacks or has without `result.json`, `result.json` last. Files are compared by size, and `suite.json` also by content; of a result the target has complete, the files that differ are copied with its `result.json` removed first and written again last, so a result rewritten by `--replace` reaches the target. A rewritten `log.txt` or file of `files/` of the same size is not noticed. `--result <id>`, repeated, limits the copy, as `--run` limits runs; with only `--result`, no run or blob is copied. Sync deletes no file the source lacks |
| `nsop import --reindex` | Leaves `suites/` alone: nothing in it is derived |
| Uploads | `POST /api/v1/suites/results` takes a gzip tar of a result directory, up to 1 GiB, with the bearer token of run uploads |

The server reads every `result.json` and the `suite.json` of own results when
the store changes (a few kilobytes each) and keeps them in memory; it reads
logs, originals and files when a page asks for them, through the cache of
small files that runs use. A file that is a symbolic link out of the store
is answered as missing, with a line in the server's log.

### Commands

| Command | What it does |
|---|---|
| `nsop suite run` | Runs one suite at one scale for one revision and stores the result |
| `nsop suite import` | Stores result directories and result files of nsop, ClickBench and JSONBench |
| `nsop suite list` | Lists the results of a store |
| `nsop suite check` | Validates `nsop.yaml` and its texts, or result files, without a store |
| `nsop env` | Prints the environment of this machine and its ID |

`nsop suite run` flags:

| Flag | Meaning | Default |
|---|---|---|
| `--repo`, `--ref` | As for `nsop run` | required |
| `--suite`, `--scale` | Suite and scale keys of `nsop.yaml` | required |
| `--data`, `--out` | Store to import into, result directory to write; at least one. Without `--out` the directory is temporary, and kept when the store refuses the result or the harness's `result.json` is invalid | |
| `--queries` | Comma-separated query keys to run; only with `--out` and without `--data`, so the store holds whole suites | all |
| `--binary` | A built binary of the revision, passed as `NSOP_BINARY` | none |
| `--timeout` | Overrides the suite's `timeout` | the suite's, else 6h |
| `--replace` | Store the result although its slot holds one of the same date, and delete that one; rewrite a stored result of the same ID whose other files differ | off |
| `--machine-type`, `--env-name`, `--runner-note`, `--disk` | Environment facts nsop cannot read | none |
| `--release-tag`, `--github`, `--branch`, `--workdir` | As for `nsop run` | as for `nsop run` |

It exits 0 when the result is `ok`, 1 when it is `partial` or `failed` or
nothing was stored. The checkout and the harness's `NSOP_OUT` are in
`--workdir`, which the next run reuses, or in a temporary directory that
nsop removes.

`nsop suite import [flags] <file or directory>...` flags:

| Flag | Meaning | Default |
|---|---|---|
| `--data` | The store | required |
| `--format` | `nsop`, `clickbench` or `jsonbench` | `nsop` for a directory; a file is recognized by its fields: `schema` is nsop's; `dataset_size`, `num_loaded_documents` or `retains_structure` JSONBench's; `system` with `result` or `error` ClickBench's |
| `--repo` | Repository slug the results join | the `repository` of nsop results; required for the others |
| `--suite`, `--system`, `--system-version` | Override what the file says or implies | from the file |
| `--system-name` | The name the site shows the system under; the original keeps the file's | from the file |
| `--scale` | Overrides the scale: a key such as `1000m`, which is 1,000,000,000 rows, or `key=rows` | from the file |
| `--query-keys` | Names of the file's queries, in order | the declared queries, else `q1` to `qN` |
| `--url`, `--license` | Where the file was published and its licence | none, `CC-BY-NC-SA-4.0` for ClickBench and JSONBench |
| `--commit`, `--tag` | Make the result one of the own system at that revision: a full commit hash, a release tag. `system.version` is then the tag's version, else the short commit, unless the file or `--system-version` gives one. With `--repo`, a result of another repository's own system gets this revision alone (see [Run a suite kept in another repository](#run-a-suite-kept-in-another-repository)) | none |
| `--env-from-run <ref>` | Record the environment of the newest complete run of the store with that id, tag or version as the result's | none |
| `--replace` | Store the result although its slot holds one of the same date, and delete that one; rewrite a stored result of the same ID whose other files differ | off |

A directory is a result directory as `nsop suite run --out` writes it: it
holds `result.json` and may hold `suite.json`, `log.txt`, `original.json`
and `files/`, and every file the result names must be in it. A file of nsop's
format is stored as it is; a ClickBench or JSONBench file is converted and
stored with the original next to it. The flags that override apply to every
format. `nsop suite import` prints a line per result and exits 1 when one was
not imported:

```
$ nsop suite import --data ./data ./result
nsop: lynxdb 26.12.2.9 on jsonbench 1000m, m6i.8xlarge, 2026-12-05: ok, 5 queries
nsop: stored 20261205-jsonbench-lynxdb-1000m-fc37cc5e in ./data
$ nsop suite import --data ./data ./result
nsop: lynxdb 26.12.2.9 on jsonbench 1000m, m6i.8xlarge, 2026-12-05: ok, 5 queries
nsop: 20261205-jsonbench-lynxdb-1000m-fc37cc5e is stored already in ./data; skipped
```
`--commit`, `--tag`
and `--env-from-run` are how an operator says by hand what a result belongs
to; matching still requires all of repository, revision and environment.
When the store holds runs but none of the result's repository, `nsop suite
import` and `nsop suite run --data` print a warning that names the slugs of
the store's runs:

```
nsop: warning: the store holds runs of lynxbase/lynxdb but none of lynxbase/lynx; its results match no run
```

`nsop suite list --data <store> [--repo <slug>] [--suite <key>] [--json]`:

```
$ nsop suite list --data ./data
REPOSITORY       SUITE       SCALE  SYSTEM        VERSION       MACHINE      DATE        STATUS  ID                                              RUN
lynxbase/lynxdb  clickbench  100m   clickhouse                  c6a.4xlarge  2026-12-05  ok      20261205-clickbench-clickhouse-100m-e0503fbb    -
lynxbase/lynxdb  jsonbench   1000m  lynxdb        26.12.2.9     m6i.8xlarge  2026-12-05  ok      20261205-jsonbench-lynxdb-1000m-fc37cc5e        -
lynxbase/lynxdb  jsonbench   1000m  clickhouse    26.12.1.1069  m6i.8xlarge  2026-11-30  ok      20261130-jsonbench-clickhouse-1000m-c5b9a4ed    -
lynxbase/lynxdb  jsonbench   1000m  clickhouse    25.11         m6i.8xlarge  2026-11-30  ok      20261130-jsonbench-clickhouse-1000m-cedca967    -
lynxbase/lynxdb  jsonbench   1000m  victorialogs  1.38          m6i.8xlarge  2026-11-02  ok      20261102-jsonbench-victorialogs-1000m-e64fd9ad  -
```

`RUN` is the newest complete run of the store that the result matches (see
[Matching](#matching)), `-` when there is none; `--json` prints it as
`run`.

`nsop suite check [--repo <dir>] [<result.json>...]` validates the
declaration of the repository at `--repo` (default the current directory)
with its texts, or the result files given, prints every problem with its
field path, and exits 1 when there is one:

```
$ nsop suite check results/*/result.json
results/clickhouse-25.11/result.json: clickhouse 25.11 on jsonbench 1000m, m6i.8xlarge: ok, 5 queries
results/lynxdb-26.12.2.9/result.json: lynxdb 26.12.2.9 on jsonbench 1000m, m6i.8xlarge: ok, 5 queries
```

 `nsop env [--machine-type] [--env-name] [--runner-note] [--disk] [--json]`
prints the environment as `nsop run` and `nsop suite run` would record it.

### API

Additions to [`web/src/lib/api/types.ts`](../web/src/lib/api/types.ts), on top
of the `repo` slugs and `repo=` parameters that
[architecture.md](architecture.md#repositories) describes and the
`EnvironmentInfo` of runs. [openapi.yaml](../openapi.yaml) describes every
field; the server computes every figure, and the filters are request
parameters:

```ts
// GET /api/v1/suites[?repo=<slug>,<slug>]

export interface SuitesResponse {
	/** Repositories with suite results, most recently measured first; empty when the store holds none. */
	repositories: SuiteRepository[];
}

export interface SuiteRepository {
	repo: string;
	/** The own system; null when the store holds only other systems' results of the repository. */
	system: SystemInfo | null;
	/** By key. */
	suites: SuiteInfo[];
}

export interface SuiteInfo {
	key: string;
	title: string;
	dataset: string | null;
	methodology: string | null;
	/** The declared default scale when it has results, else the scale of the newest result. */
	defaultScale: string;
	/** The rules the suite is scored by; nsop when the suite.json declares none. */
	scoring: 'nsop' | 'clickbench' | 'jsonbench' | 'searchbench';
	/** Scales and machines with at least one result, scales in declared order, machines by key. */
	scales: ScaleInfo[];
	machines: MachineInfo[];
	queries: QueryInfo[];
}

export interface ScaleInfo {
	key: string;
	rows: number;
}

export interface MachineInfo {
	/** "m6i.8xlarge"; what the machine parameter carries. */
	key: string;
	/** What to show: the key, or for a machine without a type or name, whose key is an ID, "Apple M4 Pro, 12 cores, 24 GiB". */
	label: string;
	/** "32 cores, 125 GiB, gp3 1.5 TB": what all results on the machine share; null when they share none. */
	spec: string | null;
}

export interface QueryInfo {
	key: string;
	/** "Q2" */
	label: string;
	title: string | null;
	kind: string | null;
}

export interface SystemInfo {
	key: string;
	name: string;
	tags: string[];
	/** The language of its query texts: "PPL", "SQL"; null when the suite keeps no texts of it. */
	language: string | null;
	own: boolean;
}

/** The revision of an own result. */
export interface RevisionRef {
	commit: string | null;
	shortCommit: string | null;
	tag: string | null;
	version: string | null;
	/** What the version and second parameters carry: the version, else the short commit, else the tag. */
	ref: string;
	/** The newest run of the repository at this revision in the result's environment, else in any environment. */
	run: RunRef | null;
	/** Whether that run is in the result's environment, so the figure is shown next to it. */
	matched: boolean;
}

export type SuiteStatus = 'ok' | 'partial' | 'failed';

export interface SuiteResult {
	/** "20261205-jsonbench-lynxdb-1000m-fc37cc5e" */
	id: string;
	system: string;
	/** The version measured; for another system's result that records none, its date. */
	version: string;
	revision: RevisionRef | null;
	environment: EnvironmentInfo;
	date: string;
	status: SuiteStatus;
	failure: string | null;
	settings: string | null;
	source: {
		kind: 'run' | 'import';
		format: 'nsop' | 'clickbench' | 'jsonbench';
		url: string | null;
		/** The recorded source.scripts, else for a result nsop ran the suite's directory at its commit on GitHub. */
		scripts: string | null;
		license: string | null;
	};
	/** Paths of the result's files, starting with /api/v1. */
	files: { result: string; original: string | null; log: string | null };
}

/** A value and its ratio to the best value of its row. */
export interface Cell {
	value: number;
	/** Null for a value clickbench or jsonbench scoring does not rank. */
	ratio: number | null;
	best: boolean;
	/** The value is the penalty of a missing time. */
	penalty: boolean;
	/** clickbench, jsonbench: the hot time is missing because one hot attempt failed while another succeeded. */
	attemptFailed: boolean;
}

// GET /api/v1/suites/{suite}?repo=&scale=&machine=&systems=&types=&version=&second=
// scale and machine default to the suite's default scale and the machine of the newest own result there;
// systems and types are comma-separated keys and tags (empty: all); version and second are revision refs.

export interface SuiteView {
	repo: string;
	suite: SuiteInfo;
	scale: ScaleInfo;
	machine: MachineInfo;
	/** Every system with a result at the scale and machine, before the filters, own system first, then by name. */
	systems: SystemInfo[];
	/** Revisions of the own system with a result at the scale and machine, newest first. */
	versions: RevisionRef[];
	/** The ref of the own row; null without an own result here. */
	version: string | null;
	second: string | null;
	/** ok and partial results after the filters, in the order of place. */
	ranked: RankedResult[];
	/** failed results after the filters. */
	failed: SuiteResult[];
}

export interface RankedResult {
	result: SuiteResult;
	/** The own row picked with second. */
	second: boolean;
	load: Cell | null;
	storage: Cell | null;
	/** load.rows against scale.rows; null without load.rows. */
	quality: { rows: number; pct: number } | null;
	/** By query key; null for a missing time that is no term of the score (searchbench, clickbench, jsonbench). */
	cold: Record<string, Cell | null>;
	hot: Record<string, Cell | null>;
	/** Queries with a time of each kind, of the suite's queries. */
	completed: { cold: number; hot: number; of: number };
	/** Null where the suite's rules give none; combined always under searchbench. */
	scores: {
		combined: number | null;
		cold: number | null;
		hot: number | null;
		load: number | null;
		storage: number | null;
	};
	/** By the combined score; under searchbench by the hot score after the completed hot queries. 0 for the second row. */
	place: number;
}

// GET /api/v1/suites/{suite}/queries/{query}?repo=&scale=&machine=&version=

export interface QueryView {
	repo: string;
	suite: SuiteInfo;
	query: QueryInfo;
	scale: ScaleInfo;
	machine: MachineInfo;
	/** The systems the other fields name by key: those of SuiteView.systems, then those with results elsewhere that only a text names. */
	systems: SystemInfo[];
	/** From the suite.json of the own result shown, own system first. */
	texts: QueryText[];
	/** ok and partial results with the query, fastest best hot attempt first. */
	rows: QueryRow[];
	/** Own results at the scale and machine, one per revision, oldest first. */
	history: SuiteHistoryPoint[];
	/** Measures of scope query that the history can show, such as peak memory. */
	measures: { key: string; title: string; unit: string; better: 'lower' | 'higher' }[];
	fastestHot: { system: string; value: number } | null;
	fastestCold: { system: string; value: number } | null;
	insight: QueryInsight | null;
}

export interface QueryText {
	system: string;
	language: string | null;
	text: string;
	/** The own text's file on GitHub where the suite's files are, as the scripts link says, or the system's declared source; null when neither is known. */
	source: string | null;
}

export interface QueryRow {
	result: SuiteResult;
	cold: (number | null)[];
	hot: (number | null)[];
	/** Best hot attempt; null when none succeeded. */
	best: number | null;
	/** best against the fastest result's. */
	ratio: number | null;
	error: string | null;
	answer: { rows: number | null; check: 'match' | 'mismatch' | null };
}

export interface SuiteHistoryPoint {
	revision: RevisionRef;
	hot: number | null;
	cold: number | null;
	values: Record<string, number>;
}

export interface QueryInsight {
	result: string;
	stages: { label: string; seconds: number }[];
	/** Path of the explain text, starting with /api/v1; null without one. */
	explain: string | null;
	/** Path of the profile view of the query, starting with /api/v1; null without a profile. */
	profile: string | null;
	/** The sample types of the pprof file, the type values of profile; cpu, the default, first when there. Empty without a profile. */
	profileTypes: ProfileType[];
	/** Path of the pprof file, starting with /api/v1; null without one. */
	pprof: string | null;
}

// GET /api/v1/suites/{suite}/results/{id}/queries/{query}/profile?type=
// The view QueryInsight.profile names, as GET /api/v1/runs/{ref}/profile gives it for a benchmark.

export interface QueryProfile {
	result: string;
	suite: string;
	query: string;
	type: ProfileType;
	/** "nanoseconds", "bytes" or "count". */
	unit: string;
	total: number;
	durationNs: number | null;
	sampleHz: number | null;
	/** The profile's path in the result directory. */
	file: string;
	/** Path of the pprof file, starting with /api/v1. */
	downloadUrl: string;
	functions: ProfileFunction[];
	root: FlameNode;
}

// GET /api/v1/suites/{suite}/results/{id}/{path}: a file of a result directory, such as result.json,
// original.json, log.txt or files/q2.explain.txt.
// POST /api/v1/suites/results: imports a gzip tar of a result directory, as POST /api/v1/runs does a bundle.

// Additions to existing responses. A store without suite results answers
// without them, as before.

// GET /api/v1/runs

export interface RunsResponse {
	// ...existing fields...
	/** One column per suite of the repositories shown; absent when none has suite results. */
	suites?: SuiteColumn[];
}

export interface SuiteColumn {
	repo: string;
	suite: string;
	title: string;
	/** The default scale: "1000m". */
	scale: string;
}

export interface RunSummary {
	// ...existing fields...
	/** One per column of the run's repository, in order; absent for a repository without suite results. */
	suites?: SuiteFigure[];
}

// GET /api/v1/runs/{ref}: suites is a field of the answer itself, next to run and summary, not of RunMeta.

export interface RunDetail {
	// ...existing fields...
	/** Every suite and scale with results of the run's revision, matched or not; absent without any. */
	suites?: SuiteFigure[];
}

export interface SuiteFigure {
	suite: string;
	/** The suite's title: "JSONBench". */
	title: string;
	scale: string;
	state: 'ok' | 'partial' | 'failed' | 'other-environment' | 'not-run';
	/** The score that places results: hot under searchbench scoring, which has no combined score. */
	metric: 'combined' | 'hot';
	/** That score, place and results compared of an ok or partial result; null otherwise, and the score where the rules give none. */
	score: number | null;
	place: number | null;
	of: number | null;
	/** The result shown and its machine; null for not-run. */
	result: string | null;
	machine: MachineInfo | null;
	failure: string | null;
}

export interface SearchResponse {
	// ...existing fields...
	/** queries is absent when no repository in scope has suite results. */
	counts: { benchmarks: number; functions: number; commits: number; queries?: number };
	/** Suite queries at their suite's default scale and machine; absent like counts.queries. */
	queries?: QueryHit[];
}

export interface QueryHit {
	repo: string;
	suite: string;
	query: string;
	/** "JSONBench Q2" */
	title: string;
	/** The own system's text on one line, shortened. */
	text: string;
	/** "aggregation query · 1000m · m6i.8xlarge" */
	detail: string;
	/** The own system's best hot attempt against the fastest system's; null without an own result. */
	ratio: number | null;
	/** Ranges in title. */
	matches: MatchRange[];
}
```

The routes keep their paths. The Systems screen's `lynxdb` parameter becomes
`version`, since nsop knows no system by name. Suite requests and the Systems
and Query pages always take `repo`; without it, the most recently measured
repository with the suite answers. Requests and links carry it when the store
holds more than one repository, as for every other request and page.

### What the screens show and where it comes from

| On the screen | Source |
|---|---|
| Suite title, dataset, methodology link | `suite.json`: `title`, `dataset`, `methodology`, as `nsop.yaml` declares them |
| Query label | Derived: the query's key in upper case |
| Query title, kind and texts | `suite.json` `queries[]` and `texts`, by system |
| System name | `result.json` `system.name` of the system's newest result |
| Type filter | `system.tags` of the systems shown, as ClickBench's filter does |
| Query language and its source link | `system.language`, and `systems[].language` and `systems[].source` of `nsop.yaml`; for the own system, the text's file in the repository and at the revision that `source.scripts` names, else in the repository of the runs on GitHub at the revision. Without either, no link |
| Machine and its spec | The environment's machine; `MachineInfo.spec` from the `cores`, `memoryBytes` and `disk` that all results on the machine state alike. Each result's own hardware and `note` are in the title of its row and its column |
| Scale label | Derived from `rows`: "1 billion" |
| Settings | `system.settings`; empty shows "as in" and the suite's title |
| Scripts | `source.scripts`; for a result nsop ran, the suite's `dir` from `suite.json` at the revision's commit, else its tag, on GitHub, when a run names the repository's GitHub name |
| Result, original and log links | `files.result`, `files.original`, `files.log` |
| Status chip and its reason | `status` and `failure`; a `partial` result keeps its score and gets a chip |
| Source column | `source.kind`, `source.url`, `source.license` |
| Load time, storage size, data quality | `load.seconds`, `storage.bytes`, `load.rows` |
| Cold and hot times | `cold`, `hot`; the hot attempts are a list of any length |
| Answer | `answer.rows`, `answer.check` |
| Peak memory and other measures | `values`, by the measures the suite declares |
| Stage bar | `stages[].label`, `seconds` against the best hot attempt |
| Explain text | `files.explain` |
| Profile | `files.profile`, through the profile view `QueryProfile` |
| Scores and places | Computed by the server from the results, see [Derived figures](#derived-figures) |
| Suite cell of the Releases page | `SuiteFigure` |
| Search hit | `QueryHit` |

Two parts of the Query screen depend on what a harness writes: the stage
bar, the explain text and the CPU profile are hidden for a result without
them. The server reads a query's pprof file with `internal/profile`, as it
does a benchmark's, and serves its call tree and functions at
`QueryInsight.profile`; functions link to their source when the store has a
run of the result's commit.

### Versioning and compatibility

`nsop.yaml`, `result.json` and `suite.json` carry `schema`, now 1. nsop reads
every schema up to its own and refuses a higher one with "upgrade nsop".
Results are never rewritten, so a schema, once written to a store, is read by
every later nsop. A new optional field, measure, unit or import format keeps
the schema; removing or renaming a field or changing its meaning raises it,
and is a breaking change in the terms of [RELEASING.md](../RELEASING.md).

| Contract | Breaking |
|---|---|
| Store layout | `suites/` and the files of a result directory join the store layout contract |
| Formats | A result file, `suite.json` or `nsop.yaml` that an earlier release accepted is refused or read differently |
| Harness protocol | A variable is removed or renamed, or an exit status changes meaning; it is part of the command line contract |
| Command line | As for every command |
| API | As for every endpoint; the additions above are not breaking |

`nsop suite import` and `nsop suite check` refuse fields the format does not
have, so that a misspelt field fails at once. The server ignores unknown
fields when it reads the store, and leaves out a result it cannot read or
whose times are not times in seconds, with a line in its log.

## Open questions

1. Micro benchmarks and suites in one environment. The rule that a figure
   appears next to a release only in the same environment means that, if
   micro benchmarks keep running on one machine type and suites on another,
   every release row shows "on m6i.8xlarge" instead of a score.
   Recommendation: run both on the same dedicated machine type with the same
   `--machine-type`, one after the other, and keep the rule.
2. The licence of ClickBench and JSONBench results. They are under CC
   BY-NC-SA 4.0: showing them requires attribution and the same licence for
   adaptations, and excludes commercial use. The examples in
   `docs/suites/examples` are under that licence, which their README states.
   Recommendation: before a public site shows imported results, confirm with
   ClickHouse that a project's benchmark page counts as non-commercial use,
   or measure the other systems with the project's own harness, whose results
   carry no such licence.
