package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"genie-edgecloud-platform/internal/app"
	"genie-edgecloud-platform/internal/config"
)

func main() {
	cfg := config.FromEnv()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.RunMigrations(ctx, cfg); err != nil {
		log.Fatalf("run migrations: %v", err)
	}
	log.Println("migrations applied successfully")
}
