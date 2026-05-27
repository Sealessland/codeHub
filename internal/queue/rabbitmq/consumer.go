package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"genie-edgecloud-platform/internal/config"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Consumer struct {
	conn        *amqp.Connection
	taskChannel *amqp.Channel
	cancelChan  *amqp.Channel
	cfg         config.Config
}

func NewConsumer(cfg config.Config) (*Consumer, error) {
	conn, err := amqp.Dial(cfg.RabbitMQURL)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}
	taskChannel, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("create task channel: %w", err)
	}
	cancelChannel, err := conn.Channel()
	if err != nil {
		_ = taskChannel.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("create cancel channel: %w", err)
	}
	consumer := &Consumer{
		conn:        conn,
		taskChannel: taskChannel,
		cancelChan:  cancelChannel,
		cfg:         cfg,
	}
	if err := consumer.ensureQueues(); err != nil {
		_ = consumer.Close()
		return nil, err
	}
	return consumer, nil
}

func (c *Consumer) Run(
	ctx context.Context,
	onTask func(context.Context, string) error,
	onCancel func(string),
) error {
	if err := c.taskChannel.Qos(c.cfg.QueuePrefetch, 0, false); err != nil {
		return err
	}
	if err := c.cancelChan.Qos(c.cfg.QueuePrefetch, 0, false); err != nil {
		return err
	}

	taskDeliveries, err := c.taskChannel.Consume(c.cfg.TaskQueueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume task queue: %w", err)
	}
	cancelDeliveries, err := c.cancelChan.Consume(c.cfg.CancelQueueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume cancel queue: %w", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := c.consumeTasks(ctx, taskDeliveries, onTask); err != nil {
			errCh <- err
		}
	}()
	go func() {
		defer wg.Done()
		if err := c.consumeCancels(ctx, cancelDeliveries, onCancel); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		_ = c.Close()
		wg.Wait()
		return nil
	case err := <-errCh:
		_ = c.Close()
		wg.Wait()
		return err
	}
}

func (c *Consumer) Close() error {
	if c.taskChannel != nil {
		_ = c.taskChannel.Close()
	}
	if c.cancelChan != nil {
		_ = c.cancelChan.Close()
	}
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *Consumer) consumeTasks(ctx context.Context, deliveries <-chan amqp.Delivery, onTask func(context.Context, string) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return nil
			}
			var message Message
			if err := json.Unmarshal(delivery.Body, &message); err != nil {
				_ = delivery.Nack(false, false)
				continue
			}
			if err := onTask(ctx, message.TaskID); err != nil {
				_ = delivery.Nack(false, true)
				continue
			}
			_ = delivery.Ack(false)
		}
	}
}

func (c *Consumer) consumeCancels(ctx context.Context, deliveries <-chan amqp.Delivery, onCancel func(string)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return nil
			}
			var message Message
			if err := json.Unmarshal(delivery.Body, &message); err != nil {
				_ = delivery.Nack(false, false)
				continue
			}
			onCancel(message.TaskID)
			_ = delivery.Ack(false)
		}
	}
}

func (c *Consumer) ensureQueues() error {
	for _, channel := range []*amqp.Channel{c.taskChannel, c.cancelChan} {
		if _, err := channel.QueueDeclare(c.cfg.TaskQueueName, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare task queue: %w", err)
		}
		if _, err := channel.QueueDeclare(c.cfg.CancelQueueName, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare cancel queue: %w", err)
		}
	}
	return nil
}
