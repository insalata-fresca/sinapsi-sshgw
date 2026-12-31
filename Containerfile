# Compile on the build machine for the target platform. Go needs no emulation,
# and the final stage only copies files.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.25.14-bookworm@sha256:3b4a11519ad929d1e1d261a12cff056f0c85b735253d7d861346b9c6f8b36437 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS test
RUN go vet ./... && go test ./...

FROM source AS build
ARG VERSION=dev
ARG COMMIT=unknown
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false \
    -ldflags="-X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/sinapsi-sshgw ./cmd/sinapsi-sshgw

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/sinapsi-sshgw /sinapsi-sshgw
COPY --from=build /src/LICENSE /src/THIRD_PARTY_NOTICES /src/UNICODE-LICENSE.txt /
ENV LISTEN_ADDR=:9204 SSHGW_CONFIG_FILE=/etc/sshgw/servers.json SSHGW_SITE_FILE=/etc/sshgw/site.json SSHGW_REQUIRE_HOST_KEY_PIN=true
EXPOSE 9204
USER 65532:65532
HEALTHCHECK CMD ["/sinapsi-sshgw", "healthcheck"]
ENTRYPOINT ["/sinapsi-sshgw"]
