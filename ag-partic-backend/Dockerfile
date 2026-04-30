FROM golang:1.24-alpine AS builder

WORKDIR /src
RUN apk add --no-cache ca-certificates

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM alpine:3.21 AS runtime

WORKDIR /app
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker

EXPOSE 8080
