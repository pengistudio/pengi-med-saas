package mailer

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendSriDocument_KeyAndErrors(t *testing.T) {
	previous := httpClient
	t.Cleanup(func() { httpClient = previous })
	m := &Mailer{apiKey: "test"}

	for name, tc := range map[string]struct {
		status            int
		body              string
		err               error
		transient, reused bool
		limited, quota    bool
	}{
		"unreachable":    {err: errors.New("connection refused"), transient: true},
		"provider error": {status: 500, body: "not json", transient: true},
		"in progress":    {status: 409, body: `{"name":"concurrent_idempotent_requests"}`, transient: true},
		"key reused":     {status: 409, body: `{"name":"invalid_idempotent_request"}`, reused: true},
		"rate limit":     {status: 429, body: `{"name":"rate_limit_exceeded"}`, transient: true, limited: true},
		"unnamed limit":  {status: 429, body: "slow down", transient: true, limited: true},
		"daily quota":    {status: 429, body: `{"name":"daily_quota_exceeded"}`, transient: true, limited: true, quota: true},
		"monthly quota":  {status: 429, body: `{"name":"monthly_quota_exceeded"}`, transient: true, limited: true, quota: true},
		"refused":        {status: 422, body: `{"name":"validation_error"}`},
	} {
		t.Run(name, func(t *testing.T) {
			var key string
			httpClient = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				key = r.Header.Get("Idempotency-Key")
				if tc.err != nil {
					return nil, tc.err
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			err := m.SendSriDocument("ana@example.com", SriDocumentEmail{IdempotencyKey: "k1"})
			if err == nil || key != "k1" {
				t.Fatalf("err = %v key = %q, want an error and the key sent", err, key)
			}
			if IsTransient(err) != tc.transient || IsKeyReused(err) != tc.reused {
				t.Errorf("transient = %v reused = %v for %v", IsTransient(err), IsKeyReused(err), err)
			}
			if IsLimited(err) != tc.limited || IsQuotaExceeded(err) != tc.quota {
				t.Errorf("limited = %v quota = %v for %v", IsLimited(err), IsQuotaExceeded(err), err)
			}
		})
	}
	if IsTransient((&Mailer{}).SendSriDocument("ana@example.com", SriDocumentEmail{})) {
		t.Error("a missing API key is not transient")
	}
}
