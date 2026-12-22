package main

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRateLimiterRejectsRequestsOverWindowLimit(t *testing.T) {
	app := fiber.New()
	app.Use(newRateLimiter(1))
	app.Get("/limited", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })

	for requestNumber, wantStatus := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		response, err := app.Test(httptestRequest(t), -1)
		if err != nil {
			t.Fatalf("request %d: %v", requestNumber+1, err)
		}
		response.Body.Close()
		if response.StatusCode != wantStatus {
			t.Fatalf("request %d: got status %d, want %d", requestNumber+1, response.StatusCode, wantStatus)
		}
		if requestNumber == 1 && response.Header.Get(fiber.HeaderRetryAfter) != "60" {
			t.Fatalf("Retry-After = %q, want 60", response.Header.Get(fiber.HeaderRetryAfter))
		}
	}
}

func TestSecurityHeadersAreApplied(t *testing.T) {
	app := fiber.New()
	app.Use(securityHeaders)
	app.Get("/resource", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })

	response, err := app.Test(httptestRequest(t), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
		"Permissions-Policy":     "camera=(), microphone=(), geolocation=()",
	} {
		if got := response.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func httptestRequest(t *testing.T) *http.Request {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, "/limited", nil)
	if err != nil {
		t.Fatal(err)
	}
	return request
}
