# Stage 1: Build Frontend SPA (web/dist)
FROM node:22-alpine AS web-builder
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# Stage 2: Build Go Backend Binaries
FROM golang:1.26-bookworm AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# 若通过干净 Git 克隆构建且未预生成 *.pb.go，自动安装 buf 生成契约代码
RUN if [ ! -f api/hoptrace/v1/device.pb.go ] || [ ! -f internal/conf/conf.pb.go ]; then \
      go install github.com/bufbuild/buf/cmd/buf@latest && \
      buf generate --template buf.gen.config.yaml && \
      buf generate --template buf.gen.yaml; \
    fi
RUN mkdir -p /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# Stage 3: Minimal Non-root Runtime Image
FROM debian:stable-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates \
      tzdata \
      netbase \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -r hoptrace && useradd -r -g hoptrace -d /app -s /sbin/nologin hoptrace

WORKDIR /app
COPY --from=go-builder /out/hoptrace /app/hoptrace
COPY --from=go-builder /out/hoptrace-seed /app/hoptrace-seed
COPY configs/config.yaml /app/configs/config.yaml
COPY --from=web-builder /web/dist /app/web/dist

RUN mkdir -p /app/data && chown -R hoptrace:hoptrace /app
USER hoptrace

EXPOSE 8000 9000 1162/udp 1514/udp
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/app/hoptrace", "-healthcheck", "http://127.0.0.1:8000/healthz"]

CMD ["/app/hoptrace", "-conf", "/app/configs/config.yaml"]
