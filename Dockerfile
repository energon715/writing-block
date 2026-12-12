FROM golang:1.25-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -o /bin/worker ./cmd/worker && \
    CGO_ENABLED=0 GOOS=linux go build -o /bin/unblo-mcp ./cmd/mcp

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /bin/api /usr/local/bin/api
COPY --from=builder /bin/worker /usr/local/bin/worker
COPY --from=builder /bin/unblo-mcp /usr/local/bin/unblo-mcp
COPY testdata ./testdata

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
