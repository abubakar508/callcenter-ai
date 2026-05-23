FROM golang:1.26-alpine AS builder
WORKDIR /build

COPY packages/shared-go ./packages/shared-go
COPY services/notification-service ./services/notification-service

WORKDIR /build/services/notification-service

ENV GOWORK=off
RUN go mod tidy
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
COPY --from=builder /app/server /app/server
EXPOSE 8087
CMD ["/app/server"]
