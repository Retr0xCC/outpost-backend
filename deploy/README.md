# Deployment Guide: Raspberry Pi 4B (DietPi ARM64)

## 1. Build Artifacts

### Go Auth Backend (Zero-CGO static `linux/arm64`)
```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/server-arm64 ./cmd/server
```

### Rust WASM Plugin for Pumpkin (`wasm32-wasip3`)
The resulting `.wasm` component is architecture-independent — build on `x86_64` and copy straight to Raspberry Pi 4B:
```bash
cd plugin
cargo test
cargo build --target wasm32-wasip3 --release
# Output: plugin/target/wasm32-wasip3/release/outpost_auth_pumpkin.wasm
```

## 2. Configure Shared Secret

Generate a random shared secret:
```bash
openssl rand -hex 24
```

1. Put it in the Go backend `.env` as `INTERNAL_API_SECRET=<secret>` with `HTTP_LISTEN_ADDR=127.0.0.1:8080`.
2. Put the exact same value in `<pumpkin_dir>/plugins/data/outpost-auth/config.toml` under `internal_secret = "<secret>"`.

## 3. Install Pumpkin Plugin & Config

1. Copy `outpost_auth_pumpkin.wasm` into `<pumpkin_dir>/plugins/`.
2. Merge [`deploy/pumpkin/pumpkin.toml`](pumpkin.toml) into `<pumpkin_dir>/pumpkin.toml`.
3. Optional skins without backend load: install a server-side Pumpkin skin plugin (e.g., PumpkinSkins for `/skin <name>`).

## 4. Run Both Services on DietPi

Start the Go backend first (binds `127.0.0.1:8080` + Telegram long-polling), then start the Pumpkin binary. Both services communicate strictly over loopback `127.0.0.1:8080`.
