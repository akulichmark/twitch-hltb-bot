// Package config читает настройки бота из переменных окружения и .env.
package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Channel      string
	BotNick      string
	ClientID     string
	ClientSecret string
	OAuthToken   string
	RefreshToken string
	Command      string
	ReconnectSec int
	CacheTTLDays int
	HLTBMinSim   float64
	Ignored      map[string]struct{}
	ManualTimes  string
	AliasesFile  string
	CacheFile    string
}

func Load() Config {
	loadDotEnv()

	channel := normalizeNick(os.Getenv("TWITCH_CHANNEL"))
	botNick := normalizeNick(os.Getenv("TWITCH_BOT_NICK"))
	if botNick == "" {
		botNick = channel
	}

	return Config{
		Channel:      channel,
		BotNick:      botNick,
		ClientID:     strings.TrimSpace(os.Getenv("TWITCH_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("TWITCH_CLIENT_SECRET")),
		OAuthToken:   strings.TrimPrefix(strings.TrimSpace(os.Getenv("TWITCH_OAUTH_TOKEN")), "oauth:"),
		RefreshToken: strings.TrimSpace(os.Getenv("TWITCH_REFRESH_TOKEN")),
		Command:      "!hltb",
		ReconnectSec: envInt("RECONNECT_DELAY_SECONDS", 5),
		CacheTTLDays: envInt("CACHE_TTL_DAYS", 30),
		HLTBMinSim:   0.45,
		Ignored: map[string]struct{}{
			"":                      {},
			"Just Chatting":         {},
			"IRL":                   {},
			"Art":                   {},
			"Music":                 {},
			"Special Events":        {},
			"Talk Shows & Podcasts": {},
			"Games + Demos":         {},
		},
		ManualTimes: existingFile(envOr("MANUAL_TIMES_FILE", "internal/manual/manual_times.json")),
		AliasesFile: existingFile(envOr("ALIASES_FILE", "internal/aliases/aliases.json")),
		CacheFile:   envOr("CACHE_FILE", "cache.db"),
	}
}

func (c Config) IRCToken() string {
	return "oauth:" + c.OAuthToken
}

func loadDotEnv() {
	dir, err := os.Getwd()
	if err != nil {
		_ = godotenv.Load()
		return
	}
	for i := 0; i < 6; i++ {
		path := filepath.Join(dir, ".env")
		if _, err := os.Stat(path); err == nil {
			_ = godotenv.Load(path)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
}

func normalizeNick(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "#")))
}

func existingFile(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}

	dir, err := os.Getwd()
	if err != nil {
		return path
	}
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return path
}

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}
