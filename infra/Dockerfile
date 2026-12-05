FROM golang:1.26-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /tx-risk-api ./cmd/api

FROM alpine:3.20
RUN addgroup -S appgroup && adduser -S appuser -G appgroup
WORKDIR /app

COPY --from=builder /tx-risk-api /app/tx-risk-api
USER appuser

EXPOSE 8080
ENTRYPOINT ["/app/tx-risk-api"]