#!/bin/sh
# Requires the matching trusted archives and sidecars in dist/.
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-dev}
case "$version" in
  *[!A-Za-z0-9._+-]*) echo "invalid version" >&2; exit 2 ;;
esac
commit=$(git rev-parse --verify HEAD)
git diff --quiet "$commit" -- || { echo "use a clean checkout" >&2; exit 1; }
gateway=sinapsi-sshgw-$version-linux-amd64.tar.gz
approver=sshgw-approver-$version-linux-amd64.tar.gz
(cd dist && sha256sum -c "$gateway.sha256" "$approver.sha256")
python3 cmd/sinapsi-sshgw/testdata/openssh-smoke.py "dist/$gateway"

# Use the executable declared by the pinned broker image, as in internal/e2e/run.sh.
nats=docker.io/library/nats@sha256:c991221cdddd53a24893cd18a90faf7a42396108496aed076bb982a349e76484
docker image inspect --format '{{.Id}}' "$nats" >/dev/null 2>&1 || docker pull --quiet "$nats" >/dev/null
broker_path=$(docker image inspect --format '{{index .Config.Entrypoint 0}}' "$nats")

# Extend the pinned source stage only for the demo. Build a test client,
# never either application. Only the two archives enter at run time.
recipe=$(cat Containerfile - <<BUILD

FROM source AS driver
RUN GOPROXY=off CGO_ENABLED=0 go test -c -tags e2e -o /demo ./internal/e2e
FROM docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867 AS demo
COPY --from=$nats $broker_path /usr/local/bin/e2e-broker
COPY --from=driver /demo /demo
COPY internal/e2e/demo.sh /demo.sh
ENTRYPOINT ["/bin/sh","/demo.sh"]
BUILD
)
image=$(git archive --add-virtual-file="Demo.Containerfile:$recipe" "$commit" |
    docker build -q --target demo -f Demo.Containerfile -)
docker run --rm --network none --pull=never -e VERSION="$version" -e COMMIT="$commit" \
    -v "$PWD/dist/$gateway:/gateway.tar.gz:ro" -v "$PWD/dist/$approver:/approver.tar.gz:ro" "$image"
