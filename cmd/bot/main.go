package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"meow-banall-go/internal/bot"
	"meow-banall-go/internal/config"
	"meow-banall-go/internal/mtproto"
	"meow-banall-go/internal/store"
	"meow-banall-go/internal/tg"
)

func main() {
	cfg := config.Load()
	if cfg.BotToken == "" {
		log.Fatal("BOT_TOKEN is required")
	}

	st := store.New(cfg.MongoURL, cfg.DBName)
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mt := mtproto.New(cfg.APIID, cfg.APIHash, cfg.BotToken)
	mt.Start(ctx)

	client := tg.NewClient(cfg.BotToken)
	me, err := client.GetMe(ctx)
	if err != nil {
		log.Fatalf("getMe failed: %v", err)
	}

	b := bot.New(cfg, client, st, mt, me)
	if err := b.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("bot exited with error: %v", err)
	}
	log.Println("Meow-BanAll stopped gracefully.")
}
