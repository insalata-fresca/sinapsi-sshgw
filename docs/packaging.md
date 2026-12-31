# Packaging and platforms

## Platforms

| Target | Archives | Image | Evidence so far |
| --- | --- | --- | --- |
| `linux/amd64` | yes | yes | Tests, archives and image run on this platform |
| `linux/arm64` | yes | yes | Native [CI run](https://github.com/insalata-fresca/sinapsi-sshgw/actions/runs/52938768402) of tests, both programs and the image. Archives not exercised by this run |
| `darwin/arm64` | yes | no | Native [CI run](https://github.com/insalata-fresca/sinapsi-sshgw/actions/runs/52938768402) of tests and both programs. Archives not exercised by this run |

A cross-build shows that the code compiles, not that it works. Do not call a target supported before the [CI workflow](../.github/workflows/ci.yml) has passed on a runner of that platform for the released commit. It runs the build, `go vet`, the tests, `init`, `doctor`, `check` and MCP calls on `ubuntu-latest`, `ubuntu-24.04-arm` and `macos-15`. GitHub [retired `macos-14`](https://github.com/actions/runner-images/issues/13518) on 2 November 2026. The runs in the table are for the v0.6.0 candidate `a852414d`. The [release workflow](#release-workflow) runs the archives themselves on each platform before it publishes anything. Update this table with each release.

The [Rattle core](../cores/rattle/README.md) needs x86-64 Linux. Other platforms use the built-in Go core.

## Build

```sh
VERSION=v1.2.3 sh scripts/build-release.sh                # all targets
VERSION=v1.2.3 sh scripts/build-release.sh darwin/arm64   # only some
```

The script takes the committed files, downloads the locked modules while it builds the pinned Go image and then compiles and packages with no network and `GOPROXY=off`. For each target `dist/` gets one archive of `sinapsi-sshgw` and one of `sshgw-approver`, each with a `.sha256` file, and one `SHA256SUMS` for all of them. It never replaces a file. The same commit, version and targets give the same bytes.

All programs are built with `CGO_ENABLED=0`. The Linux ones are static, and packaging stops if one is not. macOS has no static system library, so these programs load the system's own.

Each archive has the notices for what that target links. The approver's macOS build links two more modules and other libc and SQLite sources than the Linux builds. Packaging collects the notices from exactly the files that the target compiles, adds the license texts they refer to and stops if modules or notices differ from the reviewed list.

To run a pair on its own platform with Python 3 and `ssh-keygen`:

```sh
python3 scripts/smoke_release.py dist/sinapsi-sshgw-v1.2.3-darwin-arm64.tar.gz dist/sshgw-approver-v1.2.3-darwin-arm64.tar.gz
```

It checks the checksums and manifests, creates a profile, runs `check` and `doctor`, makes MCP calls with and without the token, expects refusals and restarts the approver on its ledger. Everything stays on loopback. It opens no SSH session. For that, use the [package demo](package-demo.md) on Linux amd64.

## Image

The [Containerfile](../Containerfile) compiles on the build machine for `TARGETOS` and `TARGETARCH`, so building for another architecture needs no emulation. The image holds only the gateway and its notices, runs as user 65532 and needs no writable root.

```sh
docker build --platform linux/arm64 -t sinapsi-sshgw:arm64 -f Containerfile .
scripts/smoke-image.sh sinapsi-sshgw:arm64 arm64   # on an arm64 machine
```

The smoke runs the image with a read-only root, without capabilities or network, and requires a healthy gateway and a clean stop.

## Release workflow

[`release.yml`](../.github/workflows/release.yml) runs for a `v*` tag or by hand, never for a pull request. By hand on a branch it only builds and checks. On a tag it:

1. builds all archives twice and compares them, then builds the image for both platforms once and stores it
2. runs each archive pair and the stored image on their platforms
3. shows `SHA256SUMS` and the image digest in the run's summary and waits for approval
4. pushes the stored image unchanged, signs SLSA build provenance for the archives and the image, and only then gives the image its version tag

Step 4 rebuilds nothing, so it publishes exactly the hashes from the summary. It never moves a version tag: repeating the failed job is safe, and a new build of a published version is refused. The image digest differs in every build because it includes build times.

It creates no GitHub release. After [approval](release-sync.md#publish-with-human-authorization), attach the files of the run's `release` artifact to one. The artifact expires.

Before the first tag, create the environment `release` in the repository settings and add a required reviewer. **Without that rule step 4 runs at once.** After the first push, check the visibility of the package on GHCR, because a new package can start private.

## Check a download

`SHA256SUMS` from the same place as the archive detects corruption, not a replaced release. The provenance shows which workflow and commit built the file. This needs the [GitHub CLI](https://cli.github.com/) and applies to releases built by the workflow above:

```sh
shasum -a 256 --ignore-missing -c SHA256SUMS
gh attestation verify sinapsi-sshgw-v1.2.3-darwin-arm64.tar.gz --repo insalata-fresca/sinapsi-sshgw \
  --signer-workflow insalata-fresca/sinapsi-sshgw/.github/workflows/release.yml
gh attestation verify oci://ghcr.io/insalata-fresca/sinapsi-sshgw:v1.2.3 --repo insalata-fresca/sinapsi-sshgw
```

The macOS programs have no Apple Developer ID signature and are not notarized. macOS can block a program from an archive that a browser downloaded, because the browser marks it as quarantined. `curl` sets no such mark.

## Homebrew

**Assessment of 31 December 2026: no formula for now.** Nothing available shows that it would increase macOS use, and it adds something to maintain and to trust.

| | `curl`, `SHA256SUMS`, provenance | Own tap | `homebrew/core` |
| --- | --- | --- | --- |
| Possible now | yes, from the first release with a macOS archive | yes | no |
| Install | download, check, unpack | one command | one command |
| Upgrade | repeat by hand | `brew upgrade` | `brew upgrade` |
| Checksum | checked by the user | pinned in the formula | pinned in the formula |
| Extra trust | none | the tap, whose code [runs with the user's rights](https://docs.brew.sh/Taps) | Homebrew |
| Work for each release | none | new version and checksums in a second repository | an update there |

- **`homebrew/core` is out of reach.** Its [policy](https://docs.brew.sh/Package-Acceptance-Policy) normally asks for 90 forks, 90 watchers or 225 stars when the author submits, and for a repository older than 30 days. It also needs a [stable release](https://docs.brew.sh/Acceptable-Formulae). The public repository was created on 20 December 2026, has no fork, watcher or star, and all its releases are prereleases.
- **There is no baseline.** No release so far has a macOS archive. Each Linux archive has 2 to 5 downloads, and that number also counts the maintainer and robots. An effect of a formula could not be told from noise.
- **The gain is small here.** The program is one file without dependencies. Most of the setup is the account, the host key and the client, and a formula shortens none of it. Its real advantage is the upgrade command.

Look at this again when macOS users ask for it, or when the `darwin-arm64` archives have a steady number of downloads over a few releases. The GitHub releases API reports `download_count` for each file. Then start with an own tap that pins the published archives and compare the same count before and after.
