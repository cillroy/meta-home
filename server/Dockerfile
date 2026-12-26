# syntax=docker/dockerfile:1

# Meta Home API server (Go, stdlib only).
# Cross-compiles natively for linux/amd64 and linux/arm64: the build stage runs on
# the CI machine's own platform and Go targets the requested one, so no QEMU emulation.

FROM --platform=$BUILDPLATFORM golang:1.25-bookworm AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/meta-home . \
    && mkdir -p /out/logs

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/meta-home /app/meta-home
COPY --from=build --chown=nonroot:nonroot /out/logs /app/logs
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/meta-home", "healthcheck"]
ENTRYPOINT ["/app/meta-home"]
