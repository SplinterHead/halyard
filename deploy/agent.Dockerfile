# Stage 1: Build Agent
FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY api/ ./api/
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux go build -o agent ./cmd/agent/main.go

# Stage 2: Final Image
FROM alpine:latest
RUN apk add --no-cache util-linux
WORKDIR /app
COPY --from=builder /app/agent .
EXPOSE 9090
CMD ["./agent"]
