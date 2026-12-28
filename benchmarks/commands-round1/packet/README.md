# What each builder received

`START.md` is the order, the same for every build. `LANGUAGE` and `SPECSHA` in it were filled in per build. One of `go.md`, `rust.md`, `blood.md` and `rattle.md` came with it as `LANGUAGE.md`, together with [`commands-spec.md`](../commands-spec.md).

## The container

The builders started every command through a script `./run`, which is not published because it names directories and locks of the host. It did this:

* one new container for each command, removed at its end, with the build's directory as `/work`
* no network (`--network none`), 8 processors, 10 GiB of memory without swap
* at most 10 minutes for each command
* at most three containers at the same time on the host, the others waited. That waiting time was logged

| Language | Image |
|---|---|
| Go 1.25.14 | `docker.io/library/golang@sha256:3b4a11519ad929d1e1d261a12cff056f0c85b735253d7d861346b9c6f8b36437` |
| Rust 1.100.1 | `docker.io/library/rust@sha256:bdf548b9314415469f081d13981d641e7720fb716ca288af2006993cdf8fd819` (`1.100.1-slim-trixie`) |
| Blood `v0.0.20` | Local image. The [`Containerfile` of Stage 4](../../rattle-stage4/Containerfile) builds one with the same compiler |
| Rattle, commit `3237c1496bb7` | Local image with a bootstrapped toolchain. [Stage 1](../../rattle-stage1/README.md#rattle-builds) describes the bootstrap |

## The same without `./run`

**Go and Rust,** in the copy of a build, with `IMAGE` from the table:

```sh
podman run --rm --network none -v "$PWD:/work" -w /work -e HOME=/tmp "$IMAGE" ./build.sh
```

**Blood** needs the test library of the release first:

```sh
podman run --rm --network none -v "$PWD:/work" -w /work -e HOME=/tmp "$IMAGE" \
  sh -c 'mkdir -p pkg && cp -a /opt/blood-src/pkg/verify pkg/ && ./build.sh'
```

**Rattle:** copy `pkg/` of one build as `commands/` into the inner `rattle/` directory of the toolchain checkout and run there:

```sh
bazel build //commands:commands
```

The program is `bazel-bin/commands/commands`. A successful build means that the proofs were checked. `build.sh` and `check.sh` of the Rattle builds call `./run`, so they don't work from this package alone.
