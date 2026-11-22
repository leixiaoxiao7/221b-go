package phase1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

const (
	maxRetries = 3
)

// Worker consumes investigation messages from RabbitMQ.
type Worker struct {
	conn      *amqp.Connection
	channel   *amqp.Channel
	queue     string
	handler   *MessageHandler
	logger    *slog.Logger
	done      chan struct{}
}

// MessageHandler processes investigation messages.
type MessageHandler struct {
	db        *data.Data
	caseRepo  model.BusinessCaseRepo
	tx        postgres.TxManager
	issuer    *authn.DelegationTokenIssuer
	logger    *slog.Logger
}

// NewMessageHandler creates a message handler.
func NewMessageHandler(
	db *data.Data,
	caseRepo model.BusinessCaseRepo,
	tx postgres.TxManager,
	issuer *authn.DelegationTokenIssuer,
	logger *slog.Logger,
) *MessageHandler {
	return &MessageHandler{
		db:       db,
		caseRepo: caseRepo,
		tx:       tx,
		issuer:   issuer,
		logger:   logger,
	}
}

// Handle processes one investigation message.
// Returns (shouldAck, error). If shouldAck is false, message will be nacked and requeued.
func (h *MessageHandler) Handle(ctx context.Context, body []byte) (bool, error) {
	var msg InvestigationMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		// Invalid JSON, ack it to discard
		h.logger.Error("invalid message JSON", slog.String("error", err.Error()))
		return true, fmt.Errorf("invalid JSON: %w", err)
	}

	if msg.CaseID == "" || msg.TenantID == "" {
		// Malformed message, ack to discard
		h.logger.Warn("malformed message, missing case_id or tenant_id", slog.Any("msg", msg))
		return true, errors.New("malformed message")
	}

	// Set RLS and fetch case
	var c *model.BusinessCase
	err := h.tx.InTx(ctx, func(txCtx context.Context) error {
		// Set RLS tenant context
		exec := h.db.GetExecutor(txCtx)
		if err := postgres.SetTenant(txCtx, exec, msg.TenantID); err != nil {
			return fmt.Errorf("set RLS tenant: %w", err)
		}

		// Get case
		var err error
		c, err = h.caseRepo.GetByID(txCtx, msg.CaseID)
		if err != nil {
			if errors.Is(err, errs.ErrCaseNotFound) || errors.Is(err, sql.ErrNoRows) {
				// Case doesn't exist, ack to discard
				h.logger.Warn("case not found", slog.String("case_id", msg.CaseID), slog.String("tenant_id", msg.TenantID))
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("get case: %w", err)
		}

		// If not pending, ack and ignore
		if c.State != "pending" {
			h.logger.Info("case not pending, skipping", slog.String("case_id", c.CaseID), slog.String("state", c.State))
			return nil
		}

		// Transition to running with optimistic lock
		c.State = "running"
		c.UpdatedAt = time.Now().UTC()
		// Note: version is incremented by the repo's Update method

		if err := h.caseRepo.Update(txCtx, c); err != nil {
			return fmt.Errorf("update case: %w", err)
		}

		return nil
	})

	if err != nil {
		if errors.Is(err, errs.ErrCaseNotFound) {
			// Case not found, ack to discard
			return true, err
		}
		// Database error, nack to retry
		h.logger.Error("handle message failed", slog.String("case_id", msg.CaseID), slog.String("error", err.Error()))
		return false, err
	}

	// If case was not pending, we already logged and returned nil
	if c == nil || c.State != "running" {
		return true, nil
	}

	// Sign MCP delegation token (10 minutes)
	token, err := h.issuer.IssueMCPToken(msg.TenantID, msg.CaseID, []string{}, 10*time.Minute)
	if err != nil {
		h.logger.Error("sign MCP token failed", slog.String("case_id", msg.CaseID), slog.String("error", err.Error()))
		return true, fmt.Errorf("sign MCP token: %w", err)
	}

	// Don't log full token
	tokenPrefix := ""
	if len(token) > 10 {
		tokenPrefix = token[:10] + "..."
	}
	h.logger.Info("investigation triggered",
		slog.String("case_id", msg.CaseID),
		slog.String("tenant_id", msg.TenantID),
		slog.String("token_prefix", tokenPrefix),
	)

	return true, nil
}

// NewWorker creates a RabbitMQ worker.
func NewWorker(url, queueName string, handler *MessageHandler, logger *slog.Logger) (*Worker, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	// Declare queue idempotently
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

	// Set prefetch count
	if err := ch.Qos(1, 0, false); err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("set qos: %w", err)
	}

	return &Worker{
		conn:    conn,
		channel: ch,
		queue:   queueName,
		handler: handler,
		logger:  logger,
		done:    make(chan struct{}),
	}, nil
}

// Start begins consuming messages. Blocks until Stop is called or connection closes.
func (w *Worker) Start(ctx context.Context) error {
	msgs, err := w.channel.Consume(
		w.queue,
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

	w.logger.Info("worker started", slog.String("queue", w.queue))

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("worker stopping due to context cancellation")
			return ctx.Err()
		case <-w.done:
			w.logger.Info("worker stopping")
			return nil
		case msg, ok := <-msgs:
			if !ok {
				w.logger.Warn("message channel closed")
				return errors.New("message channel closed")
			}

			shouldAck, err := w.handler.Handle(ctx, msg.Body)
			if shouldAck {
				if err := msg.Ack(false); err != nil {
					w.logger.Error("ack failed", slog.String("error", err.Error()))
				}
			} else {
				// Nack and requeue with limited retries
				requeue := true
				if msg.Headers != nil {
					if retries, ok := msg.Headers["x-retry-count"].(int32); ok && retries >= maxRetries {
						requeue = false
						w.logger.Warn("max retries exceeded, discarding message", slog.Int("retries", int(retries)))
					}
				}
				if err := msg.Nack(false, requeue); err != nil {
					w.logger.Error("nack failed", slog.String("error", err.Error()))
				}
			}

			if err != nil && w.logger != nil {
				w.logger.Error("handle message error", slog.String("error", err.Error()))
			}
		}
	}
}

// Stop stops the worker.
func (w *Worker) Stop() error {
	close(w.done)
	if w.channel != nil {
		w.channel.Close()
	}
	if w.conn != nil {
		return w.conn.Close()
	}
	return nil
}
