package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"discord_manager/internal/logging"
	"discord_manager/internal/mockbackend"
)

func main() {
	configPath := flag.String("config", "configs/mock_backend.json", "path to mock backend JSON config")
	flag.Parse()

	cfg, err := mockbackend.LoadConfig(*configPath)
	if err != nil {
		panic(err)
	}

	logger, err := logging.New(cfg.Logging.Directory, cfg.Logging.Debug)
	if err != nil {
		panic(err)
	}

	server := mockbackend.NewServer(cfg, logger)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := server.Run(ctx); err != nil {
		panic(err)
	}
}
