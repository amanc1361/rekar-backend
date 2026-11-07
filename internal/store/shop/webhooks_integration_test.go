package shop

import (
	"bytes"
	"context"
	"crypto/hmac"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWebhookTransactionalOutboxAndSignedDelivery(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var userID, tenantID uuid.UUID
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'webhook integration', 'x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('وب‌هوک تست', $1, $2) RETURNING id`, "webhook"+uuid.NewString()[:8], userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	if _, err := db.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, is_enabled) VALUES ($1,TRUE) ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
		t.Fatal(err)
	}

	const master = "integration-master-secret-with-enough-entropy"
	svc := NewService(db, master)
	created, err := svc.CreateWebhookEndpoint(ctx, tenantID, userID, CreateWebhookEndpointInput{
		Name: "سایت مستقل", URL: "https://hooks.example.com/rekar", Events: []string{"store.updated"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var ciphertext []byte
	if err := db.QueryRow(ctx, `SELECT secret_ciphertext FROM storefront_webhook_endpoints WHERE id=$1`, created.ID).Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte(created.SigningSecret)) {
		t.Fatal("signing secret must be encrypted at rest")
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET display_name='رویداد webhook' WHERE tenant_id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	deliveries, err := svc.ListWebhookDeliveries(ctx, tenantID, created.ID, 10)
	if err != nil || len(deliveries) != 1 || deliveries[0].Status != "pending" {
		t.Fatalf("deliveries=%+v err=%v", deliveries, err)
	}

	var capturedBody []byte
	var capturedTimestamp, capturedSignature string
	dispatcher := NewWebhookDispatcher(db, master)
	dispatcher.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		capturedTimestamp = req.Header.Get("X-Rekar-Timestamp")
		capturedSignature = req.Header.Get("X-Rekar-Signature")
		if req.Header.Get("X-Rekar-Event") != "store.updated" || req.Header.Get("X-Rekar-Delivery") == "" {
			t.Fatalf("missing webhook headers: %v", req.Header)
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}
	job, err := dispatcher.claim(ctx)
	if err != nil || job == nil {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	dispatcher.deliver(ctx, job)
	wantSignature := webhookSignature(created.SigningSecret, capturedTimestamp, capturedBody)
	if !hmac.Equal([]byte(capturedSignature), []byte(wantSignature)) {
		t.Fatalf("signature=%q want=%q", capturedSignature, wantSignature)
	}
	deliveries, err = svc.ListWebhookDeliveries(ctx, tenantID, created.ID, 10)
	if err != nil || len(deliveries) != 1 || deliveries[0].Status != "succeeded" || deliveries[0].Attempts != 1 || deliveries[0].ResponseCode == nil || *deliveries[0].ResponseCode != 204 {
		t.Fatalf("delivered=%+v err=%v", deliveries, err)
	}
	endpoints, err := svc.ListWebhookEndpoints(ctx, tenantID)
	if err != nil || len(endpoints) != 1 || endpoints[0].LastSuccessAt == nil || endpoints[0].ConsecutiveFailures != 0 {
		t.Fatalf("endpoints=%+v err=%v", endpoints, err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET display_name='رویداد ناموفق' WHERE tenant_id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	dispatcher.client = &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}
	failedJob, err := dispatcher.claim(ctx)
	if err != nil || failedJob == nil {
		t.Fatalf("failed job=%+v err=%v", failedJob, err)
	}
	dispatcher.deliver(ctx, failedJob)
	var status string
	var attempts int
	if err := db.QueryRow(ctx, `SELECT status, attempts FROM storefront_webhook_deliveries WHERE id=$1`, failedJob.ID).Scan(&status, &attempts); err != nil || status != "pending" || attempts != 1 {
		t.Fatalf("first failure status=%s attempts=%d err=%v", status, attempts, err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_webhook_deliveries SET attempts=7, next_attempt_at=NOW() WHERE id=$1`, failedJob.ID); err != nil {
		t.Fatal(err)
	}
	failedJob, err = dispatcher.claim(ctx)
	if err != nil || failedJob == nil || failedJob.Attempts != 8 {
		t.Fatalf("final job=%+v err=%v", failedJob, err)
	}
	dispatcher.deliver(ctx, failedJob)
	if err := db.QueryRow(ctx, `SELECT status, attempts FROM storefront_webhook_deliveries WHERE id=$1`, failedJob.ID).Scan(&status, &attempts); err != nil || status != "dead" || attempts != 8 {
		t.Fatalf("final failure status=%s attempts=%d err=%v", status, attempts, err)
	}
	if err := svc.RetryWebhookDelivery(ctx, tenantID, failedJob.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT status, attempts FROM storefront_webhook_deliveries WHERE id=$1`, failedJob.ID).Scan(&status, &attempts); err != nil || status != "pending" || attempts != 0 {
		t.Fatalf("manual retry status=%s attempts=%d err=%v", status, attempts, err)
	}
}
