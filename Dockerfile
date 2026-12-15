# syntax=docker/dockerfile:1.7
FROM node:22-alpine AS ui
WORKDIR /app/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=ui /app/web/dist/ web/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/get-magnet ./cmd

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && adduser -D get-magnet
WORKDIR /workspace
RUN mkdir -p /workspace/data/images /workspace/data/migration && chown get-magnet /workspace/data/images /workspace/data/migration
COPY --from=builder /out/get-magnet /usr/local/bin/get-magnet
USER get-magnet
ENV TZ=Asia/Shanghai
EXPOSE 8093
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -q --spider http://127.0.0.1:8093/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/get-magnet"]
