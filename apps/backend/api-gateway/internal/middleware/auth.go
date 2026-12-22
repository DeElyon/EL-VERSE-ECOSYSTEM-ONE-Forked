package middleware

import (
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

func JWTMiddleware(jwtSecret string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		path := c.Path()
		// Public routes bypass
		if strings.HasPrefix(path, "/v1/auth/login") ||
			strings.HasPrefix(path, "/v1/auth/register") ||
			strings.HasPrefix(path, "/v1/elcoders/auth/") ||
			strings.HasPrefix(path, "/v1/elcoders/leads/") ||
			strings.HasPrefix(path, "/v1/elcoders/careers/postings") ||
			path == "/v1/elcoders/careers/parse-resume" ||
			path == "/v1/elcoders/careers/upload-resume" ||
			path == "/v1/elcoders/careers/apply" ||
			strings.HasPrefix(path, "/v1/elcoders/careers/status/") ||
			strings.HasPrefix(path, "/v1/elspace/auth/") ||
			strings.HasPrefix(path, "/v1/elites/auth/") ||
			strings.HasPrefix(path, "/v1/elaccess/auth/") ||
			strings.HasPrefix(path, "/v1/nexel/auth/") ||
			strings.HasPrefix(path, "/v1/president/") ||
			strings.HasPrefix(path, "/v1/webhooks") ||
			strings.HasPrefix(path, "/v1/elspace/talent") ||
			strings.HasPrefix(path, "/v1/elspace/gigs") ||
			strings.HasPrefix(path, "/v1/elaccess/internships") ||
			strings.HasPrefix(path, "/v1/elaccess/companies") ||
			strings.HasPrefix(path, "/v1/elites/courses") ||
			path == "/health" {
			return c.Next()
		}
		authHeader := c.Get("Authorization")
		tokenStr := ""
		cookieSession := false
		if strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
		} else {
			arm := ""
			if strings.HasPrefix(path, "/v1/elcoders/") {
				arm = "elcoders"
			}
			if strings.HasPrefix(path, "/v1/elspace/") {
				arm = "elspace"
			}
			if strings.HasPrefix(path, "/v1/elites/") {
				arm = "elites"
			}
			if strings.HasPrefix(path, "/v1/notifications/") {
				arm = "elites"
			}
			if strings.HasPrefix(path, "/v1/elaccess/") {
				arm = "elaccess"
			}
			if strings.HasPrefix(path, "/v1/nexel/") {
				arm = "nexel"
			}
			if arm != "" {
				if cookie := c.Cookies(arm + "_session"); cookie != "" {
					tokenStr = cookie
					cookieSession = true
				}
			}
		}
		if tokenStr == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "Missing or invalid Authorization header",
			})
		}
		// Arm services validate Supabase sessions against /auth/v1/user and
		// enforce the arm role. Do not assume Supabase always signs JWTs with
		// this gateway's legacy HMAC secret.
		if cookieSession {
			return c.Next()
		}
		if strings.HasPrefix(path, "/v1/elcoders/") ||
			strings.HasPrefix(path, "/v1/elspace/") ||
			strings.HasPrefix(path, "/v1/elites/") ||
			strings.HasPrefix(path, "/v1/elaccess/") ||
			strings.HasPrefix(path, "/v1/nexel/") ||
			strings.HasPrefix(path, "/v1/messages/") ||
			strings.HasPrefix(path, "/v1/notifications/") {
			// Supabase bearer tokens are verified by the destination arm service,
			// which also checks the user's active role for that arm.
			return c.Next()
		}
		if jwtSecret == "" {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Authentication is not configured"})
		}
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return []byte(jwtSecret), nil
		})

		if err != nil || !token.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "Invalid or expired JWT token",
			})
		}

		if claims, ok := token.Claims.(jwt.MapClaims); ok {
			c.Locals("user", claims)
		}

		return c.Next()
	}
}
