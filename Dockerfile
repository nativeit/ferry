# syntax=docker/dockerfile:1
#
# Stages:
#   dev    Go toolchain + delve + sqlite3 for building, testing and debugging
#   build  compiles a static ferry binary (CGO disabled; SQLite is pure Go)
#   final  minimal image containing only the binary (handy for CI smoke tests)
#
# Ferry itself is meant to run on the host, next to your browsers. The
# containers are for reproducible builds and safe debugging against fake
# profiles (see `make fixtures`).

ARG GO_VERSION=1.26

FROM golang:${GO_VERSION}-bookworm AS dev
RUN apt-get update \
 && apt-get install -y --no-install-recommends sqlite3 jq make git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
RUN go install github.com/go-delve/delve/cmd/dlv@latest
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .

FROM dev AS build
ARG VERSION=v0.0.0-dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath \
      -ldflags "-s -w \
        -X code.dev.nativeit.net/nativeit/ferry/internal/version.Version=${VERSION} \
        -X code.dev.nativeit.net/nativeit/ferry/internal/version.Commit=${COMMIT} \
        -X code.dev.nativeit.net/nativeit/ferry/internal/version.Date=${DATE}" \
      -o /out/ferry ./cmd/ferry

FROM gcr.io/distroless/static-debian12:nonroot AS final
COPY --from=build /out/ferry /usr/local/bin/ferry
ENTRYPOINT ["/usr/local/bin/ferry"]
CMD ["version"]
