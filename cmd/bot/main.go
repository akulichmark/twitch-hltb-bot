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

	api := twitch.NewAPI(&cfg)
	lookupService.UseAPI(api)
	app := bot.New(cfg, api, lookupService)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := lookupService.RefreshTopGames(ctx); err != nil {
		log.Printf("Топ игр Twitch: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "-check" {
		query := strings.TrimSpace(strings.Join(os.Args[2:], " "))
		if err := app.CheckOnce(query); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := lookupService.Cleanup(ctx); err != nil {
		log.Printf("Очистка кэша: %v", err)
	}
	go func() {
		cleanupTicker := time.NewTicker(1 * time.Hour)
		titlesTicker := time.NewTicker(24 * time.Hour)
		defer cleanupTicker.Stop()
		defer titlesTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-cleanupTicker.C:
				if err := lookupService.Cleanup(ctx); err != nil {
					log.Printf("Очистка кэша: %v", err)
				}
			case <-titlesTicker.C:
				if err := lookupService.RefreshTopGames(ctx); err != nil {
					log.Printf("Топ игр Twitch: %v", err)
				}
			}
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
