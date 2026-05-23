FROM golang:1.26-alpine AS builder

WORKDIR /build
COPY apps/softphone-web/go.mod apps/softphone-web/go.sum* ./
RUN go mod tidy

COPY apps/softphone-web/cmd ./cmd
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget

COPY --from=builder /app/server /app/server
COPY apps/softphone-web/templates /app/templates
COPY apps/softphone-web/static /app/static

WORKDIR /app
EXPOSE 3002
CMD ["/app/server"]
