package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

func TestJWTMiddleware(t *testing.T) {
	secret := "test_jwt_secret"
	app := fiber.New()
	app.Use(JWTMiddleware(secret))

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/v1/protected", func(c *fiber.Ctx) error {
		return c.SendString("protected")
	})

	// 1. Public route check
	req := httptest.NewRequest("GET", "/health", nil)
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK for public route, got %d", resp.StatusCode)
	}

	// 2. Protected route without Auth header
	req = httptest.NewRequest("GET", "/v1/protected", nil)
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("Expected 401 Unauthorized, got %d", resp.StatusCode)
	}

	// 3. Protected route with valid token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "user_123",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	tokenStr, _ := token.SignedString([]byte(secret))

	req = httptest.NewRequest("GET", "/v1/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK for valid JWT token, got %d", resp.StatusCode)
	}
}

func TestPublicAndArmRoutesWithoutGatewayJWT(t *testing.T) {
	app := fiber.New()
	app.Use(JWTMiddleware(""))
	app.Get("/health", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/v1/elites/auth/login", func(c *fiber.Ctx) error { return c.SendString("login") })
	app.Get("/v1/elites/courses", func(c *fiber.Ctx) error { return c.SendString("courses") })
	app.Get("/v1/elcoders/careers/postings", func(c *fiber.Ctx) error { return c.SendString("postings") })
	app.Post("/v1/elcoders/careers/apply", func(c *fiber.Ctx) error { return c.SendString("applied") })
	app.Get("/v1/nexel/feed", func(c *fiber.Ctx) error { return c.SendString("feed") })

	for _, path := range []string{"/health", "/v1/elites/auth/login", "/v1/elites/courses", "/v1/elcoders/careers/postings"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: expected 200 with no gateway JWT, got %d", path, resp.StatusCode)
		}
	}
	applyRequest := httptest.NewRequest(http.MethodPost, "/v1/elcoders/careers/apply", nil)
	applyResponse, err := app.Test(applyRequest)
	if err != nil || applyResponse.StatusCode != http.StatusOK {
		t.Fatalf("public ELCODERS career application should not need a JWT, got %d", applyResponse.StatusCode)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/nexel/feed", nil)
	req.Header.Set("Authorization", "Bearer supabase-access-token")
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("Supabase arm bearer should reach the arm service, got %d", resp.StatusCode)
	}
}

func TestNotificationCookieUsesELITESSession(t *testing.T) {
	app := fiber.New()
	app.Use(JWTMiddleware(""))
	app.Get("/v1/notifications/me", func(c *fiber.Ctx) error { return c.SendString("ok") })
	req := httptest.NewRequest(http.MethodGet, "/v1/notifications/me", nil)
	req.AddCookie(&http.Cookie{Name: "elites_session", Value: "supabase-session"})
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated notification request status = %v, want 200 (err %v)", resp.StatusCode, err)
	}
}
