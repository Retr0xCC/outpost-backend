package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/api"
	"github.com/Retr0xCC/outpost-backend/internal/bot"
	"github.com/Retr0xCC/outpost-backend/internal/config"
	"github.com/Retr0xCC/outpost-backend/internal/mcstatus"
	"github.com/Retr0xCC/outpost-backend/internal/storage"
)

func main() {
	log.Println("[INFO] Initializing Pumpkin Community Auth Backend...")

	// 1. Load configuration
	cfg := config.Load()

	// 2. Initialize context for graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// 3. Initialize Zero-CGO SQLite storage
	store, err := storage.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("[FATAL] Failed to initialize storage: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("[ERROR] Error closing database: %v", err)
		}
	}()
	log.Printf("[INFO] SQLite storage connected at %s", cfg.DBPath)

	// 4. Start background Modern SLP server status monitor
	monitor := mcstatus.NewMonitor(cfg.ServerAddress)
	monitor.Start(ctx, cfg.StatusPollInterval)
	log.Printf("[INFO] Minecraft SLP monitor started (address: %s, poll interval: %v)", cfg.ServerAddress, cfg.StatusPollInterval)

	// 5. Initialize in-memory Telegram Push login manager (60s TTL, 20s per-nick cooldown)
	loginManager := api.NewLoginManager(60*time.Second, 20*time.Second)

	// 6. Initialize Telegram bot service
	botService, err := bot.New(cfg, store, monitor, loginManager)
	if err != nil {
		log.Fatalf("[FATAL] Failed to initialize bot: %v", err)
	}

	// 7. Initialize internal HTTP API server for Pumpkin WASM plugin
	apiServer := api.NewServer(cfg.HTTPListenAddr, cfg.InternalAPISecret, store, loginManager, botService)
	if cfg.InternalAPISecret == "" {
		log.Println("[WARN] INTERNAL_API_SECRET is empty; internal HTTP API relies solely on loopback binding")
	}

	// 8. Start HTTP server and Telegram bot polling concurrently
	go func() {
		if err := apiServer.Start(); err != nil {
			log.Printf("[ERROR] Internal HTTP API exited with error: %v", err)
			cancel()
		}
	}()

	go func() {
		log.Println("[INFO] Telegram bot polling started")
		botService.Start()
	}()

	// 9. Wait for shutdown signal
	<-ctx.Done()
	log.Println("[INFO] Shutdown signal received, terminating...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := apiServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("[ERROR] Error shutting down HTTP API: %v", err)
	}

	botService.Stop()
	log.Println("[INFO] Backend stopped cleanly")
}
