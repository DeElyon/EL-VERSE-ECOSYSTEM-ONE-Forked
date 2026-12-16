package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebhookVerifiesPaystackAndFulfillsLedgerOnce(t *testing.T) {
	secret := "paystack-test-secret"
	t.Setenv("PAYSTACK_SECRET_KEY", secret)
	status := "pending"
	invoiceUpdates := 0
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := ""
		statusCode := http.StatusOK
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			body = `{"status":true,"data":{"status":"success","reference":"elv_01234567-89ab-4def-8123-456789abcdef","amount":500000,"currency":"NGN","id":891}}`
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/rest/v1/payments"):
			row, _ := json.Marshal([]map[string]any{{"id": "pay-1", "arm": "elcoders", "user_id": "user-1", "purpose": "invoice", "related_id": "invoice-1", "amount": 5000, "currency": "NGN", "status": status, "reference": "elv_01234567-89ab-4def-8123-456789abcdef"}})
			body = string(row)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/rest/v1/payments"):
			status = "success"
			statusCode = http.StatusNoContent
		case r.Method == http.MethodPost && r.URL.Path == "/rest/v1/rpc/fulfill_elcoders_payment":
			invoiceUpdates++
			statusCode = http.StatusOK
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			statusCode = http.StatusNotFound
		}
		return &http.Response{StatusCode: statusCode, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	c := config{paystackKey: secret, paystackURL: "https://paystack.test", supabaseURL: "https://supabase.test", serviceKey: "service-key", client: &http.Client{Transport: transport}}
	payload := []byte(`{"event":"charge.success","data":{"reference":"elv_01234567-89ab-4def-8123-456789abcdef","amount":1}}`)
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(payload)
	signature := hex.EncodeToString(mac.Sum(nil))
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack", bytes.NewReader(payload))
		req.Header.Set("x-paystack-signature", signature)
		w := httptest.NewRecorder()
		webhook(w, req, c)
		if w.Code != http.StatusOK {
			t.Fatalf("webhook #%d: expected 200, got %d (%s)", i+1, w.Code, w.Body.String())
		}
	}
	if invoiceUpdates != 1 {
		t.Fatalf("retry should not duplicate transactional invoice fulfillment; got %d calls", invoiceUpdates)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWebhookRejectsInvalidSignatureBeforeProviderCalls(t *testing.T) {
	t.Setenv("PAYSTACK_SECRET_KEY", "test-secret")
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/paystack", strings.NewReader(`{"event":"charge.success"}`))
	req.Header.Set("x-paystack-signature", "invalid")
	w := httptest.NewRecorder()
	webhook(w, req, config{})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestMinorUnitsAndUniqueReference(t *testing.T) {
	for input, want := range map[string]int64{"1": 100, "1.2": 120, "12000.00": 1200000} {
		got, err := toMinor(input)
		if err != nil || got != want {
			t.Fatalf("toMinor(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	if _, err := toMinor("1.001"); err == nil {
		t.Fatal("expected sub-kobo precision to fail")
	}
	ref, err := newReference()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, "elv_") || !validUUID(strings.TrimPrefix(ref, "elv_")) {
		t.Fatalf("invalid generated reference %q", ref)
	}
	ref2, err := newReference()
	if err != nil {
		t.Fatal(err)
	}
	if ref == ref2 {
		t.Fatal("references must be unique")
	}
}

func TestPaystackNgnFee(t *testing.T) {
	fee, err := paystackFeeMinor("NGN", 500000)
	if err != nil || fee != 17500 {
		t.Fatalf("expected 5000 NGN fee 175 NGN, got %d, %v", fee, err)
	}
	fee, err = paystackFeeMinor("NGN", 20000000)
	if err != nil || fee != 200000 {
		t.Fatalf("expected fee cap 2000 NGN, got %d, %v", fee, err)
	}
}

func TestProjectDepositCalculation(t *testing.T) {
	for input, want := range map[string]string{"100.00": "30.00", "1000.01": "300.00", "0.01": "0.00"} {
		got, err := thirtyPercent(json.Number(input))
		if input == "0.01" {
			if err == nil && string(got) != want {
				t.Fatalf("thirtyPercent(%s)=%s, want rounded %s", input, got, want)
			}
			continue
		}
		if err != nil || string(got) != want {
			t.Fatalf("thirtyPercent(%s)=%s, %v; want %s", input, got, err, want)
		}
	}
}

func TestTransferWebhookSettlesWalletThroughRPC(t *testing.T) {
	var rpcCalls int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := "[]"
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/rest/v1/elcoders_payouts") {
			body = `[]`
		} else if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/rest/v1/elspace_payouts") {
			body = `[{"id":"payout-1","freelancer_id":"user-1","status":"processing"}]`
		} else if r.Method == http.MethodPost && r.URL.Path == "/rest/v1/rpc/settle_elspace_payout" {
			rpcCalls++
			payload, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(payload), `"p_succeeded":true`) {
				t.Errorf("wrong settlement request: %s", payload)
			}
		} else {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			return nil, errors.New("unexpected request")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	c := config{supabaseURL: "https://supabase.test", serviceKey: "service-key", client: client}
	if err := fulfillTransfer(context.Background(), c, "transfer.success", "TRF_test"); err != nil {
		t.Fatal(err)
	}
	if rpcCalls != 1 {
		t.Fatalf("expected one atomic settlement call, got %d", rpcCalls)
	}
}

func TestReferenceFormat(t *testing.T) {
	if validUUID("not-a-uuid") || validUUID("elv_01234567-89ab-4def-8123-456789abcdef") {
		t.Fatal("invalid UUID accepted")
	}
}
