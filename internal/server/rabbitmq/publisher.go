package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

// TaskMessage represents an investigation task for RabbitMQ.
type TaskMessage struct {
	TaskType  string                 `json:"task_type"`  // "investigation.start"
	TenantID  string                 `json:"tenant_id"`
	CaseID    string                 `json:"case_id"`
	MCPToken  string                 `json:"mcp_token"`
	Payload   map[string]interface{} `json:"payload"`
	CreatedAt string                 `json:"created_at"`
}

// TaskPublisher publishes tasks to RabbitMQ.
type TaskPublisher struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	queue   string
}

// NewTaskPublisher creates a new RabbitMQ task publisher.
func NewTaskPublisher(amqpURL, queueName string) (*TaskPublisher, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("rabbitmq dial: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("rabbitmq channel: %w", err)
	}

	// Declare queue (durable)
	_, err = ch.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("queue declare: %w", err)
	}

	return &TaskPublisher{
		conn:    conn,
		channel: ch,
		queue:   queueName,
	}, nil
}

// PublishTask publishes a task message to the queue.
func (p *TaskPublisher) PublishTask(ctx context.Context, task *TaskMessage) error {
	body, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("marshal task: %w", err)
	}

	err = p.channel.PublishWithContext(
		ctx,
		"",      // exchange
		p.queue, // routing key
		false,   // mandatory
		false,   // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
		},
	)

	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	return nil
}

// Close closes the RabbitMQ connection.
func (p *TaskPublisher) Close() error {
	if p.channel != nil {
		p.channel.Close()
	}
	if p.conn != nil {
		return p.conn.Close()
	}
	return nil
}
