
# Build stage
FROM golang:1.27.5-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath -ldflags="-s -w" \
    -o /server ./cmd/server

# Runtime stage
FROM alpine:3.22

RUN apk add --no-cache ca-certificates && \
    addgroup -S app && \
    adduser -S app -G app && \
    mkdir -p /data/database /data/files && \
    chown -R app:app /data

COPY --from=builder /server /usr/local/bin/server

ENV SERVER_PORT=8080
ENV DATABASE_PATH=/data/database/pes.db

USER app

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/server"]
