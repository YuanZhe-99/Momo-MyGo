# syntax=docker/dockerfile:1
# Unified headless Linux / NAS container for Momo MyGo (same PC Core, zero cgo).

FROM golang:1.27-bookworm AS build
ENV GOTOOLCHAIN=auto
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY locales ./locales
COPY packaging ./packaging
COPY mygo.json ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/momo ./cmd/momo

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates ffmpeg chromium chromium-sandbox \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 momo \
    && useradd --uid 10001 --gid 10001 --create-home --shell /usr/sbin/nologin momo \
    && install -d -m 0700 -o momo -g momo /data
COPY --from=build /out/momo /usr/local/bin/momo
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/licenses/momo-mygo/

ENV MOMO_DATA_DIR=/data
VOLUME ["/data"]
# Peer mTLS 1.3 binds a persisted OS-assigned dynamic TCP port by default
# (pass --peer-listen 0.0.0.0:42891 to pin a fixed container port); LAN discovery uses mDNS (5353/udp).
EXPOSE 42891/tcp 5353/udp

USER momo:momo
ENTRYPOINT ["/usr/local/bin/momo", "--headless"]
