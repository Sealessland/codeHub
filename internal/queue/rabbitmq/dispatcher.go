package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"genie-edgecloud-platform/internal/config"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Dispatcher struct {
	conn        *amqp.Connection
	channel     *amqp.Channel
	taskQueue   string
	cancelQueue string
}

type Message struct {
	TaskID string `json:"task_id"`
}

func NewDispatcher(cfg config.Config) (*Dispatcher, error) {
	conn, err := amqp.Dial(cfg.RabbitMQURL)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}
	channel, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("create channel: %w", err)
	}
	dispatcher := &Dispatcher{
		conn:        conn,
		channel:     channel,
		taskQueue:   cfg.TaskQueueName,
		cancelQueue: cfg.CancelQueueName,
	}
	if err := dispatcher.ensureQueues(); err != nil {
		_ = dispatcher.Close()
		return nil, err
	}
	return dispatcher, nil
}

func (d *Dispatcher) Enqueue(taskID string) error {
	return d.publish(d.taskQueue, Message{TaskID: taskID})
}

func (d *Dispatcher) Cancel(taskID string) error {
	return d.publish(d.cancelQueue, Message{TaskID: taskID})
}

func (d *Dispatcher) Close() error {
	if d.channel != nil {
		_ = d.channel.Close()
	}
	if d.conn != nil {
		return d.conn.Close()
	}
	return nil
}

func (d *Dispatcher) publish(queueName string, message Message) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		lastErr = d.channel.PublishWithContext(ctx, "", queueName, false, false, amqp.Publishing{
			ContentType:  "application/json",
			Body:         payload,
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now().UTC(),
		})
		cancel()
		if lastErr == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	return lastErr
}

func (d *Dispatcher) ensureQueues() error {
	for _, queueName := range []string{d.taskQueue, d.cancelQueue} {
		if _, err := d.channel.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare queue %s: %w", queueName, err)
		}
	}
	return nil
}
