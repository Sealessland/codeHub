package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"genie-edgecloud-platform/internal/app"
	"genie-edgecloud-platform/internal/config"
)

func main() {
	role := os.Getenv("CODEAGENT_ROLE")
	if err := app.ValidateCodeAgentRole(role); err != nil {
		log.Fatalf("invalid role: %v", err)
	}
	cfg := config.FromEnv()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	worker, err := app.NewCodeAgentRoleWorker(ctx, cfg, role)
	if err != nil {
		log.Fatalf("build codeagent-role-worker: %v", err)
	}
	if err := worker.Run(ctx); err != nil {
		log.Fatalf("run codeagent-role-worker: %v", err)
	}
}
