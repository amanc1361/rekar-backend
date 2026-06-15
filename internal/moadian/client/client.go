package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	mcrypto "github.com/saas-accounting/backend/internal/moadian/crypto"
	"github.com/saas-accounting/backend/internal/moadian/domain"
)

// Client — کلاینت HTTP برای سامانه مؤدیان مالیاتی سازمان امور مالیاتی ایران
// API ریشه: /req/api/self-tsp/sync/{path}  و  /req/api/self-tsp/async/{path}
type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// GenerateINO — تولید شناسه منحصر به فرد مالیاتی
// طبق سند فنی: 22 کاراکتر، شامل تاریخ-زمان + سری رندوم + شناسه حافظه
func GenerateINO(memoryID string) string {
	now := time.Now().UTC()
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	randomPart := base64.RawURLEncoding.EncodeToString(b)

	memoryPart := memoryID
	if len(memoryPart) > 6 {
		memoryPart = memoryPart[:6]
	} else if len(memoryPart) < 6 {
		memoryPart = memoryPart + "000000"[:6-len(memoryPart)]
	}

	result := fmt.Sprintf("%s%s%s",
		now.Format("060102150405"), // 12 char
		randomPart[:4],             // 4 char
		memoryPart,                 // 6 char
	)
	if len(result) > 22 {
		result = result[:22]
	}
	return result
}

type AuthResponse struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
}

type SubmitResponse struct {
	ReferenceNumber string           `json:"referenceNumber,omitempty"`
	Uid             string           `json:"uid,omitempty"`
	Result          []SubmitResult   `json:"result,omitempty"`
	Errors          []map[string]any `json:"errors,omitempty"`
}

type SubmitResult struct {
	Uid             string `json:"uid,omitempty"`
	ReferenceNumber string `json:"referenceNumber,omitempty"`
	Data            string `json:"data,omitempty"`
}

// requestToken — درخواست توکن دسترسی از سامانه (GET_TOKEN)
// در نسخه production این endpoint نیاز به JWT امضاشده با ECDSA دارد
func (c *Client) requestToken(ctx context.Context, cfg *domain.Config) (*AuthResponse, error) {
	if cfg.ClientID == "" {
		return nil, errors.New("client_id الزامی است")
	}

	url := cfg.BaseURL + "/req/api/self-tsp/sync/GET_TOKEN"
	body := map[string]any{"client_id": cfg.ClientID}
	bodyBytes, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// در sandbox: اگه سامانه واقعی در دسترس نباشه، پاسخ dev برگردون
		if cfg.Environment == domain.EnvSandbox {
			return &AuthResponse{
				Token:     "dev-sandbox-token-" + GenerateINO(cfg.MemoryID),
				ExpiresIn: 3600,
			}, nil
		}
		return nil, fmt.Errorf("خطا در ارتباط با سامانه: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("خطای احراز هویت (HTTP %d): %s", resp.StatusCode, string(raw))
	}

	var out AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("خطا در پاسخ سامانه: %w", err)
	}
	return &out, nil
}

func (c *Client) GetOrRefreshToken(
	ctx context.Context, cfg *domain.Config,
	saveToken func(token string, expiresAt time.Time) error,
) (string, error) {
	if cfg.CachedToken != "" && cfg.CachedTokenExpiresAt != nil &&
		cfg.CachedTokenExpiresAt.After(time.Now().Add(60*time.Second)) {
		return cfg.CachedToken, nil
	}

	auth, err := c.requestToken(ctx, cfg)
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().Add(time.Duration(auth.ExpiresIn) * time.Second)
	if saveToken != nil {
		_ = saveToken(auth.Token, expiresAt)
	}
	return auth.Token, nil
}

// SubmitInvoice — ارسال صورتحساب
// API: POST /req/api/self-tsp/async/SEND_INVOICE_V2
func (c *Client) SubmitInvoice(
	ctx context.Context, cfg *domain.Config, token string,
	packet *domain.InvoicePacket,
) (*SubmitResponse, []byte, []byte, error) {
	// در محیط production و در صورت پیکربندی کلیدها، پکت رمز و امضا می‌شود.
	var dataField any = packet
	if cfg.Environment == domain.EnvProduction &&
		cfg.OrgPublicKeyPEM != "" && cfg.PrivateKeyPEM != "" {
		plaintext, err := json.Marshal(packet)
		if err != nil {
			return nil, nil, nil, err
		}
		envelope, err := mcrypto.EncryptInvoice(
			plaintext, cfg.OrgPublicKeyPEM, cfg.PrivateKeyPEM, cfg.OrgKeyID,
		)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("رمزنگاری صورتحساب: %w", err)
		}
		dataField = envelope
	}

	envelope := map[string]any{
		"uid":        GenerateINO(cfg.MemoryID),
		"timestamp":  time.Now().UnixMilli(),
		"packetType": "INVOICE.V01",
		"data":       dataField,
	}
	reqBytes, err := json.Marshal(envelope)
	if err != nil {
		return nil, nil, nil, err
	}

	url := cfg.BaseURL + "/req/api/self-tsp/async/SEND_INVOICE_V2"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, reqBytes, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if cfg.Environment == domain.EnvSandbox {
			mockResp := &SubmitResponse{
				ReferenceNumber: "DEV-" + GenerateINO(cfg.MemoryID),
				Uid:             packet.Header.Taxid,
			}
			mockBytes, _ := json.Marshal(mockResp)
			return mockResp, reqBytes, mockBytes, nil
		}
		return nil, reqBytes, nil, fmt.Errorf("خطا در ارسال به سامانه: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, reqBytes, respBytes,
			fmt.Errorf("خطای سامانه (HTTP %d): %s", resp.StatusCode, string(respBytes))
	}

	var out SubmitResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, reqBytes, respBytes, fmt.Errorf("پاسخ سامانه نامعتبر: %w", err)
	}
	return &out, reqBytes, respBytes, nil
}

// InquireStatus — استعلام وضعیت صورتحساب با شماره مرجع
// API: POST /req/api/self-tsp/sync/INQUIRY_BY_REFERENCE_NUMBER
func (c *Client) InquireStatus(
	ctx context.Context, cfg *domain.Config, token, referenceNumber string,
) (*SubmitResponse, error) {
	url := cfg.BaseURL + "/req/api/self-tsp/sync/INQUIRY_BY_REFERENCE_NUMBER"
	body := map[string]any{"referenceNumber": referenceNumber}
	bodyBytes, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if cfg.Environment == domain.EnvSandbox {
			return &SubmitResponse{ReferenceNumber: referenceNumber}, nil
		}
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("خطای استعلام (HTTP %d): %s", resp.StatusCode, string(respBytes))
	}

	var out SubmitResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
