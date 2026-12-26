FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum* ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/api-image ./cmd/main.go
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/migrate ./cmd/migrate/main.go

FROM alpine:3.20

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /bin/api-image /app/api-image
COPY --from=builder /bin/migrate /app/migrate
COPY --from=builder /app/migrations /app/migrations

EXPOSE 8082 50052

CMD ["/app/api-image"]