FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o sage ./cmd/scanner

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/sage .
COPY --from=builder /app/certs ./certs
EXPOSE 8080 50051
CMD ["./sage"]