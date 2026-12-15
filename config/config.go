package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Telegram struct {
		BotToken string
		Admins   []string
		Language string
	}
	Redis struct {
		Host     string
		Port     string
		Password string
		DB       int
	}
	TriggerWords []string
}

func splitNonEmpty(value string) []string {
	items := make([]string, 0)
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func LoadFromEnv() (*Config, error) {
	cfg := &Config{}

	cfg.Telegram.BotToken = strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if cfg.Telegram.BotToken == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN environment variable is required")
	}

	cfg.Telegram.Admins = splitNonEmpty(os.Getenv("TELEGRAM_ADMINS"))

	cfg.Telegram.Language = strings.ToLower(strings.TrimSpace(os.Getenv("BOT_LANGUAGE")))
	if cfg.Telegram.Language == "" {
		cfg.Telegram.Language = "ru"
	}
	if cfg.Telegram.Language != "ru" && cfg.Telegram.Language != "en" {
		return nil, fmt.Errorf("BOT_LANGUAGE must be ru or en, got %q", os.Getenv("BOT_LANGUAGE"))
	}

	cfg.Redis.Host = strings.TrimSpace(os.Getenv("REDIS_HOST"))
	if cfg.Redis.Host == "" {
		cfg.Redis.Host = "localhost"
	}

	cfg.Redis.Port = strings.TrimSpace(os.Getenv("REDIS_PORT"))
	if cfg.Redis.Port == "" {
		cfg.Redis.Port = "6379"
	}

	cfg.Redis.Password = os.Getenv("REDIS_PASSWORD")

	dbStr := strings.TrimSpace(os.Getenv("REDIS_DB"))
	if dbStr != "" {
		db, err := strconv.Atoi(dbStr)
		if err != nil || db < 0 {
			return nil, fmt.Errorf("REDIS_DB must be a non-negative integer, got %q", dbStr)
		}
		cfg.Redis.DB = db
	}

	cfg.TriggerWords = splitNonEmpty(os.Getenv("TRIGGER_WORDS"))

	return cfg, nil
}
