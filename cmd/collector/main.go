package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"discord_manager/internal/app"
)

func main() {
	configPath := flag.String("config", "configs/config.example.json", "path to JSON config")
	flag.Parse()

	application, err := app.New(*configPath)
	if err != nil {
		panic(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := application.Run(ctx); err != nil {
		panic(err)
	}
}
