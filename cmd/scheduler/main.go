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

	worker, err := app.NewSchedulerWorker(ctx, cfg)
	if err != nil {
		log.Fatalf("build scheduler worker: %v", err)
	}
	if err := worker.Run(ctx); err != nil {
		log.Fatalf("run scheduler worker: %v", err)
	}
}
