# Releasing

## Versions

nsop follows [semantic versioning](https://semver.org/). A release is tagged
`vMAJOR.MINOR.PATCH`, the first one `v0.1.0`, and a release candidate
`vMAJOR.MINOR.PATCH-rc.N`, such as `v0.2.0-rc.1`. This is the version of nsop
itself. It has nothing to do with the versions of the repositories nsop
benchmarks, such as LynxDB's `26.12.2.9`.

| Release | May change |
|---|---|
| patch, `0.1.1` | fixes only; never the store layout, the bundle format, the API or the command line |
| minor, `0.2.0` | before 1.0, anything, a breaking change included; from 1.0 on, additions only |
| major, `1.0.0` | anything; from 1.0 on, the only release that may break |

A breaking change is one that makes something written or called for an
earlier release stop working, or work differently:

| Contract | Breaking |
|---|---|
| Store layout | a store an earlier release wrote can no longer be served as it was without a step such as `nsop import --reindex`; a file under `runs/<id>/`, `blobs/` or `suites/<id>/` is renamed, moved or read differently |
| Bundle format | `nsop import` or `POST /api/v1/runs` refuses or reads differently a bundle that `nsop run` of an earlier release wrote |
| API under `/api/v1` | an endpoint, a query parameter or a field is removed or renamed, a field changes type or meaning, or a response that was 200 becomes an error |
| Command line | a command or flag is removed or renamed, a default changes what is measured or stored, or `NSOP_UPLOAD_TOKEN` changes meaning |

New endpoints, new optional parameters, new fields and new flags are not
breaking. `GET /api/v1/runs/{ref}/results.json` and `/run.json` serve the
store's files as they are, so their format is part of the store layout, not of
the API. A commit with a breaking change marks its type with `!`
(`feat!: store profiles by content hash`), and the release notes list it
first, under Backward Incompatible Change.

The tags are the only record of a version. A build of any other commit
reports what `git describe` says about it: `0.1.0-3-gabc1234` is three commits
after `v0.1.0`, and a build before the first tag reports its short commit.
`mise run version` prints what the current tree builds as, and
`nsop version` what a binary was built as.

The tags are also valid Go module versions, but
`go install github.com/lynxbase/nsop/cmd/nsop@v0.1.0` builds a binary without
the web app, which is not committed. Use the release archives or the image.

## Cutting a release

1. Check that `main` passed CI, and read what the release will say:

   ```sh
   git switch main && git pull
   mise run changelog
   ```

2. Choose the version by the rules above, then tag the commit and push the tag:

   ```sh
   git tag -a v0.1.0 -m "nsop 0.1.0"
   git push origin v0.1.0
   ```

The `Release` workflow then

1. refuses a tag that is not `vMAJOR.MINOR.PATCH` or `vMAJOR.MINOR.PATCH-rc.N`,
   and a tag whose commit is not on `main`;
2. runs every check of continuous integration on that commit, with the
   binaries and archives built as that version, and smoke tests the archive
   and the image;
3. waits for approval of the `release` environment;
4. checks the archives against `SHA256SUMS` and attests them, pushes the
   container image `ghcr.io/lynxbase/nsop` for amd64 and arm64 and attests it,
   and publishes the GitHub release with the changelog section of the version
   as its notes;
5. uploads the files of every published release to the
   [download site](#the-download-site);
6. opens a pull request that regenerates `CHANGELOG.md`. Merge it.

A release carries these files, the ones the checks unpacked and ran:

```
nsop-<version>-linux-amd64.tar.gz
nsop-<version>-linux-arm64.tar.gz
nsop-<version>-darwin-amd64.tar.gz
nsop-<version>-darwin-arm64.tar.gz
install.sh
SHA256SUMS
```

Each archive holds `nsop`, `README.md` and `LICENSE` in a directory of the
archive's name. The binaries are built with `CGO_ENABLED=0` and `-trimpath`,
with the web app embedded, and stamped with the version, the commit and the
commit's time. The same commit gives the same archives: `mise run dist` and
`mise run package` twice write the same `SHA256SUMS`. An archive's
provenance can be checked with
`gh attestation verify nsop-0.1.0-linux-amd64.tar.gz --repo lynxbase/nsop`.

The image is tagged with the version, and also with `latest` when the release
is the newest one. It runs `nsop serve --data /data` as user 65532 and keeps
the store in the volume `/data`.

A candidate is published as a GitHub pre-release with its files, and its
image is tagged with its version alone. It opens no section of the changelog:
its commits belong to the release that follows.

## The download site

The Cloudflare R2 bucket `nsop-releases` holds what
`curl -fsSL https://nsop.lynxdb.org/install.sh | sh` reads:

```
install.sh                the installer of the newest release
latest                    the version of the newest release, such as 0.1.0
dist/v0.1.0/              the files of a release, as on its GitHub release
dist/v0.2.0-rc.1/         a candidate, which latest never names
```

The installer ([`packaging/install.sh`](packaging/install.sh)) reads `latest`
unless a version is given, takes `dist/v<version>/SHA256SUMS` and the archive
of the machine, `nsop-<version>-<os>-<arch>.tar.gz`, and installs the binary
only when the archive matches its checksum. A fix to the installer reaches
`https://nsop.lynxdb.org/install.sh` with the next release.

A Cloudflare Worker ([`packaging/site-worker`](packaging/site-worker)) answers
`/install.sh`, `/latest` and `/dist/*` of `nsop.lynxdb.org` from the bucket.
Its routes name those paths alone, so the rest of the host name is free for a
server. After a change to it, deploy it from its directory with
`npx wrangler@4 deploy`, signed in to the Cloudflare account of the zone.

The release workflow builds the site from the published GitHub releases and
uploads it with rclone: the files under `dist/` first, which are never
replaced, then `install.sh` and `latest`. Nothing is deleted. The `Download
site` workflow does the same when started by hand, for when a release could
not upload or the bucket has to be restored. The `release` environment admits
tags alone, so start it from one: `gh workflow run site.yml --ref v0.1.0`.
`mise run test:install` builds such a site on the disk from stand-ins for nsop
and runs the installer against it, on this machine and in a Debian and an
Alpine container.

## The changelog

[`CHANGELOG.md`](CHANGELOG.md) is generated by git-cliff from the commit
subjects, as [`cliff.toml`](cliff.toml) describes, and is not edited by hand.
It has a section per release and, above them, an Unreleased section with the
commits after the newest release. The release workflow regenerates it after
each release and proposes the result, so the file on `main` is behind by the
commits since that release; `mise run changelog` shows them. A release's
notes are its section, followed by a link to every change since the release
before.

## When a release stops halfway

Run the failed jobs again from the workflow run: a draft release is filled
and published, and a public one is left as it is and uploaded to the download
site again.

A pushed tag cannot be moved or deleted, and a published release cannot be
changed. A bad release, or a tag the workflow refused, is followed by the
next patch version.

## Setting the repository up

Once, before the first tag, an administrator runs
`tools/release/github-setup.sh`, which applies these settings and is safe to
run again:

- workflows may open pull requests, for the changelog and the Tools workflow;
- immutable releases and private vulnerability reports;
- the `release` environment, with whoever runs the script as its reviewer,
  open to the tags `v*` alone, since the workflow runs on the pushed tag;
- rules: `main` can be neither rewritten nor deleted, and the tags `v*` can
  be neither moved nor deleted.

The first of these needs the organization to allow it. An owner sets it in
the organization's settings, under Actions, General, Workflow permissions:
"Allow GitHub Actions to create and approve pull requests". The script stops
with the link to the setting when it is off.

The image is pushed and the attestations are signed with the token of the
workflow run. The download site needs three repository secrets: `R2_ENDPOINT`,
the S3 endpoint of the Cloudflare account
(`https://<account id>.r2.cloudflarestorage.com`), and `R2_ACCESS_KEY_ID` and
`R2_SECRET_ACCESS_KEY`, an R2 API token that may read and write the objects of
`nsop-releases`. Without them a release is published and warns that the site
was left as it is. The first release creates the package
`ghcr.io/lynxbase/nsop`, and GitHub creates a new package as private: make it
public in the package's settings, under Change visibility, so that the image
can be pulled without signing in. Attestations need a public repository, or
GitHub Enterprise Cloud for a private one.

## Tools

`mise.toml` names the tools and `mise.lock` records the exact version and
checksum of each. The `Tools` workflow runs weekly, moves the lockfile to the
newest versions `mise.toml` allows, and opens a pull request. Dependabot does
the same for the GitHub Actions, the Go modules, the npm packages of the web
app and the container images.
