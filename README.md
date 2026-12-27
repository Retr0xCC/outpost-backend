<div align="center">

# outpost-backend

Шлюз авторизации на Go (Telegram Push 2FA, МИЭТ ОРИОКС, ЦУ, инвайты и админ-панель) и WASM-плагин на Rust для **Pumpkin MC** на Raspberry Pi 4B.

[![CI](https://github.com/Retr0xCC/outpost-backend/actions/workflows/ci.yml/badge.svg)](https://github.com/Retr0xCC/outpost-backend/actions/workflows/ci.yml)
[![Release](https://github.com/Retr0xCC/outpost-backend/actions/workflows/release.yml/badge.svg)](https://github.com/Retr0xCC/outpost-backend/actions/workflows/release.yml)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8.svg?logo=go&logoColor=white)](https://go.dev/)
[![Rust WASM](https://img.shields.io/badge/Rust-wasm32--wasip3-DEA584.svg?logo=rust&logoColor=white)](https://www.rust-lang.org/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)

[English](docs/en/README.md) • [Быстрый старт](#быстрый-старт) • [Архитектура](#архитектура) • [Codeberg](https://codeberg.org/Retr0xCC/outpost-backend) • [GitHub](https://github.com/Retr0xCC/outpost-backend)

</div>

## Зачем

**outpost-backend** обеспечивает серверную авторизацию, верификацию студентов и цветные теги принадлежности для offline-сервера [Pumpkin MC](https://github.com/Pumpkin-MC/Pumpkin) — без тяжёлой JVM и внешних СУБД:

- **Несколько провайдеров верификации (без хранения вузовских секретов):**
  - **МИЭТ (ОРИОКС):** одноразовая проверка по `логин:пароль` (временный токен сразу отзывается с повторами и активной проверкой `401`, никогда не сохраняется в SQLite) либо по существующему 32-символьному токену.
  - **Центральный университет (ЦУ LMS):** одноразовая проверка по `bff.cookie` через `/api/micro-lms/students/me` (сообщение удаляется, cookie не сохраняется).
  - **Одноразовые инвайт-коды:** генерация и управление через встроенную Telegram-панель `/admin` (`OUTPOST-XXXX-XXXX`).
- **Двойной вход в игре (безопасно для CGNAT и общих IP):** интерактивный Telegram Push 2FA (`[✅ Войти] / [❌ Отклонить] / [📌 Запомнить IP на 24ч]`) и классический `/auth <token>` (перехватывается до попадания в логи сервера).
- **Антиспам и безопасность:** 10-минутная блокировка пары `(ник, IP)` при отклонении пуша, прогрессивный backoff при спаме, отключение Push-входа в `/profile`, строгая проверка регистра ника и SQLite в режиме WAL на чистом Go (`modernc.org/sqlite`, без C-зависимостей / CGO).
- **Цветные теги групп:** автоматическое оформление в Tab-листе, чате и над головой игрока через WASM-компонент `outpost-auth-pumpkin` (`wasm32-wasip3`).

## Архитектура

- `cmd/server/` и `internal/` — статический Go-бэкенд без CGO (`linux/arm64` и `linux/amd64`): Telegram-бот (`telebot.v3`), внутренний loopback HTTP API (`127.0.0.1:8585` + `X-Internal-Secret`), SQLite-хранилище, клиенты ОРИОКС и ЦУ LMS, мониторинг статуса сервера (Modern SLP).
- `plugin/` — плагин на Rust WebAssembly (`wasm32-wasip3`) под Pumpkin Plugin API v0.2 (`pumpkin-plugin-api = 0.3.0`).
- `Dockerfile` — многоступенчатый минимальный образ `FROM scratch` (`linux/amd64`, `linux/arm64`), содержащий `/usr/local/bin/outpost-auth` и `/opt/outpost/outpost_auth_pumpkin.wasm`.

## Быстрый старт

### Локальная сборка и тесты

```bash
# Проверка Go-бэкенда и кросс-компиляция под ARM64 (Raspberry Pi)
go vet ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/server-arm64 ./cmd/server

# Тесты и релизная сборка Rust WASM-плагина
cd plugin
cargo test --locked
cargo build --target wasm32-wasip3 --release --locked
```

### Конфигурация

Скопируйте `.env.example` в `.env` и заполните `TELEGRAM_BOT_TOKEN`, `INTERNAL_API_SECRET`, `MINECRAFT_SERVER_ADDRESS` и `ADMIN_TELEGRAM_IDS`.

### Образ контейнера (GHCR) и релизы

При пуше тега (`v*`) или ручном запуске workflow публикуются:
- Мультиархитектурный OCI-образ: `ghcr.io/retr0xcc/outpost-backend:latest` (`linux/amd64`, `linux/arm64`)
- Бинарники GitHub Releases: `outpost-auth-linux-arm64`, `outpost-auth-linux-amd64`, `outpost_auth_pumpkin.wasm`, `SHA256SUMS.txt`

## Лицензия

Распространяется под лицензией [GNU Affero General Public License v3.0](LICENSE) (`AGPL-3.0-only`).
