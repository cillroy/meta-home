# syntax=docker/dockerfile:1

# Meta Home alexaproxy container
# Upstream currently documents Go 1.25+ and installs from:
# github.com/akhilcacharya/alexaproxy/cmd/alexaproxy

FROM golang:1.25-bookworm AS build

ARG ALEXAPROXY_VERSION=latest

RUN CGO_ENABLED=0 go install \
    github.com/akhilcacharya/alexaproxy/cmd/alexaproxy@${ALEXAPROXY_VERSION}

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 alexaproxy \
    && useradd --system --uid 10001 --gid alexaproxy --home-dir /data --shell /usr/sbin/nologin alexaproxy \
    && mkdir -p /data \
    && chown alexaproxy:alexaproxy /data

COPY --from=build /go/bin/alexaproxy /usr/local/bin/alexaproxy

USER alexaproxy

EXPOSE 8787

VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/alexaproxy"]
CMD ["serve", "--state-dir", "/data"]
