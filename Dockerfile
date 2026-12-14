FROM node:24-alpine AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ .
COPY docs/openapi.yaml /docs/openapi.yaml
RUN npm run build

FROM golang:1.27-alpine AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY sql/ sql/
COPY internal/ internal/
COPY cmd/ cmd/

FROM source AS tests
COPY integration/ integration/
CMD ["go", "test", "-count=1", "-v", "-tags=integration", "./..."]

FROM source AS builder
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /market ./cmd/market

FROM alpine:3.23
WORKDIR /app
COPY --from=builder /market /app/market
COPY --from=web /web/dist /app/web/dist
USER 65532:65532
EXPOSE 8080 9091
ENTRYPOINT ["/app/market"]
