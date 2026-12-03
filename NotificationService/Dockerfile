# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.work go.work.sum ./
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY UserService/go.mod UserService/go.sum ./UserService/
COPY PaymentService/go.mod PaymentService/go.sum ./PaymentService/
COPY FraudService/go.mod FraudService/go.sum ./FraudService/
COPY NotificationService/go.mod NotificationService/go.sum ./NotificationService/

RUN go mod download

COPY pkg/ ./pkg/
COPY NotificationService/ ./NotificationService/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/notification-service ./NotificationService/cmd/service

FROM alpine:3.21

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 appuser

COPY --from=builder /out/notification-service /app/notification-service

USER appuser

EXPOSE 8084

ENTRYPOINT ["/app/notification-service"]
