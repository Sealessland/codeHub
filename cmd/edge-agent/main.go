package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/edgeagent"
)

func main() {
	cfg := config.FromAgentEnv()
	runner := edgeagent.NewRunner(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := runner.Run(ctx); err != nil {
		log.Fatalf("run edge-agent: %v", err)
	}
}
