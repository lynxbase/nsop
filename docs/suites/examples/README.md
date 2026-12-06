# Suite examples

These files illustrate [docs/suites.md](../../suites.md). The tests of
`internal/suite` read them: every `result.json` here validates and is in the
encoding nsop stores, each import of an `original.json` gives the
`result.json` next to it, and `suite.json` is what `nsop.yaml` and the query
texts under `bench/` give.

| Path | What it is |
|---|---|
| `nsop.yaml` | The declaration of a repository with one suite, JSONBench, as LynxDB could write it |
| `bench/jsonbench/queries/` | Query texts: LynxDB's and VictoriaLogs' as one file per query, ClickHouse's as one query per line |
| `results/lynxdb-26.12.2.9/` | A result of the repository's own system as `nsop suite run` stores it: `result.json`, `suite.json`, `log.txt` and an explain file |
| `results/clickhouse-25.11/`, `results/victorialogs-1.38/` | Results of two other systems in nsop's format, as a project's own harness for other systems would write them |
| `results/clickbench-clickhouse/` | A ClickBench result as published (`original.json`) and its import (`result.json`) |
| `results/jsonbench-clickhouse/` | A JSONBench result as published in the ClickBench repository, and its import |
| `results/jsonbench-legacy-clickhouse/` | A JSONBench result as published in the first JSONBench repository, and its import |

In a store, each of the `results/` directories is named by its result id
instead, such as `20261205-jsonbench-lynxdb-1000m-fc37cc5e`.

The numbers of the LynxDB, ClickHouse 25.11 and VictoriaLogs results are
those of the web app's fixture (`web/src/lib/systems/fixture.ts`), which the
Systems and Query mockups show. They are illustrations, not measurements.

## Sources and licence of the published files

The three `original.json` files are copied unchanged from these files:

| File | Source |
|---|---|
| `results/clickbench-clickhouse/original.json` | https://github.com/ClickHouse/ClickBench/blob/main/clickhouse/results/20261205/c6a.4xlarge.json |
| `results/jsonbench-clickhouse/original.json` | https://github.com/ClickHouse/ClickBench/blob/main/json/clickhouse/results/20261130/m6i.8xlarge_bluesky_1000m.json |
| `results/jsonbench-legacy-clickhouse/original.json` | https://github.com/ClickHouse/JSONBench/blob/main/clickhouse/results/m6i.8xlarge_bluesky_1000m.json |

The repositories ClickHouse/ClickBench and ClickHouse/JSONBench publish
their content under the
[Creative Commons Attribution-NonCommercial-ShareAlike 4.0 International](https://creativecommons.org/licenses/by-nc-sa/4.0/)
licence (CC BY-NC-SA 4.0). These three files and their conversions, the
`result.json` next to each, are under that licence, not under the licence of
nsop. The conversions change the format of the data and add the fields that
`docs/suites.md` describes; they change no value.
