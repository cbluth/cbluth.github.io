FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY pkg ./pkg
ARG VERSION=dev SITE_URL=https://cobin.io UPSTREAM=https://cbluth.github.io
RUN CGO_ENABLED=0 go build -trimpath -o /porch -ldflags "-s -w -X main.version=${VERSION} \
    -X cobin.io/pkg/cmd.DefaultURL=${SITE_URL} \
    -X cobin.io/pkg/config.DefaultUpstream=${UPSTREAM}" ./cmd/porch

# CA certs (to proxy the upstream) and ffmpeg (to convert music, pkg/music); compose sets the user
FROM docker.io/library/debian:latest
RUN apt update && \
    apt install -y --no-install-recommends \
        ca-certificates \
        ffmpeg \
        && \
    rm -rf /var/lib/apt/lists/*
COPY --from=build /porch /porch
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/porch"]
