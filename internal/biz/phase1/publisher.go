package phase1

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// InvestigationMessage is the payload sent to RabbitMQ to trigger investigation.
type InvestigationMessage struct {
	CaseID    string    `json:"case_id"`
	TenantID  string    `json:"tenant_id"`
	TriggerAt time.Time `json:"trigger_at"`
}

// Publisher publishes investigation messages to RabbitMQ.
type Publisher interface {
	Publish(ctx context.Context, msg InvestigationMessage) error
	Close() error
}

// RabbitPublisher implements Publisher with RabbitMQ.
type RabbitPublisher struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	queue   string
}

// NewRabbitPublisher creates a RabbitMQ publisher.
// It declares the queue idempotently with durable=true, auto-delete=false.
func NewRabbitPublisher(url, queueName string) (*RabbitPublisher, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	// Declare queue idempotently. Must match any existing queue's parameters.
	_, err = ch.QueueDeclare(
		queueName,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("declare queue %s: %w", queueName, err)
	}

	return &RabbitPublisher{
		conn:    conn,
		channel: ch,
		queue:   queueName,
	}, nil
}

// Publish sends a message to the queue.
func (p *RabbitPublisher) Publish(ctx context.Context, msg InvestigationMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	err = p.channel.PublishWithContext(
		ctx,
		"",      // exchange (use default)
		p.queue, // routing key (queue name)
		false,   // mandatory
		false,   // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("publish to queue %s: %w", p.queue, err)
	}

	return nil
}

// Close closes the channel and connection.
func (p *RabbitPublisher) Close() error {
	if p.channel != nil {
		p.channel.Close()
	}
	if p.conn != nil {
		return p.conn.Close()
	}
	return nil
}

// NoopPublisher is a no-op publisher for testing or when RabbitMQ is disabled.
type NoopPublisher struct{}

func (NoopPublisher) Publish(ctx context.Context, msg InvestigationMessage) error {
	return nil
}

func (NoopPublisher) Close() error {
	return nil
}
