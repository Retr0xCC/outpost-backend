[Русский](../../README.md) | **English**

<div align="center">

# outpost-backend

Zero-CGO Go authentication gateway (Telegram Push 2FA, MIET ORIOKS, Central University LMS, Invite codes & Admin Panel) and Rust WebAssembly plugin for **Pumpkin MC** on Raspberry Pi 4B.

[![CI](https://github.com/Retr0xCC/outpost-backend/actions/workflows/ci.yml/badge.svg)](https://github.com/Retr0xCC/outpost-backend/actions/workflows/ci.yml)
[![Release](https://github.com/Retr0xCC/outpost-backend/actions/workflows/release.yml/badge.svg)](https://github.com/Retr0xCC/outpost-backend/actions/workflows/release.yml)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8.svg?logo=go&logoColor=white)](https://go.dev/)
[![Rust WASM](https://img.shields.io/badge/Rust-wasm32--wasip3-DEA584.svg?logo=rust&logoColor=white)](https://www.rust-lang.org/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](../../LICENSE)

[Quick Start](#quick-start) • [Architecture](#architecture) • [Codeberg](https://codeberg.org/Retr0xCC/outpost-backend) • [GitHub](https://github.com/Retr0xCC/outpost-backend)

</div>

## Overview

**outpost-backend** provides server-side authentication and identity tags for an offline-mode [Pumpkin MC](https://github.com/Pumpkin-MC/Pumpkin) server without heavyweight JVM plugins or external databases:

- **Multi-provider verification (zero storage of university credentials):**
  - **MIET (ORIOKS):** One-shot verification via `login:password` (ephemeral token immediately revoked with retry + active 401 probe, never stored in SQLite) or user-supplied 32-char token.
  - **Central University (LMS):** One-shot verification via ephemeral `bff.cookie` against `/api/micro-lms/students/me` (never stored).
  - **Single-use Invite Codes:** Generated and managed via the built-in Telegram `/admin` panel (`OUTPOST-XXXX-XXXX`).
- **Dual in-game auth (CGNAT-safe):** Interactive Telegram Push 2FA (`[Approve] / [Deny] / [Remember IP 24h]`) alongside `/auth <token>` (intercepted before reaching server logs).
- **Anti-spam & SecOps:** 10-minute per-IP block on denied pushes, progressive per-nickname backoff, opt-out Push toggle in `/profile`, exact-case nickname enforcement, and pure-Go WAL SQLite (`modernc.org/sqlite`, Zero-CGO).
- **Colored affiliation tags:** Automatic RGB tags in Tab list, chat, and overhead nametags via the `outpost-auth-pumpkin` WASM component (`wasm32-wasip3`).

## Architecture

- `cmd/server/` & `internal/` — Static Zero-CGO Go backend (`linux/arm64` & `linux/amd64`): Telegram bot (`telebot.v3`), internal loopback HTTP API (`127.0.0.1:8585` + `X-Internal-Secret`), SQLite persistence, ORIOKS & CU LMS clients, Modern SLP status monitor.
- `plugin/` — Rust WebAssembly (`wasm32-wasip3`) plugin targeting Pumpkin Plugin API v0.2 (`pumpkin-plugin-api = 0.3.0`).
- `Dockerfile` — Multi-stage `scratch` image (`linux/amd64`, `linux/arm64`) shipping both `/usr/local/bin/outpost-auth` and `/opt/outpost/outpost_auth_pumpkin.wasm` to GHCR.

## Quick Start

### Local Build & Tests

```bash
# Go backend tests & ARM64 cross-compile
go vet ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/server-arm64 ./cmd/server

# Rust WASM plugin tests & release build
cd plugin
cargo test --locked
cargo build --target wasm32-wasip3 --release --locked
```

### Configuration

Copy `.env.example` to `.env` and fill in `TELEGRAM_BOT_TOKEN`, `INTERNAL_API_SECRET`, `MINECRAFT_SERVER_ADDRESS`, and `ADMIN_TELEGRAM_IDS`.

### Container Image (GHCR)

Tagged releases (`v*`) and manual workflow runs publish:
- Multi-arch OCI image: `ghcr.io/retr0xcc/outpost-backend:latest` (`linux/amd64`, `linux/arm64`)
- GitHub Release binaries: `outpost-auth-linux-arm64`, `outpost-auth-linux-amd64`, `outpost_auth_pumpkin.wasm`, `SHA256SUMS.txt`

## License

Licensed under the [GNU Affero General Public License v3.0](../../LICENSE) (`AGPL-3.0-only`).
