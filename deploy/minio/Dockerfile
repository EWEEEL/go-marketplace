FROM golang:1.27-alpine AS builder
# Upstream RELEASE.2025-10-15T17-29-55Z, resolved to its Go module version.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go install -p 4 -trimpath -ldflags="-s -w" github.com/minio/minio@v0.0.0-20251015172955-9e49d5e7a648
FROM alpine:3.23
COPY --from=builder /go/bin/minio /usr/local/bin/minio
ENTRYPOINT ["minio"]
CMD ["server", "/data", "--console-address", ":9001"]
