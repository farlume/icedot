# Ice Server image.
# Builds `ice-server` plus all 6 cross-compiled `ice` CLI/daemon binaries
# (`darwin`/`linux`/`windows` × `amd64`/`arm64`) served at `/downloads/ice-{os}-{arch}`
# for the one-line `/install.sh` and `/install.ps1` installers.
#
# Build: docker build -t ice-server server
# Mirrors (optional):
#   --build-arg GOPROXY=https://goproxy.cn,direct --build-arg APK_MIRROR=mirrors.ustc.edu.cn

FROM golang:1.26-bookworm AS build
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal

# SQLite is pure Go (modernc.org/sqlite), so all binaries are fully static;
# timetzdata embeds the time zone database.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -tags timetzdata -o /out/ice-server ./cmd/ice-server && \
    mkdir -p /out/dist && \
    GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-darwin-amd64 ./cmd/ice && \
    GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-darwin-arm64 ./cmd/ice && \
    GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-linux-amd64  ./cmd/ice && \
    GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-linux-arm64  ./cmd/ice && \
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-windows-amd64.exe ./cmd/ice && \
    GOOS=windows GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /out/dist/ice-windows-arm64.exe ./cmd/ice

FROM alpine:3
ARG APK_MIRROR=""
RUN if [ -n "$APK_MIRROR" ]; then sed -i "s|dl-cdn.alpinelinux.org|$APK_MIRROR|g" /etc/apk/repositories; fi \
    && apk add --no-cache ca-certificates tzdata
COPY --from=build /out/ice-server /usr/local/bin/ice-server
COPY --from=build /out/dist /opt/ice/dist
ENV ICE_ADDR=:8081 ICE_DATA_DIR=/data ICE_BIN_DIR=/opt/ice/dist TZ=Asia/Shanghai
WORKDIR /data
EXPOSE 8081
# SIGTERM lets running turns finish (SHUTDOWN_GRACE).
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/ice-server"]
