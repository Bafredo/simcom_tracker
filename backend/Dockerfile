FROM golang:1.27.2-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server
FROM alpine:3.22
RUN apk --no-cache add ca-certificates tzdata && addgroup -S tracker && adduser -S -G tracker tracker
RUN mkdir -p /app/data && chown tracker:tracker /app/data
WORKDIR /app
COPY --from=builder /server ./server
USER tracker
EXPOSE 8080 2354
CMD ["./server"]
