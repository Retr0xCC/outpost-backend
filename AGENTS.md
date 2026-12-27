# Antigravity Rules & Engineering Guidelines: Pumpkin Community Auth Stack

> [!IMPORTANT]
> **Agent Communication Language / Язык общения агента:**
> - **User Dialogue & Interaction:** Always conduct dialogue, reply to user prompts, explain architectural decisions, and provide instructions in **Russian** (`ru-RU`).
> - **User-Facing Documentation (Bilingual, Russian-First):** Root `README.md` and repository descriptions are in **Russian** (primary audience), mirrored in English under `docs/en/README.md` (matching `rpi-edge-node`).
> - **Code & Technical Artifacts:** All code, variables, configuration keys, comments, internal engineering docs, and Git commit messages must strictly remain in **English**.

> **Target Platform:** Raspberry Pi 4B (DietPi OS / Debian GNU/Linux Bookworm, ARM64 / `linux/arm64`)
> **Server Engine:** [Pumpkin MC](https://github.com/Pumpkin-MC/Pumpkin) (`0.3.x`, Rust, WASM Plugin API v0.2 / `wasm32-wasip3`)
> **Primary Components:** Telegram Verification Bot ([`internal/bot`](internal/bot)), ORIOKS API Client ([`internal/orioks`](internal/orioks)), Zero-CGO SQLite Persistence ([`internal/storage`](internal/storage)), Internal Loopback Auth HTTP API ([`internal/api`](internal/api)), Modern SLP Status Monitor ([`internal/mcstatus`](internal/mcstatus)), and Server-Side Rust WASM Plugin for Pumpkin ([`plugin/`](plugin/)).

---

## 1. Project Overview & System Architecture

```
+-----------------------------------------------------------------------------------+
|                                 TELEGRAM CLIENT                                   |
+-----------------------------------------------------------------------------------+
                                         │  (Long Polling / FSM / Inline Push 2FA)
                                         ▼
+-----------------------------------------------------------------------------------+
|                       Go Auth Backend (Zero-CGO ARM64)                            |
|                                                                                   |
|  +--------------------+     +---------------------+     +----------------------+  |
|  |    internal/bot    | <-> |   internal/storage  | <-> |   internal/orioks    |  |
|  | (Telebot v3 + Push)|     |  (Pure Go SQLite)   |     |   (Student API v1)   |  |
|  +--------------------+     +---------------------+     +----------------------+  |
|            ▲                           ▲                                          |
|            └───────────┬───────────────┘                                          |
|                        ▼                                                          |
|             +---------------------+     +----------------------+                  |
|             |    internal/api     |     |   internal/mcstatus  |                  |
|             |  (127.0.0.1:8080)   |     | (Modern SLP Poller)  |                  |
|             +---------------------+     +----------------------+                  |
+-----------------------------------------------------------------------------------+
                         ▲
         POST /api/internal/verify
         POST /api/internal/login-request
         GET  /api/internal/login-status/{id}
         (WASI HTTP + X-Internal-Secret)
                         │
+-----------------------------------------------------------------------------------+
|                PUMPKIN MC SERVER (Rust, ARM64 on DietPi RPi 4B)                   |
|                + plugin/ (Rust WASM Component -> wasm32-wasip3)                   |
|                - Pre-auth freeze, strict case check, duplicate session block      |
|                - /auth <token> (manual or client mod) + Telegram Push approval    |
+-----------------------------------------------------------------------------------+
```

### Directory Boundaries
- `cmd/server/main.go` — Go backend entrypoint (config, SQLite, SLP status monitor, Telegram bot, internal HTTP API, graceful shutdown).
- `internal/config/` — 12-Factor environment configuration loader via `godotenv`.
- `internal/storage/` — Pure Go SQLite migrations, WAL tuning, exact-case token verification.
- `internal/bot/` — Telebot handlers, dynamic keyboards, FSM, and Telegram Push login confirmation flow.
- `internal/api/` — Internal HTTP API (`127.0.0.1:8080`) consumed by the Pumpkin WASM plugin over WASI HTTP.
- `internal/orioks/` — HTTP client for ORIOKS API v1 with anti-exhaustion safeguards and strict 401 revocation probe.
- `internal/mojang/` — Advisory Mojang nickname collision check (fail-open).
- `internal/mcstatus/` — Modern Minecraft Server List Ping (SLP) background monitor.
- `internal/i18n/` — Bilingual RU/EN copy.
- `plugin/` — Rust WebAssembly (`wasm32-wasip3`) authentication plugin targeting Pumpkin Plugin API v0.2 (`pumpkin-plugin-api = 0.3.0`).
- `deploy/pumpkin/` — Raspberry Pi 4B / DietPi `pumpkin.toml` template and deployment notes.
- `data/` — Runtime SQLite database (`data/community.db`).

---

## 2. Build Policies & Cross-Compilation

### 2.1. Zero-CGO Mandate for Go Backend (`linux/arm64`)
- **FORBIDDEN:** `github.com/mattn/go-sqlite3` or any CGO dependency.
- **MANDATORY:** `modernc.org/sqlite` (pure Go SQLite).
- Build commands:
```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/server-arm64 ./cmd/server
CGO_ENABLED=0 go build -trimpath -o bin/server ./cmd/server
go test ./...
```

### 2.2. Rust WASM Plugin (`wasm32-wasip3`)
- Pumpkin runs plugins as sandboxed WebAssembly components (Wasmtime + WASI 0.3).
- A single `.wasm` binary built on `x86_64` runs natively on `linux/arm64` (Raspberry Pi 4B) without cross-compilation!
- Build commands:
```bash
cd plugin
cargo test
cargo build --target wasm32-wasip3 --release
```

---

## 3. Storage & SQLite Performance Tuning

Mandatory PRAGMAs in [`internal/storage/storage.go`](internal/storage/storage.go):
```sql
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;
PRAGMA synchronous = NORMAL;
PRAGMA foreign_keys = ON;
```
- `db.SetMaxOpenConns(1)` enforces single-writer discipline.
- Nicknames are unique case-insensitively (`COLLATE NOCASE`), while authentication enforces **exact case matching** so offline UUIDs (`MD5("OfflinePlayer:" + exact_case)`) never split player inventories.
- Auth tokens are validated using `crypto/subtle.ConstantTimeCompare`.

---

## 4. ORIOKS Token Lifecycle & SecOps

- **8-Token Limit Guardrail:** Supports direct 32-char token input to avoid burning student token quota (`HTTP 403`).
- **Ephemeral Credential Scrubbing:** Immediately call `c.Delete()` on messages containing `login:password`. Never log plaintext credentials.
- **Strict Revocation Probe:** On unlink, execute `DELETE /student/tokens/{token}` followed by active `GET /student` probe requiring `401`/`403` before `store.DeleteUser(tgID)`.
- **Anti-Twink Constraint:** Strict `1 ORIOKS ID == 1 Telegram ID == 1 Minecraft Nickname`.

---

## 5. Authentication Protocol (CGNAT / Shared IP Safe)

IP-based auto-login is intentionally omitted by default because students frequently share external IPs (dormitories, campus Wi-Fi, CGNAT).

Two authentication paths work seamlessly side-by-side:
1. **Direct Token (`/auth <token>`):** Works manually or automatically via an optional client-side mod. Intercepted in `PlayerCommandPreprocessEvent` and cancelled before reaching server logs.
2. **Telegram Push 2FA (`[Approve] / [Deny]`):** If the player does not submit `/auth <token>` within ~2 seconds of joining, the plugin requests a Telegram push approval from the Go backend and polls its status. Rate-limited per nickname to prevent notification spam.

### Internal HTTP API (`127.0.0.1:8080`)
All endpoints verify `X-Internal-Secret` when `INTERNAL_API_SECRET` is configured:
- `POST /api/internal/verify` — `{ "minecraft_nick": "...", "auth_token": "..." }`
- `POST /api/internal/login-request` — `{ "minecraft_nick": "...", "ip": "..." }` -> `{ "status": "pending", "request_id": "...", "expires_in": 60 }`
- `GET /api/internal/login-status/{request_id}` — `{ "status": "pending|approved|denied|expired", ... }`

---

## 6. Skins Policy

Custom PNG skin hosting on the Go backend is removed to minimize disk I/O and memory footprint on Raspberry Pi 4B. Players can change skins directly on Pumpkin using a dedicated server-side skin plugin (e.g., `/skin <name>` via PumpkinSkins).

---

## 7. Git & Commit Conventions

Conventional Commits: `<type>(<scope>): <short imperative description>`
- Types: `feat`, `fix`, `perf`, `refactor`, `style`, `security`, `ci`, `docs`, `config`
- Scopes: `bot`, `orioks`, `storage`, `api`, `mcstatus`, `plugin`, `auth`, `deploy`, `config`
