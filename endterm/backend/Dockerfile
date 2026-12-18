FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /api ./main

FROM alpine:3.20

# Run as an unprivileged user; uploaded photos live in /data/uploads (a volume).
RUN adduser -D -u 10001 app && mkdir -p /data/uploads && chown app /data/uploads
WORKDIR /home/app
COPY --from=builder /api ./api
# Default place photos, copied into the uploads folder on start (see applyDefaultPhotos).
COPY images ./seed-photos
USER app

EXPOSE 8080
CMD ["./api"]
