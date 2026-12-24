# syntax=docker/dockerfile:1

# Private install service. It is the only Meta Home container with the Docker
# socket and the registry pull identity. The public meta-home server calls it
# on an internal Compose network after the administrator check.

FROM --platform=$BUILDPLATFORM golang:1.25-bookworm AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/upgrader .

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/upgrader /upgrader
USER 0
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/upgrader", "healthcheck"]
ENTRYPOINT ["/upgrader"]
