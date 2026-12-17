package utils

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"pengi-med-saas/core/config"
	"strings"
	"time"
)

type DlocalClient struct {
	httpClient *http.Client
	baseURL    string
	apiKey     string
	apiSecret  string
}

type DlocalCreatePaymentRequest struct {
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	OrderID         string  `json:"order_id"`
	Description     string  `json:"description"`
	NotificationURL string  `json:"notification_url"`
	SuccessURL      string  `json:"success_url"`
}

type DlocalCreatePaymentResponse struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	CheckoutURL string `json:"checkout_url"`
	RedirectURL string `json:"redirect_url"`
}

// URL returns whichever checkout URL field dlocal populated.
func (r *DlocalCreatePaymentResponse) URL() string {
	if r.CheckoutURL != "" {
		return r.CheckoutURL
	}
	return r.RedirectURL
}

func NewDlocalClient() *DlocalClient {
	cfg := config.Get()
	baseURL := "https://api-sbx.dlocalgo.com/v1"
	if cfg.DLocalEnv == "production" {
		baseURL = "https://api.dlocalgo.com/v1"
	}
	return NewDlocalClientWith(baseURL, cfg.DLocalAPIKey, cfg.DLocalSecret)
}

// NewDlocalClientWith builds a client for an explicit base URL and credentials
// (tests point it at an httptest server).
func NewDlocalClientWith(baseURL, apiKey, apiSecret string) *DlocalClient {
	return &DlocalClient{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    baseURL,
		apiKey:     apiKey,
		apiSecret:  apiSecret,
	}
}

// DlocalPayment is the part of a dLocal Go payment we read back to learn its
// status. Status is PENDING, PAID, REJECTED, CANCELLED or EXPIRED
// (https://docs.dlocalgo.com/integration-api/api-reference/payments/payment-statuses.md).
type DlocalPayment struct {
	ID       string  `json:"id"`
	Status   string  `json:"status"`
	OrderID  string  `json:"order_id"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// GetPayment reads a payment from dLocal Go (GET /payments/:payment_id). It is
// the only source we trust for a payment's status: neither the browser coming
// back from checkout nor the notification body says whether it was paid.
func (c *DlocalClient) GetPayment(paymentID string) (*DlocalPayment, error) {
	if paymentID == "" {
		return nil, fmt.Errorf("dlocal: empty payment id")
	}
	if c.apiKey == "" || c.apiSecret == "" {
		return nil, fmt.Errorf("dlocal: DLOCAL_API_KEY / DLOCAL_SECRET not configured")
	}
	httpReq, err := http.NewRequest(http.MethodGet, c.baseURL+"/payments/"+url.PathEscape(paymentID), nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s:%s", c.apiKey, c.apiSecret))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("dlocal API error: status %d — body: %s", resp.StatusCode, rawBody)
	}

	var result DlocalPayment
	if err := json.Unmarshal(rawBody, &result); err != nil {
		return nil, err
	}
	if result.Status == "" {
		return nil, fmt.Errorf("dlocal response missing status — body: %s", rawBody)
	}
	return &result, nil
}

// NotificationConfigured reports whether notifications can be verified: the
// signature needs both the API key and the secret key.
func (c *DlocalClient) NotificationConfigured() bool {
	return c.apiKey != "" && c.apiSecret != ""
}

// VerifyNotificationSignature checks the Authorization header of a dLocal Go
// notification: "V2-HMAC-SHA256, Signature: <hex>", where the signature is
// HMAC-SHA256(key = secret key, message = API key + raw body)
// (https://docs.dlocalgo.com/integration-api/get-started/notifications.md).
// Without credentials it always fails: an empty secret would let anyone sign.
func (c *DlocalClient) VerifyNotificationSignature(authorization string, body []byte) bool {
	if !c.NotificationConfigured() {
		return false
	}
	_, sig, found := strings.Cut(authorization, "Signature:")
	if !found {
		return false
	}
	received, err := hex.DecodeString(strings.TrimSpace(sig))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(c.apiSecret))
	mac.Write([]byte(c.apiKey))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), received)
}

func (c *DlocalClient) CreatePayment(req DlocalCreatePaymentRequest) (*DlocalCreatePaymentResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest(http.MethodPost, c.baseURL+"/payments", bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s:%s", c.apiKey, c.apiSecret))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("dlocal API error: status %d — body: %s", resp.StatusCode, rawBody)
	}

	var result DlocalCreatePaymentResponse
	if err := json.Unmarshal(rawBody, &result); err != nil {
		return nil, err
	}

	if result.URL() == "" {
		return nil, fmt.Errorf("dlocal response missing checkout URL — body: %s", rawBody)
	}

	return &result, nil
}
