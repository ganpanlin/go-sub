# syntax=docker/dockerfile:1
# 构建说明：
# - 阶段1 frontend：npm ci + vite build（产物 dist/）
# - 阶段2 builder：Go -mod=vendor 离线编译（依赖含 mihomo 测速内核已固化 vendor/，无需外网）
# - 阶段3 runtime：alpine + ca-certificates + tzdata
# 版本号通过 build args 注入（scripts/update.sh 自动传 git 值）：
#   docker compose build --build-arg VERSION=$(git describe --tags --always)

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

FROM node:22-alpine AS frontend

WORKDIR /fe
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ .
RUN npm run build

FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -trimpath \
  -ldflags="-s -w -X go-sub/internal/version.Version=${VERSION} -X go-sub/internal/version.Commit=${COMMIT} -X go-sub/internal/version.BuildTime=${BUILD_TIME}" \
  -o /out/proxy-filter ./cmd/proxy-filter

# 重新声明以接收 global build args（LABEL 用）
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

FROM alpine:3.22

# ca-certificates: mihomo 真实延迟测速需要验证 TLS 证书
# tzdata: 时区支持
RUN apk add --no-cache ca-certificates tzdata

LABEL org.opencontainers.image.title="ProxyFilter" \
      org.opencontainers.image.description="代理订阅聚合管理系统" \
      org.opencontainers.image.source="https://github.com/ganpanlin/go-sub" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"

WORKDIR /app
COPY --from=builder /out/proxy-filter /app/proxy-filter
COPY --from=frontend /fe/dist /app/frontend/dist
COPY default-data /app/default-data
COPY scripts/docker-entrypoint.sh /app/docker-entrypoint.sh
RUN chmod +x /app/docker-entrypoint.sh

EXPOSE 8080
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/health >/dev/null || exit 1

ENTRYPOINT ["/app/docker-entrypoint.sh"]
