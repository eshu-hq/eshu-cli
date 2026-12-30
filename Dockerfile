# eshu-cli image (Refs eshu-hq/eshu-cli#9, eshu-hq/eshu-cli#82).
#
# Multi-stage, multi-arch build: compile the static eshu binary on the
# pinned Go toolchain, then ship only the binary on distroless/static.
# The build stage runs on $BUILDPLATFORM and cross-compiles for
# $TARGETOS/$TARGETARCH, so no QEMU emulation is needed. CGO is off
# because the CLI needs no cgo on linux; the macOS-only install paths
# (pkgutil) compile out via build tags and stay inert here. The VERSION
# build-arg stamps buildinfo.Version (default dev); image-publish.yml
# passes the tag name on tags, the short SHA on main.
#
#   docker build --build-arg VERSION=v0.2.1 -t eshu-cli:dev .
#   docker run --rm eshu-cli:dev --help
#
# Platforms: linux/amd64,linux/arm64. Both stages pin multi-arch digests
# (verified via docker buildx imagetools inspect; re-verify on bump).

ARG GO_VERSION=1.26.12

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Per-arch ARGs stay below the module download so BuildKit shares that
# layer across amd64 and arm64.
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X github.com/eshu-hq/eshu-sdk/runtimecontract/buildinfo.Version=${VERSION}" -o /out/eshu ./cmd/eshu

FROM gcr.io/distroless/static@sha256:18f4cc26c9ffa7f20a359298be7deadac5c607c8e03a02b8119f1a5fc2f82c99
COPY --from=build /out/eshu /eshu
ENTRYPOINT ["/eshu"]
