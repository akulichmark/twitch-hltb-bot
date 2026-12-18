package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"twitch-hltb-bot/internal/bot"
	"twitch-hltb-bot/internal/config"
	"twitch-hltb-bot/internal/lookup"
	"twitch-hltb-bot/internal/twitch"
)

func main() {
	log.SetFlags(log.LstdFlags)
	cfg := config.Load()
	if cfg.Channel == "" || cfg.ClientID == "" || cfg.OAuthToken == "" {
		log.Fatal("Заполни TWITCH_CHANNEL, TWITCH_CLIENT_ID и TWITCH_OAUTH_TOKEN в .env")
	}

	lookupService, err := lookup.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer lookupService.Close()

	app := bot.New(cfg, twitch.NewAPI(&cfg), lookupService)

	if len(os.Args) > 1 && os.Args[1] == "-check" {
		query := strings.TrimSpace(strings.Join(os.Args[2:], " "))
		if err := app.CheckOnce(query); err != nil {
			log.Fatal(err)
		}
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := lookupService.Cleanup(ctx); err != nil {
		log.Printf("Очистка кэша: %v", err)
	}
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := lookupService.Cleanup(ctx); err != nil {
					log.Printf("Очистка кэша: %v", err)
				}
			}
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
