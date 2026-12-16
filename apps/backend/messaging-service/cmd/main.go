package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

type MessagePayload struct {
	Type      string    `json:"type"`       // "chat", "join_channel", "leave_channel", "ping"
	ChannelID string    `json:"channel_id"` // Target conversation/channel ID
	SenderID  string    `json:"sender_id"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

type Client struct {
	conn     *websocket.Conn
	channels map[string]bool
	mu       sync.Mutex
}

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan MessagePayload
	register   chan *Client
	unregister chan *Client
	mu         sync.RWMutex
}

func newHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan MessagePayload),
		register:   make(chan *Client),
		unregister: make(chan *Client),
	}
}

func verifySupabaseToken(token string) (string, bool) {
	supabaseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	anonKey := os.Getenv("SUPABASE_ANON_KEY")
	if token == "" || supabaseURL == "" || anonKey == "" {
		return "", false
	}
	req, err := http.NewRequest(http.MethodGet, supabaseURL+"/auth/v1/user", nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("apikey", anonKey)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var identity struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(resp.Body).Decode(&identity) != nil || identity.ID == "" {
		return "", false
	}
	return identity.ID, true
}

func isConversationMember(userID, conversationID string) bool {
	supabaseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	serviceKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	if supabaseURL == "" || serviceKey == "" || userID == "" || conversationID == "" {
		return false
	}
	endpoint := supabaseURL + "/rest/v1/nexel_conversation_members?select=user_id&conversation_id=eq." +
		url.QueryEscape(conversationID) + "&user_id=eq." + url.QueryEscape(userID)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	req.Header.Set("apikey", serviceKey)
	req.Header.Set("Authorization", "Bearer "+serviceKey)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var rows []map[string]any
	return json.NewDecoder(resp.Body).Decode(&rows) == nil && len(rows) == 1
}

func persistNexelMessage(senderID string, payload MessagePayload) error {
	supabaseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	serviceKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	if supabaseURL == "" || serviceKey == "" {
		return fmt.Errorf("messaging storage is not configured")
	}
	body, err := json.Marshal(map[string]any{
		"conversation_id": payload.ChannelID,
		"sender_id":       senderID,
		"body":            payload.Content,
		"message_type":    "text",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, supabaseURL+"/rest/v1/nexel_messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("apikey", serviceKey)
	req.Header.Set("Authorization", "Bearer "+serviceKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=minimal")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("message insert returned %d", resp.StatusCode)
	}
	return nil
}

func (h *Hub) run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()
		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				client.conn.Close()
			}
			h.mu.Unlock()
		case msg := <-h.broadcast:
			h.mu.RLock()
			msgBytes, err := json.Marshal(msg)
			if err == nil {
				for client := range h.clients {
					client.mu.Lock()
					inChannel := client.channels[msg.ChannelID] || msg.ChannelID == ""
					client.mu.Unlock()

					if inChannel {
						_ = client.conn.WriteMessage(websocket.TextMessage, msgBytes)
					}
				}
			}
			h.mu.RUnlock()
		}
	}
}

func main() {
	app := fiber.New()
	app.Use(cors.New())

	hub := newHub()
	go hub.run()

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "messaging-service"})
	})

	app.Use("/ws", func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})

	app.Get("/ws", websocket.New(func(c *websocket.Conn) {
		token := c.Query("access_token")
		senderID, authenticated := verifySupabaseToken(token)
		if !authenticated {
			_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Authentication required"), time.Now().Add(time.Second))
			_ = c.Close()
			return
		}
		client := &Client{
			conn:     c,
			channels: make(map[string]bool),
		}
		hub.register <- client

		defer func() {
			hub.unregister <- client
		}()

		for {
			_, message, err := c.ReadMessage()
			if err != nil {
				break
			}

			var payload MessagePayload
			if err := json.Unmarshal(message, &payload); err != nil {
				continue
			}

			payload.Timestamp = time.Now()

			switch payload.Type {
			case "join_channel":
				if !isConversationMember(senderID, payload.ChannelID) {
					continue
				}
				client.mu.Lock()
				client.channels[payload.ChannelID] = true
				client.mu.Unlock()
			case "leave_channel":
				client.mu.Lock()
				delete(client.channels, payload.ChannelID)
				client.mu.Unlock()
			case "chat":
				if !isConversationMember(senderID, payload.ChannelID) {
					continue
				}
				payload.SenderID = senderID
				if err := persistNexelMessage(senderID, payload); err != nil {
					_ = c.WriteJSON(map[string]string{"type": "error", "message": "Message could not be persisted"})
					continue
				}
				hub.broadcast <- payload
			}
		}
	}))

	port := os.Getenv("PORT")
	if port == "" {
		port = "10005"
	}
	fmt.Printf("messaging-service listening on :%s\n", port)
	log.Fatal(app.Listen(":" + port))
}
