package shop

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxWebhookAttempts = 8

type webhookJob struct {
	ID               uuid.UUID
	EndpointID       uuid.UUID
	URL              string
	SecretCiphertext []byte
	ChangeVersion    int64
	EventType        string
	ResourceType     string
	ResourceID       string
	OccurredAt       time.Time
	Attempts         int
}

type webhookPayload struct {
	ID        uuid.UUID `json:"id"`
	Event     string    `json:"event"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Data      struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"data"`
}

type WebhookDispatcher struct {
	db      *pgxpool.Pool
	secrets *webhookSecretBox
	client  *http.Client
	wg      sync.WaitGroup
}

func NewWebhookDispatcher(db *pgxpool.Pool, masterSecret string) *WebhookDispatcher {
	return &WebhookDispatcher{db: db, secrets: newWebhookSecretBox(masterSecret), client: safeWebhookHTTPClient()}
}

func (d *WebhookDispatcher) Start(ctx context.Context) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.loop(ctx)
	}()
}

func (d *WebhookDispatcher) Wait() { d.wg.Wait() }

func (d *WebhookDispatcher) loop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	cleanup := time.NewTicker(time.Hour)
	defer ticker.Stop()
	defer cleanup.Stop()
	_, _ = d.db.Exec(ctx, `UPDATE storefront_webhook_deliveries SET status='pending', next_attempt_at=NOW(), updated_at=NOW()
		WHERE status='delivering' AND updated_at < NOW() - INTERVAL '5 minutes'`)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.dispatchBatch(ctx)
		case <-cleanup.C:
			_, _ = d.db.Exec(ctx, `DELETE FROM storefront_webhook_deliveries
				WHERE (status='succeeded' AND updated_at < NOW() - INTERVAL '7 days')
				   OR (status='dead' AND updated_at < NOW() - INTERVAL '30 days')`)
		}
	}
}

func (d *WebhookDispatcher) dispatchBatch(ctx context.Context) {
	jobs := make([]*webhookJob, 0, 20)
	for len(jobs) < cap(jobs) {
		job, err := d.claim(ctx)
		if err != nil {
			slog.Error("storefront webhook claim failed", "error", err)
			break
		}
		if job == nil {
			break
		}
		jobs = append(jobs, job)
	}
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 5)
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		semaphore <- struct{}{}
		wg.Add(1)
		go func(job *webhookJob) {
			defer wg.Done()
			defer func() { <-semaphore }()
			d.deliver(ctx, job)
		}(job)
	}
	wg.Wait()
	if ctx.Err() != nil && len(jobs) > 0 {
		ids := make([]uuid.UUID, 0, len(jobs))
		for _, job := range jobs {
			ids = append(ids, job.ID)
		}
		persistCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = d.db.Exec(persistCtx, `UPDATE storefront_webhook_deliveries SET status='pending', next_attempt_at=NOW(), updated_at=NOW()
			WHERE id=ANY($1) AND status='delivering'`, ids)
	}
}

func (d *WebhookDispatcher) claim(ctx context.Context) (*webhookJob, error) {
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	job := &webhookJob{}
	err = tx.QueryRow(ctx, `SELECT d.id, d.endpoint_id, e.url, e.secret_ciphertext, d.change_version,
		d.event_type, d.resource_type, d.resource_id, d.occurred_at, d.attempts
		FROM storefront_webhook_deliveries d
		JOIN storefront_webhook_endpoints e ON e.id=d.endpoint_id
		WHERE d.status='pending' AND d.next_attempt_at <= NOW() AND e.is_active
		ORDER BY d.next_attempt_at, d.created_at
		FOR UPDATE OF d SKIP LOCKED LIMIT 1`).Scan(&job.ID, &job.EndpointID, &job.URL, &job.SecretCiphertext,
		&job.ChangeVersion, &job.EventType, &job.ResourceType, &job.ResourceID, &job.OccurredAt, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job.Attempts++
	if _, err := tx.Exec(ctx, `UPDATE storefront_webhook_deliveries SET status='delivering', attempts=$2, updated_at=NOW() WHERE id=$1`, job.ID, job.Attempts); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return job, nil
}

func (d *WebhookDispatcher) deliver(ctx context.Context, job *webhookJob) {
	secret, err := d.secrets.open(job.SecretCiphertext)
	if err != nil {
		d.fail(ctx, job, 0, "webhook signing secret could not be decrypted", true)
		return
	}
	payload := webhookPayload{ID: job.ID, Event: job.EventType, Version: job.ChangeVersion, CreatedAt: job.OccurredAt}
	payload.Data.Type, payload.Data.ID = job.ResourceType, job.ResourceID
	body, err := json.Marshal(payload)
	if err != nil {
		d.fail(ctx, job, 0, "webhook payload could not be encoded", true)
		return
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, job.URL, bytes.NewReader(body))
	if err != nil {
		d.fail(ctx, job, 0, "webhook request could not be created", true)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Rekar-Webhook/1.0")
	req.Header.Set("X-Rekar-Event", job.EventType)
	req.Header.Set("X-Rekar-Delivery", job.ID.String())
	req.Header.Set("X-Rekar-Timestamp", timestamp)
	req.Header.Set("X-Rekar-Signature", webhookSignature(secret, timestamp, body))
	resp, err := d.client.Do(req)
	if err != nil {
		d.fail(ctx, job, 0, truncateWebhookError(err.Error()), false)
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		d.fail(ctx, job, resp.StatusCode, fmt.Sprintf("HTTP %d", resp.StatusCode), false)
		return
	}
	_, err = d.db.Exec(ctx, `WITH done AS (
		UPDATE storefront_webhook_deliveries SET status='succeeded', response_code=$2, last_error='', updated_at=NOW()
		WHERE id=$1 RETURNING endpoint_id)
		UPDATE storefront_webhook_endpoints e SET last_success_at=NOW(), consecutive_failures=0, updated_at=NOW()
		FROM done WHERE e.id=done.endpoint_id`, job.ID, resp.StatusCode)
	if err != nil {
		slog.Error("storefront webhook success persistence failed", "delivery_id", job.ID, "error", err)
	}
}

func (d *WebhookDispatcher) fail(ctx context.Context, job *webhookJob, responseCode int, message string, permanent bool) {
	dead := permanent || job.Attempts >= maxWebhookAttempts
	status := "pending"
	if dead {
		status = "dead"
	}
	next := time.Now().Add(webhookRetryDelay(job.Attempts))
	var code *int
	if responseCode > 0 {
		code = &responseCode
	}
	_, err := d.db.Exec(ctx, `WITH failed AS (
		UPDATE storefront_webhook_deliveries SET status=$2, response_code=$3, last_error=$4, next_attempt_at=$5, updated_at=NOW()
		WHERE id=$1 RETURNING endpoint_id)
		UPDATE storefront_webhook_endpoints e SET last_failure_at=NOW(), consecutive_failures=consecutive_failures+1, updated_at=NOW()
		FROM failed WHERE e.id=failed.endpoint_id`, job.ID, status, code, truncateWebhookError(message), next)
	if err != nil {
		slog.Error("storefront webhook failure persistence failed", "delivery_id", job.ID, "error", err)
	}
}

func webhookRetryDelay(attempt int) time.Duration {
	delays := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour}
	if attempt <= 0 {
		return delays[0]
	}
	if attempt > len(delays) {
		return delays[len(delays)-1]
	}
	return delays[attempt-1]
}

func webhookSignature(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func truncateWebhookError(message string) string {
	message = strings.TrimSpace(message)
	if len(message) > 500 {
		return message[:500]
	}
	return message
}

func safeWebhookHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, errors.New("invalid webhook destination")
			}
			addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(addresses) == 0 {
				return nil, errors.New("webhook destination could not be resolved")
			}
			for _, resolved := range addresses {
				if webhookPublicIP(resolved.IP) {
					return dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
				}
			}
			return nil, errors.New("webhook destination is not public")
		},
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 5 * time.Second,
		IdleConnTimeout:     30 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func webhookPublicIP(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return !cgnat.Contains(ip)
}
