package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config represents runtime application configuration.
type Config struct {
	TelegramToken      string
	HTTPListenAddr     string
	InternalAPISecret  string
	DBPath             string
	AppEnv             string
	BrandName          string
	ServerAddress      string
	StatusPollInterval time.Duration
	AdminTelegramIDs   map[int64]struct{}
}

// IsAdmin returns true when the given Telegram user ID is listed in ADMIN_TELEGRAM_IDS.
func (c *Config) IsAdmin(tgID int64) bool {
	if c == nil || len(c.AdminTelegramIDs) == 0 {
		return false
	}
	_, ok := c.AdminTelegramIDs[tgID]
	return ok
}

// ParseAdminIDs parses a comma/space-separated list of numeric Telegram user IDs.
func ParseAdminIDs(raw string) map[int64]struct{} {
	admins := make(map[int64]struct{})
	for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		id, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64)
		if err == nil && id > 0 {
			admins[id] = struct{}{}
		}
	}
	return admins
}

// Load reads configuration from .env file or host environment variables.
func Load() *Config {
	// Attempt to load .env in development mode
	if err := godotenv.Load(); err != nil {
		log.Println("[INFO] No .env file found, using system environment variables")
	}

	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal("[FATAL] TELEGRAM_BOT_TOKEN is required")
	}

	listenAddr := strings.TrimSpace(os.Getenv("HTTP_LISTEN_ADDR"))
	if listenAddr == "" {
		port := strings.TrimSpace(os.Getenv("HTTP_PORT"))
		if port == "" {
			port = "8080"
		}
		listenAddr = "127.0.0.1:" + port
	}

	internalSecret := strings.TrimSpace(os.Getenv("INTERNAL_API_SECRET"))

	dbPath := strings.TrimSpace(os.Getenv("SQLITE_DB_PATH"))
	if dbPath == "" {
		dbPath = "./data/community.db"
	}

	env := strings.TrimSpace(os.Getenv("APP_ENV"))
	if env == "" {
		env = "development"
	}

	brandName := strings.TrimSpace(os.Getenv("SERVER_BRAND_NAME"))
	if brandName == "" {
		brandName = "Outpost Gateway"
	}

	serverAddr := strings.TrimSpace(os.Getenv("MINECRAFT_SERVER_ADDRESS"))
	if serverAddr == "" {
		serverAddr = "127.0.0.1:25565"
	}

	intervalStr := strings.TrimSpace(os.Getenv("STATUS_POLL_INTERVAL"))
	pollInterval := 60 * time.Second
	if intervalStr != "" {
		if parsed, err := time.ParseDuration(intervalStr); err == nil && parsed > 0 {
			pollInterval = parsed
		}
	}

	adminIDs := ParseAdminIDs(os.Getenv("ADMIN_TELEGRAM_IDS"))

	return &Config{
		TelegramToken:      token,
		HTTPListenAddr:     listenAddr,
		InternalAPISecret:  internalSecret,
		DBPath:             dbPath,
		AppEnv:             env,
		BrandName:          brandName,
		ServerAddress:      serverAddr,
		StatusPollInterval: pollInterval,
		AdminTelegramIDs:   adminIDs,
	}
}
