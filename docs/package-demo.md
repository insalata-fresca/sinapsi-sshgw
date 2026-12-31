# Build and test the release archives

For a first look without building archives, use the [sandbox](sandbox.md).

The build makes archives for Linux amd64, Linux arm64 and macOS arm64. The demo below runs the Linux amd64 pair. See [packaging](packaging.md) for the other platforms, the image and the checks for a download.

Use a clean checkout, Git with `archive --add-virtual-file`, Python 3, Docker and `sha256sum` on a Linux amd64 machine. Run from the repository root. The build sends committed files to Docker, downloads pinned Go modules in the Containerfile source stage and packages offline. Start with an empty `dist/`. An existing archive or checksum list stops installation into it.

```sh
export VERSION=dev
sh scripts/build-release.sh
docker pull docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867
docker pull docker.io/library/nats@sha256:c991221cdddd53a24893cd18a90faf7a42396108496aed076bb982a349e76484
sh scripts/demo.sh
```

The gateway and Approver are separate so a [read-only installation](read-only.md) needs only the gateway. The gateway keeps its four rule files and configuration examples. The [optional Approver](web-approver.md) includes a dependency index in `THIRD_PARTY_NOTICES` and original files in `licenses/`. Packaging compares the linked modules with the reviewed inventory and module sums. It includes SQLite's public-domain dedication, libc third-party notices, the inline notices of the libc and SQLite sources for that platform, and the additional indirect pins marked in the index.

To test already built archives, skip the build and put both archives and their matching `.sha256` files in `dist/`. Set `VERSION` to the build version and check out the matching commit. Use only trusted archives. A checksum distributed with an archive can detect corruption but cannot establish its origin.

```sh
cd dist
sha256sum -c "sinapsi-sshgw-$VERSION-linux-amd64.tar.gz.sha256"
sha256sum -c "sshgw-approver-$VERSION-linux-amd64.tar.gz.sha256"
```

Extract each archive in a fresh directory. Inside each top-level folder run `sha256sum -c SHA256SUMS`. Each executable's `version` command reports its commit.

## What the demo verifies

The first disposable container unpacks the gateway and runs the [read-only smoke](read-only.md#verify-an-archive-without-a-real-server). Expect Linux from `uname -s`, a file read and a refused write. The second container builds on the pinned OpenSSH image with a JetStream broker and test driver. It unpacks the same gateway and the companion Approver, checks both manifests and versions, and compares the embedded rules digest with the four extracted tables.

Both containers run with networking disabled except for loopback. No ports are published. Keys, credentials, the ledger and broker data exist only in disposable containers. The driver plays the trusted identity peer inside that namespace. Never use the fixture account or identity headers for a real deployment. Chat connectors remain disabled.

The driver submits two ordered appends through MCP. It signs in through the HTML form, checks the displayed commands and posts the decision with its session cookie, origin, digest and CSRF token. Approval leaves the target unchanged. The second step is blocked until the first completes. Each separate execution must exit zero, append exactly one line and have matching JetStream intent and completion records around dispatch. After each step the Approver restarts and a fresh login must show the durable result. After a gateway restart the previous proposal must be unknown. Look for `PASS: pinned OpenSSH` and `PASS: TestPackagedBatch`.

Docker removes the containers on exit. No host SSH server or persistent data volume is needed. Docker build images may remain cached. To undo a build, discard only its archives, their checksum sidecars and `SHA256SUMS`. For a deployed service, follow the [storage and recovery guidance](web-approver.md#storage-and-recovery).

## Optional Chromium check

For a native form submission, use a disposable Linux environment with only loopback networking, Node 20, Playwright and its Chromium browser installed. From the matching source root with port 9214 free, pass the verified, extracted Approver executable. A second argument can select the Chromium executable.

```sh
node scripts/smoke-web.cjs /path/to/sshgw-approver
```

This check starts the standalone process with a temporary ledger, refreshes a contract vector's expiry, opens it via the machine API and clicks **Sign in** and **Approve once** at a mobile viewport. A separate API call verifies the grant against both digests. It never executes the example command. The check closes Chromium and the process and removes the temporary directory.
