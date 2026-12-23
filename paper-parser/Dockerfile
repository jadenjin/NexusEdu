FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /paper-parser ./cmd/parser

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /paper-parser /app/paper-parser
EXPOSE 8081
ENTRYPOINT ["/app/paper-parser"]
