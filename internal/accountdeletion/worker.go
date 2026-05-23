package accountdeletion

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"
)

const (
	eventTypePurgeRequested   = "vihi.user.account_deletion.purge_requested"
	eventTypeCleanupCompleted = "vihi.user.account_deletion.cleanup_completed"
	serviceName               = "search"
)

type Worker struct {
	redis     *redis.Client
	keyPrefix string
	servers   []string
	token     string
	subject   string
	durable   string
	nc        *nats.Conn
	sub       *nats.Subscription
}

func NewWorker(redisClient *redis.Client, keyPrefix string, servers []string, token, subject string) *Worker {
	return &Worker{
		redis:     redisClient,
		keyPrefix: strings.TrimSpace(keyPrefix),
		servers:   servers,
		token:     token,
		subject:   subject,
		durable:   "vihi-search-service-account-deletion",
	}
}

func (w *Worker) Start(ctx context.Context) error {
	if w == nil || w.redis == nil || len(w.servers) == 0 || strings.TrimSpace(w.token) == "" || strings.TrimSpace(w.subject) == "" {
		return nil
	}
	nc, err := nats.Connect(strings.Join(w.servers, ","), nats.Token(w.token), nats.Name("vihi-search-service-account-deletion"))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return fmt.Errorf("jetstream: %w", err)
	}
	sub, err := js.Subscribe(w.subject, func(msg *nats.Msg) {
		if err := w.handleMessage(ctx, js, msg); err != nil {
			slog.Error("account deletion search cleanup failed", "error", err)
			_ = msg.Nak()
			return
		}
		_ = msg.Ack()
	}, nats.Durable(w.durable), nats.ManualAck(), nats.DeliverNew(), nats.AckWait(30*time.Second))
	if err != nil {
		nc.Close()
		return fmt.Errorf("subscribe: %w", err)
	}
	w.nc = nc
	w.sub = sub
	go func() {
		<-ctx.Done()
		w.Stop()
	}()
	return nil
}

func (w *Worker) Stop() {
	if w.sub != nil {
		_ = w.sub.Drain()
	}
	if w.nc != nil {
		w.nc.Close()
	}
}

type cloudEvent struct {
	SpecVersion string          `json:"specversion"`
	Type        string          `json:"type"`
	Source      string          `json:"source"`
	ID          string          `json:"id"`
	Time        time.Time       `json:"time"`
	Data        json.RawMessage `json:"data"`
}

type deletionPayload struct {
	UserID        string `json:"user_id"`
	DeletionJobID string `json:"deletion_job_id"`
}

func (w *Worker) handleMessage(ctx context.Context, js nats.JetStreamContext, msg *nats.Msg) error {
	var envelope cloudEvent
	if err := json.Unmarshal(msg.Data, &envelope); err != nil {
		return fmt.Errorf("unmarshal cloudevent: %w", err)
	}
	if envelope.Type != eventTypePurgeRequested {
		return nil
	}
	var payload deletionPayload
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		return fmt.Errorf("unmarshal deletion payload: %w", err)
	}
	userID, err := uuid.Parse(payload.UserID)
	if err != nil {
		return fmt.Errorf("parse user_id: %w", err)
	}
	jobID, err := uuid.Parse(payload.DeletionJobID)
	if err != nil {
		return fmt.Errorf("parse deletion_job_id: %w", err)
	}
	if err := w.cleanupSearchCaches(ctx); err != nil {
		return err
	}
	return publishCleanupCompleted(ctx, js, w.subject, userID, jobID)
}

func (w *Worker) cleanupSearchCaches(ctx context.Context) error {
	prefix := strings.Trim(w.keyPrefix, ":")
	if prefix == "" {
		prefix = "search-service"
	}
	patterns := []string{
		prefix + ":search:*",
		prefix + ":autocomplete:*",
		prefix + ":analytics:searches:*",
	}
	for _, pattern := range patterns {
		if err := deleteByPattern(ctx, w.redis, pattern); err != nil {
			return err
		}
	}
	return nil
}

func deleteByPattern(ctx context.Context, client *redis.Client, pattern string) error {
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, pattern, 500).Result()
		if err != nil {
			return fmt.Errorf("scan redis keys %q: %w", pattern, err)
		}
		if len(keys) > 0 {
			if err := client.Unlink(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("delete redis keys %q: %w", pattern, err)
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}

func publishCleanupCompleted(ctx context.Context, js nats.JetStreamContext, subject string, userID, jobID uuid.UUID) error {
	eventID := uuid.NewString()
	aggregateKey := "account_deletion:" + jobID.String()
	data, err := json.Marshal(map[string]any{
		"event_id":        eventID,
		"aggregate_key":   aggregateKey,
		"user_id":         userID.String(),
		"deletion_job_id": jobID.String(),
		"service_name":    serviceName,
		"completed_at":    time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return err
	}
	body, err := json.Marshal(cloudEvent{
		SpecVersion: "1.0",
		Type:        eventTypeCleanupCompleted,
		Source:      "/services/search-service",
		ID:          eventID,
		Time:        time.Now().UTC(),
		Data:        data,
	})
	if err != nil {
		return err
	}
	_, err = js.PublishMsg(&nats.Msg{
		Subject: subject,
		Data:    body,
		Header: nats.Header{
			"X-Message-Key": []string{aggregateKey},
			"Nats-Msg-Id":   []string{eventID},
		},
	}, nats.Context(ctx))
	return err
}
