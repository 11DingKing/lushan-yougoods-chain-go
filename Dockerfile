FROM golang:1.26.0-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/yougoods ./cmd/server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=build /out/yougoods /app/yougoods
RUN mkdir -p /app/data && chown -R app:app /app
USER app
ENV APP_ADDR=:8080 APP_DATABASE_PATH=/app/data/yougoods.db
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=2s --start-period=3s --retries=10 CMD wget -q -O - http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/app/yougoods"]
