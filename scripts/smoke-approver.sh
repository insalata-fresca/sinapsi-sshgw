#!/bin/sh
# Build the optional process and run the loopback protocol and gateway checks.
set -eu
cd "$(dirname "$0")/.."
go test -count=1 -tags approversmoke -run '^TestApproverProcess$' ./cmd/sshgw-approver
go test -count=1 -run '^TestWebApprovalThroughGateway$' ./internal/sshgw
