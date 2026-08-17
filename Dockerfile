# syntax=docker/dockerfile:1
# Multi-stage build for the realloc CLI. The builder runs on the native
# BUILDPLATFORM and cross-compiles for the requested target so both amd64 and
# arm64 images can be produced with a single buildx invocation:
#   docker buildx build --platform linux/amd64,linux/arm64 -t realloc:0.1.0 .
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=0.1.0
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/realloc ./cmd/realloc

# Minimal runtime image: only the executable, no shell, runs as non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/realloc /realloc
ENTRYPOINT ["/realloc"]
