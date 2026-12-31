# Protocol 4 conformance inputs

[Protocol 4](../../spec/core-v4.md) defines the core contract.
[Partition disk check](../../spec/sgdisk-output.md) defines the gateway's
read and comparison rules.

## Core vectors

`vectors.json` holds command and wire cases with hand-written expected
answers. Both cores can run the same cases. The table, policy and server
names select the objects in the same file. A case replaces any fields
it supplies from `defaults`. Missing table, policy or server fields use
zero or empty values. Every case uses a zeroed 32-byte table ID. A
`requestHex` case supplies the entire unframed request body.

An `OK` decision expectation uses the order
`decision, class, code, detail, stage, word, ticket`, followed on
`decide` by the check list. `65535` is the absent stage, word or
ticket. The payload of a file check is `["FILE_PARENT", path, folder]`
and that of a disk check is `["DISK", alias]`. A hello expectation
matches the version, maximum frame and operation list. It also checks
the name, version and reserved bytes against the spec. None of the
disk aliases in the vectors names a device used by the image trial.

Run the encoder alone, emit bodies for another runner, or replay
the framed requests against a Protocol 4 executable.

```sh
python3 conformance/v4/replay.py
python3 conformance/v4/replay.py --emit
python3 conformance/v4/replay.py --core ./path/to/core-v4
```

The Go core of this repository is built with `go build -o dist/core-v4 ./cmd/core-v4`.

The default command checks that all requests and expectations can be
encoded. Only `--core` checks a core's decisions. This fixture suite
covers the partition rule and the new interactions. It is intended
to supplement the existing core exam.

## Image replay

From the repository root, build a disposable test image and run the
trial without a network, device mounts, privileges or host writes.
Only the trial script is mounted. It creates image files as an
unprivileged user in the container's temporary filesystem.

```sh
docker build --tag sshgw-v4-sgdisk-trial:local - <<'DOCKER'
FROM docker.io/library/debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends gdisk=1.0.10-2 fdisk python3
DOCKER
docker run --rm --network=none --cap-drop=ALL --security-opt=no-new-privileges \
  --read-only --user=65534:65534 --tmpfs /tmp:rw,nosuid,nodev,noexec,size=256m \
  --mount "type=bind,src=$PWD/conformance/v4/sgdisk_trial.py,dst=/trial.py,readonly" \
  sshgw-v4-sgdisk-trial:local python3 /trial.py
docker image remove sshgw-v4-sgdisk-trial:local
```

The test oracle checks the exact print and verify shapes against live
image output. It compares the observed partition fields before and
after creation and deletion, and compares the entire image after
rejected writes. It injects non-image sector headers, bad counts and
stream errors as synthetic output.
