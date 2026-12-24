# ==============================================================================
# EB Shutdown Notifier — Dockerfile (multi-stage)
# Stage 1: Build React UI (Vite)
# Stage 2: Build static Go binary (stdlib only, no CGO)
# Stage 3: Minimal Alpine runtime with persistent volume for /app/data
# ==============================================================================

# ---- UI build ----
FROM node:20-alpine AS ui
WORKDIR /ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY ui/index.html ui/vite.config.js ./
COPY ui/src ./src
RUN npm run build

# ---- Go build ----
FROM golang:1.22-alpine AS builder
WORKDIR /src
# The project has zero third-party Go dependencies (stdlib only).
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY --from=ui /ui/dist ./ui/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /bin/eb-notifier ./cmd/server

# ---- Runtime ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata su-exec && \
    adduser -D -u 1000 -h /app notifier && \
    mkdir -p /app/data /app/ui
WORKDIR /app
COPY --from=builder /bin/eb-notifier /usr/local/bin/eb-notifier
COPY --from=builder /src/ui/dist /app/ui/dist
COPY config.example.json /app/config.json
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh && \
    chown -R notifier:notifier /app
ENV TZ=Asia/Kolkata
EXPOSE 1212
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -qO- http://127.0.0.1:1212/api/health >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["--port", "1212", "--ui-dir", "/app/ui/dist"]
