FROM golang:1.23-alpine AS builder
WORKDIR /app/rental
COPY rental/go.mod rental/go.sum ./
COPY auth /app/auth
RUN go mod download
COPY rental/ .
RUN CGO_ENABLED=0 go build -o /app/bin/rental ./cmd/rental

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=builder /app/bin/rental /usr/local/bin/rental
EXPOSE 8060
ENTRYPOINT ["rental"]
