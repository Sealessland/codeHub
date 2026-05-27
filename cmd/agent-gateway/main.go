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

	gateway, err := app.NewAgentGateway(ctx, cfg)
	if err != nil {
		log.Fatalf("build agent-gateway: %v", err)
	}
	if err := gateway.Run(ctx); err != nil {
		log.Fatalf("run agent-gateway: %v", err)
	}
}
