FROM golang:1.26-alpine AS builder

WORKDIR /build
COPY apps/admin-web/go.mod apps/admin-web/go.sum* ./
RUN go mod tidy

COPY apps/admin-web/cmd ./cmd
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget

COPY --from=builder /app/server /app/server
COPY apps/admin-web/templates /app/templates
COPY apps/admin-web/static /app/static

WORKDIR /app
EXPOSE 3001
CMD ["/app/server"]
