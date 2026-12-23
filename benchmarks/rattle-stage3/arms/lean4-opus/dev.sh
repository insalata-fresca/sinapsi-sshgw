#!/bin/bash
# dev helper: one container at a time
exec podman run --rm -i --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-lean4-sandbox:latest "$@"
