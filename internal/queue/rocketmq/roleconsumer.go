package rocketmq

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"genie-edgecloud-platform/internal/codeagentbus"

	rmclient "github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
)

type RoleConsumer struct {
	consumer rmclient.PushConsumer
	topic    string
	role     string
}

func NewRoleConsumer(nameservers []string, topic, group, role string, handler func(context.Context, codeagentbus.Event) error) (*RoleConsumer, error) {
	c, err := rmclient.NewPushConsumer(
		consumer.WithGroupName(group),
		consumer.WithNsResolver(primitive.NewPassthroughResolver(nameservers)),
	)
	if err != nil {
		return nil, err
	}
	expression, err := roleTagExpression(role)
	if err != nil {
		return nil, err
	}
	selector := consumer.MessageSelector{
		Type:       consumer.TAG,
		Expression: expression,
	}
	if err := c.Subscribe(topic, selector, func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
		for _, msg := range msgs {
			var event codeagentbus.Event
			if err := json.Unmarshal(msg.Body, &event); err != nil {
				return consumer.ConsumeSuccess, nil
			}
			if err := handler(ctx, event); err != nil {
				return consumer.ConsumeRetryLater, err
			}
		}
		return consumer.ConsumeSuccess, nil
	}); err != nil {
		return nil, err
	}
	return &RoleConsumer{
		consumer: c,
		topic:    topic,
		role:     role,
	}, nil
}

func roleTagExpression(role string) (string, error) {
	events, err := codeagentbus.AllowedEventsForRole(role)
	if err != nil {
		return "", err
	}
	tags := make([]string, 0, len(events))
	for _, eventType := range events {
		tags = append(tags, role+"."+eventType)
	}
	return strings.Join(tags, " || "), nil
}

func (c *RoleConsumer) Start() error {
	return c.consumer.Start()
}

func (c *RoleConsumer) Shutdown() error {
	return c.consumer.Shutdown()
}

func SplitNameServers(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	var result []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("rocketmq nameservers are not configured")
	}
	return result, nil
}
