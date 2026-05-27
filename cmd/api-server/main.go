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

	controlPlane, err := app.NewControlPlane(ctx, cfg)
	if err != nil {
		log.Fatalf("build control-plane: %v", err)
	}
	if err := controlPlane.Run(ctx); err != nil {
		log.Fatalf("run control-plane: %v", err)
	}
}
