# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

RUN go install github.com/pressly/goose/v3/cmd/goose@latest

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

# Final stage
FROM alpine:latest

WORKDIR /app

# postgresql-client supplies pg_isready, which migrate.sh waits on.
RUN apk add --no-cache postgresql-client

COPY --from=builder /app/main .
COPY --from=builder /app/pkg/db/migration ./pkg/db/migration
COPY --from=builder /go/bin/goose /usr/local/bin/goose
COPY scripts/migrate.sh .

RUN chmod +x migrate.sh

EXPOSE 8080

CMD ["./migrate.sh"]
