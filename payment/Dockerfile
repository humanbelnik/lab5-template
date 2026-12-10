FROM golang:1.23-alpine AS builder
WORKDIR /app/payment
COPY payment/go.mod payment/go.sum ./
COPY auth /app/auth
RUN go mod download
COPY payment/ .
RUN CGO_ENABLED=0 go build -o /app/bin/payment ./cmd/payment

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=builder /app/bin/payment /usr/local/bin/payment
EXPOSE 8050
ENTRYPOINT ["payment"]
