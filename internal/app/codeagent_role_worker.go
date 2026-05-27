package app

import (
	"context"
	"fmt"
	"log"

	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"
	rocketmqrole "genie-edgecloud-platform/internal/queue/rocketmq"
)

type CodeAgentRoleWorker struct {
	role     string
	store    codeagentbus.SessionStore
	consumer *rocketmqrole.RoleConsumer
	cleanup  []func() error
}

func NewCodeAgentRoleWorker(ctx context.Context, cfg config.Config, role string) (*CodeAgentRoleWorker, error) {
	store, cleanup, err := buildStore(ctx, cfg)
	if err != nil {
		return nil, err
	}
	nameservers, err := rocketmqrole.SplitNameServers(cfg.RocketMQNameServers)
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	group := cfg.RocketMQProducerGroup + "-" + role + "-worker"
	consumer, err := rocketmqrole.NewRoleConsumer(nameservers, cfg.RocketMQTopic, group, role, func(ctx context.Context, event codeagentbus.Event) error {
		return codeagentbus.ProjectEvent(ctx, store, event)
	})
	if err != nil {
		cleanupAll(cleanup)
		return nil, err
	}
	cleanup = append(cleanup, consumer.Shutdown)
	return &CodeAgentRoleWorker{
		role:     role,
		store:    store,
		consumer: consumer,
		cleanup:  cleanup,
	}, nil
}

func (w *CodeAgentRoleWorker) Run(ctx context.Context) error {
	defer cleanupAll(w.cleanup)
	log.Printf("codeagent-role-worker starting for role=%s", w.role)
	if err := w.consumer.Start(); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func ValidateCodeAgentRole(role string) error {
	switch role {
	case codeagentbus.RolePlanner, codeagentbus.RoleTester, codeagentbus.RoleReviewer:
		return nil
	default:
		return fmt.Errorf("unsupported code agent worker role: %s", role)
	}
}
