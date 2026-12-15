package config

import (
	"reflect"
	"testing"
)

func setBaseEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("TELEGRAM_BOT_TOKEN", "test-token")
	t.Setenv("TELEGRAM_ADMINS", "")
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("REDIS_DB", "")
	t.Setenv("TRIGGER_WORDS", "")
	t.Setenv("BOT_LANGUAGE", "")
}

func TestLoadFromEnvRejectsInvalidRedisDB(t *testing.T) {
	for _, value := range []string{"not-a-number", "-1", "1.5"} {
		t.Run(value, func(t *testing.T) {
			setBaseEnvironment(t)
			t.Setenv("REDIS_DB", value)
			if _, err := LoadFromEnv(); err == nil {
				t.Fatalf("REDIS_DB=%q was accepted", value)
			}
		})
	}
}

func TestLoadFromEnvFiltersEmptyListValues(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("TELEGRAM_ADMINS", " admin, ,@second,,")
	t.Setenv("TRIGGER_WORDS", ",one,, two ,")
	t.Setenv("REDIS_DB", " 2 ")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Redis.DB != 2 {
		t.Fatalf("Redis DB: got %d, want 2", cfg.Redis.DB)
	}
	if want := []string{"admin", "@second"}; !reflect.DeepEqual(cfg.Telegram.Admins, want) {
		t.Fatalf("admins: got %v, want %v", cfg.Telegram.Admins, want)
	}
	if want := []string{"one", "two"}; !reflect.DeepEqual(cfg.TriggerWords, want) {
		t.Fatalf("trigger words: got %v, want %v", cfg.TriggerWords, want)
	}
}

func TestLoadFromEnvRequiresToken(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("TELEGRAM_BOT_TOKEN", "  ")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("empty Telegram token was accepted")
	}
}

func TestLoadFromEnvLanguage(t *testing.T) {
	for input, expected := range map[string]string{
		"":     "ru",
		"ru":   "ru",
		" EN ": "en",
	} {
		t.Run(input, func(t *testing.T) {
			setBaseEnvironment(t)
			t.Setenv("BOT_LANGUAGE", input)
			cfg, err := LoadFromEnv()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Telegram.Language != expected {
				t.Fatalf("language: got %q, want %q", cfg.Telegram.Language, expected)
			}
		})
	}
}

func TestLoadFromEnvRejectsUnsupportedLanguage(t *testing.T) {
	setBaseEnvironment(t)
	t.Setenv("BOT_LANGUAGE", "de")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("unsupported BOT_LANGUAGE was accepted")
	}
}
