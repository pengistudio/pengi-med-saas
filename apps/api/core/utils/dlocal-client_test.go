package utils

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func sign(apiKey, secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(apiKey + body))
	return "V2-HMAC-SHA256, Signature: " + hex.EncodeToString(mac.Sum(nil))
}

// The documented dLocal Go scheme: HMAC-SHA256(secret, apiKey + raw body).
func TestVerifyNotificationSignature(t *testing.T) {
	body := `{"payment_id":"DP-283"}`
	c := NewDlocalClientWith("", "MyMerchantApiKey", "MyMerchantSecretKey")

	if !c.VerifyNotificationSignature(sign("MyMerchantApiKey", "MyMerchantSecretKey", body), []byte(body)) {
		t.Error("valid signature rejected")
	}
	if c.VerifyNotificationSignature(sign("MyMerchantApiKey", "other", body), []byte(body)) {
		t.Error("signature with the wrong secret accepted")
	}
	if c.VerifyNotificationSignature(sign("MyMerchantApiKey", "MyMerchantSecretKey", body), []byte(`{"payment_id":"DP-999"}`)) {
		t.Error("signature for another body accepted")
	}
	if c.VerifyNotificationSignature("", []byte(body)) {
		t.Error("missing header accepted")
	}
}

// With an empty secret anyone could compute the HMAC: always reject.
func TestVerifyNotificationSignature_EmptySecretRejects(t *testing.T) {
	body := `{"payment_id":"DP-1"}`
	for _, c := range []*DlocalClient{
		NewDlocalClientWith("", "key", ""),
		NewDlocalClientWith("", "", ""),
	} {
		if c.NotificationConfigured() {
			t.Error("client without secret reports configured")
		}
		if c.VerifyNotificationSignature(sign(c.apiKey, "", body), []byte(body)) {
			t.Error("signature with empty secret accepted")
		}
	}
}

func TestGetPayment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/payments/DP-5" || r.Header.Get("Authorization") != "Bearer k:s" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"id":"DP-5","status":"PAID","order_id":"o-5","amount":69,"currency":"USD"}`))
	}))
	defer srv.Close()

	p, err := NewDlocalClientWith(srv.URL, "k", "s").GetPayment("DP-5")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "PAID" || p.OrderID != "o-5" {
		t.Errorf("payment = %+v", p)
	}

	if _, err := NewDlocalClientWith(srv.URL, "", "").GetPayment("DP-5"); err == nil {
		t.Error("GetPayment without credentials should fail")
	}
}
