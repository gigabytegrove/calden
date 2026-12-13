# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM node:22.23.4-alpine AS webbuild

WORKDIR /src
COPY package.json ./
RUN npm install --no-audit --no-fund
COPY web ./web
RUN npm run build:css

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build

ARG TARGETOS=linux
ARG TARGETARCH

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    VERSION="$(cat VERSION)" && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/calden ./cmd/calden

FROM postgres:17-alpine

RUN apk add --no-cache ca-certificates tzdata tini su-exec \
    && addgroup -S calden \
    && adduser -S -G calden calden \
    && mkdir -p /data /app /run/calden-secrets \
    && chown calden:calden /data

WORKDIR /app

COPY --from=build /out/calden /app/calden
COPY --from=webbuild /src/web /app/web
COPY docker-entrypoint.sh /app/docker-entrypoint.sh
COPY docker-supervisor.sh /app/docker-supervisor.sh

USER root
RUN chmod 0755 /app/docker-entrypoint.sh /app/docker-supervisor.sh /app/calden \
    && chown -R root:root /app \
    && chown calden:calden /data


ENV CALDEN_PORT=8787 \
    CALDEN_DATA_DIR=/data \
    CALDEN_WEB_DIR=/app/web

VOLUME ["/data", "/run/calden-secrets"]
EXPOSE 8787

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=5 \
    CMD wget -q -O - http://127.0.0.1:8787/api/health | grep -q '"ok":true' || exit 1

STOPSIGNAL SIGTERM
ENTRYPOINT ["/sbin/tini", "--", "/app/docker-supervisor.sh"]
CMD []
