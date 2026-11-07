# icedot server image. Usually run through docker-compose.yml next to this
# file, which also mounts the Docker socket and the data/skills directories.
#
# Build: docker build -t icedot-server server
# Mirrors (optional), e.g.
#   --build-arg GOPROXY=https://goproxy.cn,direct --build-arg APK_MIRROR=mirrors.ustc.edu.cn

FROM golang:1.26-bookworm AS build
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
# SQLite is pure Go (modernc.org/sqlite), so the binary is fully static;
# timetzdata embeds the time zone database.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -tags timetzdata -o /out/icedot-server ./cmd/icedot-server

# The sandbox runs every command with `docker run` against the host's Docker
# (socket mounted at run time), so the image only needs the static CLI.
FROM docker:27-cli AS dockercli

FROM alpine:3
ARG APK_MIRROR=""
RUN if [ -n "$APK_MIRROR" ]; then sed -i "s|dl-cdn.alpinelinux.org|$APK_MIRROR|g" /etc/apk/repositories; fi \
    && apk add --no-cache ca-certificates tzdata
COPY --from=dockercli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=build /out/icedot-server /usr/local/bin/icedot-server
# Built-in skills, used as-is when the sandbox is off. With the sandbox on,
# SKILLS_DIR must be a host path (see docker-compose.yml): `docker run -v`
# is resolved by the host's Docker, not inside this container.
COPY skills /opt/icedot/skills
ENV ICEDOT_ADDR=:8080 ICEDOT_DATA_DIR=/data SKILLS_DIR=/opt/icedot/skills TZ=Asia/Shanghai
WORKDIR /data
EXPOSE 8080
# SIGTERM lets running replies finish (SHUTDOWN_GRACE); give the container a
# longer stop timeout than that.
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/icedot-server"]
