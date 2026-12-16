package main

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func signedPayload(secret string, payload []byte) string {
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookRejectsMalformedSignedEvents(t *testing.T) {
	secret := "webhook-security-test"
	t.Setenv("PAYSTACK_SECRET_KEY", secret)
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"invalid json", `{`, http.StatusBadRequest},
		{"missing reference", `{"event":"charge.success","data":{}}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte(tc.body)
			req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack", strings.NewReader(tc.body))
			req.Header.Set("x-paystack-signature", signedPayload(secret, payload))
			w := httptest.NewRecorder()
			webhook(w, req, config{})
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestWebhookRejectsProviderVerificationFailure(t *testing.T) {
	secret := "verification-test"
	t.Setenv("PAYSTACK_SECRET_KEY", secret)
	payload := []byte(`{"event":"charge.success","data":{"reference":"elv_01234567-89ab-4def-8123-456789abcdef"}}`)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"status":false}`)), Request: r}, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack", strings.NewReader(string(payload)))
	req.Header.Set("x-paystack-signature", signedPayload(secret, payload))
	w := httptest.NewRecorder()
	webhook(w, req, config{paystackKey: secret, paystackURL: "https://paystack.test", client: client})
	if w.Code != http.StatusBadGateway {
		t.Fatalf("got %d, want %d: %s", w.Code, http.StatusBadGateway, w.Body.String())
	}
}

func TestWebhookRejectsVerifiedAmountMismatch(t *testing.T) {
	secret := "amount-test"
	t.Setenv("PAYSTACK_SECRET_KEY", secret)
	payload := []byte(`{"event":"charge.success","data":{"reference":"elv_01234567-89ab-4def-8123-456789abcdef"}}`)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"status":true,"data":{"status":"success","reference":"elv_01234567-89ab-4def-8123-456789abcdef","amount":900000,"currency":"NGN","id":891}}`
		if strings.HasPrefix(r.URL.Path, "/rest/v1/payments") {
			body = `[{"id":"pay-1","arm":"elcoders","user_id":"user-1","purpose":"invoice","related_id":"invoice-1","amount":5000,"currency":"NGN","status":"pending","reference":"elv_01234567-89ab-4def-8123-456789abcdef"}]`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack", strings.NewReader(string(payload)))
	req.Header.Set("x-paystack-signature", signedPayload(secret, payload))
	w := httptest.NewRecorder()
	webhook(w, req, config{paystackKey: secret, paystackURL: "https://paystack.test", supabaseURL: "https://supabase.test", serviceKey: "service-key", client: client})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want %d: %s", w.Code, http.StatusBadRequest, w.Body.String())
	}
}
