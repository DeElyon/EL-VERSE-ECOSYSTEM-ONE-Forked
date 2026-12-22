package main

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/EL-VERSE-ECOSYSTEM/EL-VERSE-ECOSYSTEM-ONE/apps/backend/api-gateway/internal/config"
	"github.com/EL-VERSE-ECOSYSTEM/EL-VERSE-ECOSYSTEM-ONE/apps/backend/api-gateway/internal/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/proxy"
	"github.com/gofiber/fiber/v2/middleware/requestid"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	if strings.TrimSpace(cfg.AllowedOrigins) == "" {
		log.Fatal("ALLOWED_ORIGINS must be configured")
	}

	app := fiber.New(fiber.Config{
		AppName:   "EL VERSE API Gateway",
		BodyLimit: 12 << 20,
	})

	// Middleware registration order
	app.Use(logger.New())
	app.Use(requestid.New())
	app.Use(securityHeaders)
	app.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AllowedOrigins,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, Last-Event-ID",
		AllowCredentials: true,
	}))
	// Apply a broad public-edge ceiling plus separate lower budgets for
	// credential, AI, payment, President, and upload routes below.
	app.Use(newRateLimiter(300))
	app.Use(middleware.JWTMiddleware(cfg.JWTSecret))

	authLimiter := newRateLimiter(12)
	presidentLimiter := newRateLimiter(90)
	paymentLimiter := newRateLimiter(60)
	costlyLimiter := newRateLimiter(30)
	uploadLimiter := newRateLimiter(12)

	// Routes
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "api-gateway"})
	})

	// Proxy mappings
	proxyService := func(target string) fiber.Handler {
		return func(c *fiber.Ctx) error {
			path := c.Path()
			url := target + path
			if len(c.Request().URI().QueryString()) > 0 {
				url += "?" + string(c.Request().URI().QueryString())
			}
			if err := proxy.Do(c, url); err != nil {
				return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "Service unavailable", "target": target})
			}
			return nil
		}
	}
	serviceTarget := func(env, fallback string) string {
		if target := strings.TrimRight(os.Getenv(env), "/"); target != "" {
			return target
		}
		return fallback
	}

	authTarget := serviceTarget("AUTH_SERVICE_URL", "http://localhost:10001")
	paymentTarget := serviceTarget("PAYMENT_SERVICE_URL", "http://localhost:10002")
	aiTarget := serviceTarget("AI_SERVICE_URL", "http://localhost:10003")
	automationTarget := serviceTarget("AUTOMATION_SERVICE_URL", "http://localhost:10004")
	messagingTarget := serviceTarget("MESSAGING_SERVICE_URL", "http://localhost:10005")
	notificationTarget := serviceTarget("NOTIFICATION_SERVICE_URL", "http://localhost:10006")
	courseTarget := serviceTarget("COURSE_SERVICE_URL", "http://localhost:10007")
	jobTarget := serviceTarget("JOB_SERVICE_URL", "http://localhost:10008")
	analyticsTarget := serviceTarget("ANALYTICS_SERVICE_URL", "http://localhost:10009")
	elspaceTarget := serviceTarget("ELSPACE_SERVICE_URL", "http://localhost:10010")
	elcodersTarget := serviceTarget("ELCODERS_SERVICE_URL", "http://localhost:10011")
	presidentTarget := serviceTarget("PRESIDENT_SERVICE_URL", "http://localhost:10012")
	crmTarget := serviceTarget("CRM_SERVICE_URL", "http://localhost:10013")
	marketplaceTarget := serviceTarget("MARKETPLACE_SERVICE_URL", "http://localhost:10014")
	disputeTarget := serviceTarget("DISPUTE_SERVICE_URL", "http://localhost:10015")
	consultationTarget := serviceTarget("CONSULTATION_SERVICE_URL", "http://localhost:10016")

	app.All("/v1/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/elcoders/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/elspace/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/elites/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/elaccess/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/nexel/auth/*", authLimiter, proxyService(authTarget))
	app.All("/v1/president/*", presidentLimiter, proxyService(presidentTarget))
	app.All("/v1/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elcoders/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elspace/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elites/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elaccess/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/nexel/payments/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elcoders/payouts/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elspace/payouts/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/elites/payouts/*", paymentLimiter, proxyService(paymentTarget))
	app.All("/v1/nexel/payouts/*", paymentLimiter, proxyService(paymentTarget))
	app.Post("/v1/elspace/freelancer/payouts/request", paymentLimiter, proxyService(paymentTarget))
	app.Post("/v1/elcoders/bank-accounts", paymentLimiter, proxyService(paymentTarget))
	app.Post("/v1/elspace/bank-accounts", paymentLimiter, proxyService(paymentTarget))
	app.Get("/v1/elcoders/admin/payouts", proxyService(paymentTarget))
	app.Get("/v1/elspace/admin/payouts", proxyService(paymentTarget))
	app.All("/v1/elcoders/admin/payouts/*", proxyService(paymentTarget))
	app.All("/v1/elspace/admin/payouts/*", proxyService(paymentTarget))
	app.Post("/v1/elcoders/careers/parse-resume", uploadLimiter, proxyService(elcodersTarget))
	app.Post("/v1/elcoders/careers/upload-resume", uploadLimiter, proxyService(elcodersTarget))
	app.All("/v1/elspace/*", proxyService(elspaceTarget))
	app.All("/v1/elcoders/*", proxyService(elcodersTarget))
	app.All("/v1/webhooks/*", proxyService(paymentTarget))
	app.All("/v1/ai/*", costlyLimiter, proxyService(aiTarget))
	app.All("/v1/automation/*", costlyLimiter, proxyService(automationTarget))
	app.All("/v1/messages/*", proxyService(messagingTarget))
	app.All("/ws", proxyService(messagingTarget))
	app.All("/ws/*", proxyService(messagingTarget))
	app.All("/v1/notifications/*", newRateLimiter(60), proxyService(notificationTarget))
	app.All("/v1/crm/*", proxyService(crmTarget))
	app.All("/v1/courses/*", proxyService(courseTarget))
	app.All("/v1/elites/*", proxyService(courseTarget))
	app.All("/v1/jobs/*", proxyService(jobTarget))
	app.All("/v1/elaccess/documents/*", uploadLimiter, proxyService(authTarget))
	app.All("/v1/elaccess/*", proxyService(authTarget))
	app.All("/v1/nexel/*", proxyService(messagingTarget))
	app.All("/v1/marketplace/*", proxyService(marketplaceTarget))
	app.All("/v1/disputes/*", proxyService(disputeTarget))
	app.All("/v1/consultations/*", proxyService(consultationTarget))
	app.All("/v1/analytics/*", middleware.RequireAdmin(), proxyService(analyticsTarget))

	log.Printf("API Gateway listening on 0.0.0.0:%s", cfg.Port)
	if err := app.Listen(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start gateway: %v", err)
	}
}

func newRateLimiter(max int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        max,
		Expiration: time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			// Use the socket peer until trusted proxy CIDRs are configured. c.IP()
			// otherwise trusts X-Forwarded-For and lets clients rotate/bypass keys.
			return c.Context().RemoteIP().String()
		},
		LimitReached: func(c *fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, "60")
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Request limit reached. Try again in one minute.",
			})
		},
	})
}

func securityHeaders(c *fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("X-Frame-Options", "DENY")
	c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	c.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
	if c.Protocol() == "https" {
		c.Set("Strict-Transport-Security", "max-age=31536000")
	}
	return c.Next()
}
