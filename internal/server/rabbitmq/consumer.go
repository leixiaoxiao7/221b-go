package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"
)

// TaskHandler interface for handling tasks
type TaskHandler interface {
	HandleTask(ctx context.Context, task *TaskMessage) error
}

// TaskConsumer consumes tasks from RabbitMQ
type TaskConsumer struct {
	conn     *amqp.Connection
	channel  *amqp.Channel
	queue    string
	handler  TaskHandler
	logger   *slog.Logger
}

// NewTaskConsumer creates a new task consumer
func NewTaskConsumer(amqpURL, queueName string, handler TaskHandler, logger *slog.Logger) (*TaskConsumer, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("rabbitmq dial: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("rabbitmq channel: %w", err)
	}

	// Declare queue
	_, err = ch.QueueDeclare(
		queueName,
		true,  // durable
		false, // delete when unused
		false, // exclusive
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("queue declare: %w", err)
	}

	// Set QoS
	err = ch.Qos(
		1,     // prefetch count
		0,     // prefetch size
		false, // global
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("qos: %w", err)
	}

	return &TaskConsumer{
		conn:    conn,
		channel: ch,
		queue:   queueName,
		handler: handler,
		logger:  logger,
	}, nil
}

// Start starts consuming messages
func (c *TaskConsumer) Start(ctx context.Context) error {
	msgs, err := c.channel.Consume(
		c.queue,
		"",    // consumer tag
		false, // auto-ack
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	c.logger.Info("RabbitMQ consumer started", slog.String("queue", c.queue))

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-msgs:
			if !ok {
				return fmt.Errorf("channel closed")
			}

			var task TaskMessage
			if err := json.Unmarshal(msg.Body, &task); err != nil {
				c.logger.Error("unmarshal task failed", slog.String("error", err.Error()))
				msg.Nack(false, false) // Reject message, don't requeue
				continue
			}

			if err := c.handler.HandleTask(ctx, &task); err != nil {
				c.logger.Error("handle task failed", slog.String("error", err.Error()))
				msg.Nack(false, true) // Requeue
			} else {
				c.logger.Info("task processed",
					slog.String("task_type", task.TaskType),
					slog.String("case_id", task.CaseID))
				msg.Ack(false)
			}
		}
	}
}

// Close closes the consumer
func (c *TaskConsumer) Close() error {
	if c.channel != nil {
		c.channel.Close()
	}
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}
