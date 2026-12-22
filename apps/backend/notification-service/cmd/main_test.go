package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testUserID = "d2719d5f-f3be-4b21-b774-e0029f48c4d3"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(r *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func TestCreateNotificationUsesAuthenticatedIdentity(t *testing.T) {
	dbUserID := ""
	client := &http.Client{Timeout: time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/auth/v1/user":
			if r.Header.Get("Authorization") != "Bearer valid-user-token" {
				return nil, fmt.Errorf("unexpected auth header %q", r.Header.Get("Authorization"))
			}
			return jsonResponse(r, http.StatusOK, `{"id":"`+testUserID+`"}`), nil
		case strings.HasPrefix(r.URL.Path, "/rest/v1/notifications") && r.Method == http.MethodPost:
			var row map[string]any
			if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
				return nil, err
			}
			dbUserID, _ = row["user_id"].(string)
			return jsonResponse(r, http.StatusCreated, `[{"id":"`+testNotificationID+`","user_id":"`+testUserID+`","title":"Hello","body":"Welcome","read":false}]`), nil
		default:
			return nil, fmt.Errorf("unexpected backend request %s %s", r.Method, r.URL.Path)
		}
	})}

	app := newApp(notificationService{supabaseURL: "https://supabase.test", anonKey: "anon", serviceKey: "service", client: client})
	req, err := http.NewRequest(http.MethodPost, "/v1/notifications", strings.NewReader(`{"user_id":"attacker-selected","title":"Hello","body":"Welcome"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-user-token")
	response, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusCreated)
	}
	if dbUserID != testUserID {
		t.Fatalf("notification user_id = %q, want authenticated user %q", dbUserID, testUserID)
	}
}

func TestListNotificationsRejectsAnotherUser(t *testing.T) {
	client := &http.Client{Timeout: time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/auth/v1/user" {
			return nil, fmt.Errorf("unexpected backend request %s %s", r.Method, r.URL.Path)
		}
		return jsonResponse(r, http.StatusOK, `{"id":"`+testUserID+`"}`), nil
	})}
	app := newApp(notificationService{supabaseURL: "https://supabase.test", anonKey: "anon", serviceKey: "service", client: client})
	otherUserID := "00000000-0000-4000-8000-000000000000"
	req, err := http.NewRequest(http.MethodGet, "/v1/notifications/"+otherUserID, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer valid-user-token")
	response, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want foreign user access rejected", response.StatusCode)
	}
}

func TestListMineUsesAuthenticatedSessionCookie(t *testing.T) {
	listRequested := false
	client := &http.Client{Timeout: time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/auth/v1/user":
			if r.Header.Get("Authorization") != "Bearer cookie-session-token" {
				return nil, fmt.Errorf("unexpected auth header %q", r.Header.Get("Authorization"))
			}
			return jsonResponse(r, http.StatusOK, `{"id":"`+testUserID+`"}`), nil
		case "/rest/v1/notifications":
			listRequested = strings.Contains(r.URL.RawQuery, "user_id=eq."+testUserID)
			return jsonResponse(r, http.StatusOK, `[]`), nil
		default:
			return nil, fmt.Errorf("unexpected backend request %s %s", r.Method, r.URL.Path)
		}
	})}
	app := newApp(notificationService{supabaseURL: "https://supabase.test", anonKey: "anon", serviceKey: "service", client: client})
	req, err := http.NewRequest(http.MethodGet, "/v1/notifications/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "elites_session", Value: "cookie-session-token"})
	response, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !listRequested {
		t.Fatalf("status = %d, authenticated user's list requested = %v", response.StatusCode, listRequested)
	}
}

func TestValidUUID(t *testing.T) {
	if !validUUID(testUserID) || validUUID("attacker-selected") {
		t.Fatal("UUID validation accepted an invalid identifier or rejected a valid one")
	}
}

const testNotificationID = "b408dc9a-7a5b-4fca-9730-bfd3c9e2eb55"
