FROM golang:1.26-alpine AS builder

WORKDIR /build
COPY apps/dashboard-web/go.mod apps/dashboard-web/go.sum* ./
RUN go mod tidy

COPY apps/dashboard-web/cmd ./cmd
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget

COPY --from=builder /app/server /app/server
COPY apps/dashboard-web/templates /app/templates
COPY apps/dashboard-web/static /app/static

WORKDIR /app
EXPOSE 3000
CMD ["/app/server"]
