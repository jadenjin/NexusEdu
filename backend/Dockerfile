FROM golang:1.24-alpine AS builder
WORKDIR /workspace
COPY paper-parser/ ./paper-parser/
COPY backend/ ./backend/
WORKDIR /workspace/backend
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /nexusedu-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /nexusedu-server /app/nexusedu-server
COPY backend/migrations /app/migrations
RUN mkdir -p /app/data/uploads
EXPOSE 8080
ENTRYPOINT ["/app/nexusedu-server"]
