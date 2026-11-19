# Build the Go server, then ship a small runtime image with templates and static files.
FROM golang:1.26-alpine AS build

WORKDIR /src
RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/imgfix ./cmd/imgfix

FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
  && adduser -D -u 10001 app

WORKDIR /app
COPY --from=build /out/server ./server
COPY --from=build /out/imgfix ./imgfix
COPY web ./web
RUN mkdir -p web/static/img/uploads && chown -R app:app /app

USER app

ENV PORT=8080 \
    APP_ENV=production

EXPOSE 8080

# Product photos uploaded in admin land here. Mount a volume so they survive restarts.
VOLUME ["/app/web/static/img/uploads"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/" >/dev/null || exit 1

CMD ["./server"]
