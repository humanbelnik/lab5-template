FROM golang:1.23-alpine AS builder
WORKDIR /app/cars
COPY cars/go.mod cars/go.sum ./
COPY auth /app/auth
RUN go mod download
COPY cars/ .
RUN CGO_ENABLED=0 go build -o /app/bin/cars ./cmd/cars

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=builder /app/bin/cars /usr/local/bin/cars
EXPOSE 8070
ENTRYPOINT ["cars"]
