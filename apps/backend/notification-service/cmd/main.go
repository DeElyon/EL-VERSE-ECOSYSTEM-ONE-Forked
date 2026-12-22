package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type Notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

type notificationService struct {
	supabaseURL, anonKey, serviceKey string
	client                           *http.Client
}

func main() {
	s := notificationService{
		supabaseURL: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		anonKey:     os.Getenv("SUPABASE_ANON_KEY"),
		serviceKey:  os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		client:      &http.Client{Timeout: 8 * time.Second},
	}
	if s.supabaseURL == "" || s.anonKey == "" || s.serviceKey == "" {
		log.Fatal("SUPABASE_URL, SUPABASE_ANON_KEY and SUPABASE_SERVICE_ROLE_KEY are required")
	}

	app := newApp(s)
	port := os.Getenv("PORT")
	if port == "" {
		port = "10005"
	}
	log.Printf("notification-service listening on :%s", port)
	log.Fatal(app.Listen(":" + port))
}

func newApp(s notificationService) *fiber.App {
	app := fiber.New(fiber.Config{BodyLimit: 1 << 20})
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "notification-service"})
	})
	app.Post("/v1/notifications", s.create)
	app.Get("/v1/notifications/me", s.listMine)
	app.Get("/v1/notifications/:user_id", s.list)
	app.Patch("/v1/notifications/:id/read", s.markRead)
	return app
}

func (s notificationService) create(c *fiber.Ctx) error {
	userID, err := s.userID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Authentication required"})
	}
	var input struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := c.BodyParser(&input); err != nil || strings.TrimSpace(input.Title) == "" || len(input.Title) > 160 || strings.TrimSpace(input.Body) == "" || len(input.Body) > 4000 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "A title up to 160 characters and body up to 4000 characters are required"})
	}
	row := map[string]any{"user_id": userID, "title": strings.TrimSpace(input.Title), "body": strings.TrimSpace(input.Body)}
	var created []Notification
	if err := s.db(http.MethodPost, "notifications?select=id,user_id,title,body,read,created_at", row, "return=representation", &created); err != nil || len(created) != 1 {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Could not save notification"})
	}
	return c.Status(fiber.StatusCreated).JSON(created[0])
}

func (s notificationService) list(c *fiber.Ctx) error {
	userID, err := s.userID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Authentication required"})
	}
	if c.Params("user_id") != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "You can only view your notifications"})
	}
	return s.listForUser(c, userID)
}

// listMine derives the account from the validated Supabase session so the
// client never chooses which user's notifications to query.
func (s notificationService) listMine(c *fiber.Ctx) error {
	userID, err := s.userID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Authentication required"})
	}
	return s.listForUser(c, userID)
}

func (s notificationService) listForUser(c *fiber.Ctx, userID string) error {
	query := "notifications?select=id,user_id,title,body,read,created_at&user_id=eq." + url.QueryEscape(userID) + "&order=created_at.desc&limit=100"
	var rows []Notification
	if err := s.db(http.MethodGet, query, nil, "", &rows); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Could not load notifications"})
	}
	return c.JSON(rows)
}

func (s notificationService) markRead(c *fiber.Ctx) error {
	userID, err := s.userID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Authentication required"})
	}
	id := c.Params("id")
	if !validUUID(id) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid notification id"})
	}
	query := "notifications?id=eq." + url.QueryEscape(id) + "&user_id=eq." + url.QueryEscape(userID) + "&select=id,user_id,title,body,read,created_at"
	var rows []Notification
	if err := s.db(http.MethodPatch, query, map[string]bool{"read": true}, "return=representation", &rows); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Could not update notification"})
	}
	if len(rows) != 1 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Notification not found"})
	}
	return c.JSON(rows[0])
}

func (s notificationService) userID(c *fiber.Ctx) (string, error) {
	const prefix = "Bearer "
	authorization := c.Get(fiber.HeaderAuthorization)
	token := ""
	if strings.HasPrefix(authorization, prefix) && len(authorization) > len(prefix) {
		token = strings.TrimSpace(strings.TrimPrefix(authorization, prefix))
	} else {
		// Browser sessions are HttpOnly cookies, so the app cannot expose them
		// to JavaScript merely to call this API.
		token = c.Cookies("elites_session")
	}
	if token == "" {
		return "", errors.New("authenticated session required")
	}
	request, err := http.NewRequest(http.MethodGet, s.supabaseURL+"/auth/v1/user", nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("apikey", s.anonKey)
	request.Header.Set(fiber.HeaderAuthorization, "Bearer "+token)
	response, err := s.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("session validation failed: %s", response.Status)
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&user); err != nil || !validUUID(user.ID) {
		return "", errors.New("invalid authenticated user")
	}
	return user.ID, nil
}

func (s notificationService) db(method, path string, input any, prefer string, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, s.supabaseURL+"/rest/v1/"+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("apikey", s.serviceKey)
	request.Header.Set(fiber.HeaderAuthorization, "Bearer "+s.serviceKey)
	request.Header.Set("Content-Type", "application/json")
	if prefer != "" {
		request.Header.Set("Prefer", prefer)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("notification database returned %s", response.Status)
	}
	if output == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(output)
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, char := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if char != '-' {
				return false
			}
			continue
		}
		if !(char >= '0' && char <= '9' || char >= 'a' && char <= 'f' || char >= 'A' && char <= 'F') {
			return false
		}
	}
	return true
}
