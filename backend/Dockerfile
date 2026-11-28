# ---- build ----
# Pin the Go toolchain to go.mod's go directive (1.27.4) and keep the build reproducible.
FROM golang:1.27.4-alpine AS build
WORKDIR /src
# goproxy.cn is reachable from the PHASE 20 environment; the default proxy is not.
# This only affects dependency download inside the build stage.
ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOTOOLCHAIN=local \
    GOPROXY=${GOPROXY} \
    GOSUMDB=sum.golang.google.cn
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ---- run ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/api /app/api
# config.yaml contains no real secrets; runtime secrets are injected through AIH_* env vars.
COPY configs /app/configs
RUN chown -R app:app /app
USER app
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/app/api", "-config", "/app/configs/config.yaml"]
