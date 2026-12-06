# Contributing to nsop

[mise](https://mise.jdx.dev/) installs the tools at the versions
[`mise.lock`](mise.lock) records and names every command used day to day.

```sh
curl https://mise.run | sh
mise trust
mise install
mise tasks          # every task with what it does
mise run build      # bin/nsop with the web app
mise run ci         # what continuous integration runs, short of the release builds
```

Branch off `main` as `<type>/<short-description>`. Commit subjects read
`<type>: <subject>`, imperative and lowercase after the prefix, under 72
characters, with one of the types feat, fix, perf, refactor, docs, test and
chore, and a `!` after the type for a breaking change. One logical change per
commit. The subjects are what the changelog and the release notes are made
of; `mise run lint:commits` checks those of a branch.

A change of the API changes [`openapi.yaml`](openapi.yaml) in the same commit;
`mise run test` fails when the server and the file disagree.

[RELEASING.md](RELEASING.md) describes versions and how a release is made.
