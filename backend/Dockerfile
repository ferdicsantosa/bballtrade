# Stage 1: Build Go binaries
FROM golang:1.25-alpine AS builder

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /out/bballtrade-api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /out/bballtrade-seed ./cmd/seed

# Stage 2: Minimal runtime image
FROM alpine:3.21

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 appuser

COPY --from=builder /out/bballtrade-api /app/bballtrade-api
COPY --from=builder /out/bballtrade-seed /app/bballtrade-seed
COPY --from=builder /app/data /app/data

USER appuser
EXPOSE 8080

CMD ["/app/bballtrade-api"]
