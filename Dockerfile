# syntax=docker/dockerfile:1.7

# ==============================================================================
# Stage 1: Build Zero-CGO static Go backend for target architecture (arm64/amd64)
# Runs natively on $BUILDPLATFORM so arm64 builds avoid slow QEMU emulation.
# ==============================================================================
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder

ARG TARGETOS=linux
ARG TARGETARCH=arm64

WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -buildid=" \
    -o /out/outpost-auth ./cmd/server

# ==============================================================================
# Stage 2: Build architecture-independent Pumpkin WASM plugin (wasm32-wasip3)
# ==============================================================================
FROM --platform=$BUILDPLATFORM rust:1.100-slim AS wasm-builder

WORKDIR /src/plugin

RUN rustup target add wasm32-wasip3

COPY plugin/Cargo.toml plugin/Cargo.lock ./
COPY plugin/wit/ ./wit/
COPY plugin/src/ ./src/

RUN cargo build --target wasm32-wasip3 --release --locked && \
    mkdir -p /out && \
    cp target/wasm32-wasip3/release/outpost_auth_pumpkin.wasm /out/outpost_auth_pumpkin.wasm

# ==============================================================================
# Stage 3: Minimal scratch runtime image (Go backend + bundled WASM artifact)
# ==============================================================================
FROM scratch

LABEL org.opencontainers.image.title="Outpost Auth Backend" \
      org.opencontainers.image.description="Zero-CGO Telegram/ORIOKS/CU auth backend and Pumpkin MC WASM plugin" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=go-builder /out/outpost-auth /usr/local/bin/outpost-auth
COPY --from=wasm-builder /out/outpost_auth_pumpkin.wasm /opt/outpost/outpost_auth_pumpkin.wasm

USER 1000:1000
WORKDIR /data

EXPOSE 8585

ENTRYPOINT ["/usr/local/bin/outpost-auth"]
