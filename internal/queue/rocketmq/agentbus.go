package rocketmq

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"

	rmclient "github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

type AgentBus struct {
	producer rmclient.Producer
	topic    string
}

func NewAgentBus(cfg config.Config, group string) (*AgentBus, error) {
	nameservers := splitNameservers(cfg.RocketMQNameServers)
	if len(nameservers) == 0 {
		return nil, fmt.Errorf("rocketmq nameservers are not configured")
	}
	if group == "" {
		group = cfg.RocketMQProducerGroup
	}
	p, err := rmclient.NewProducer(
		producer.WithGroupName(group),
		producer.WithNameServer(nameservers),
		producer.WithRetry(2),
	)
	if err != nil {
		return nil, err
	}
	if err := p.Start(); err != nil {
		return nil, err
	}
	return &AgentBus{
		producer: p,
		topic:    cfg.RocketMQTopic,
	}, nil
}

func (b *AgentBus) Publish(ctx context.Context, event codeagentbus.Event) error {
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	if err := codeagentbus.Validate(event); err != nil {
		return err
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	msg := primitive.NewMessage(b.topic, data)
	if event.Role != "" && event.EventType != "" {
		msg.WithTag(event.Role + "." + event.EventType)
	}
	_, err = b.producer.SendSync(ctx, msg)
	return err
}

func (b *AgentBus) Close() error {
	return b.producer.Shutdown()
}

func splitNameservers(raw string) []string {
	parts := strings.Split(raw, ",")
	var result []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}
