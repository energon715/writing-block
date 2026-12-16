FROM golang:1.27-alpine AS builder
WORKDIR /src

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/crawler ./cmd/crawler && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/keywords ./cmd/keywords && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/unblo-mcp ./cmd/mcp

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S unblo && adduser -S -G unblo -H unblo && \
    mkdir -p /app /data && chown -R unblo:unblo /app /data

WORKDIR /app
COPY --from=builder /out/* /usr/local/bin/
COPY --chown=unblo:unblo testdata ./testdata

USER unblo
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/api"]
