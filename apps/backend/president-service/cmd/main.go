package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	url, anonKey, serviceKey            string
	mailAPIKey, mailFrom, publicSiteURL string
	encKey                              []byte
	allowedOrigins                      map[string]struct{}
	client                              *http.Client
}

type authSession struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

type identity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type account struct {
	UserID               string   `json:"user_id"`
	Role                 string   `json:"role"`
	TOTPSecretCiphertext string   `json:"totp_secret_ciphertext"`
	TOTPVerified         bool     `json:"totp_verified"`
	IPAllowlist          []string `json:"ip_allowlist"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTP     string `json:"totp"`
}

type totpSetupRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type totpVerifyRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTP     string `json:"totp"`
}

type promotionReviewRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTP     string `json:"totp"`
	Reason   string `json:"reason"`
}

type limiter struct {
	mu      sync.Mutex
	entries map[string][]time.Time
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Printf("president service configuration failed: %v", err)
		os.Exit(1)
	}
	app := &server{cfg: cfg, attempts: limiter{entries: map[string][]time.Time{}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"president-service"}`))
	})
	mux.HandleFunc("POST /v1/president/auth/login", app.login)
	mux.HandleFunc("POST /v1/president/auth/logout", app.logout)
	mux.HandleFunc("POST /v1/president/auth/refresh", app.refresh)
	mux.HandleFunc("POST /v1/president/auth/totp/setup", app.setupTOTP)
	mux.HandleFunc("POST /v1/president/auth/totp/verify", app.verifyTOTPEnrollment)
	mux.HandleFunc("GET /v1/president/auth/me", app.me)
	mux.HandleFunc("GET /v1/president/overview", app.overview)
	mux.HandleFunc("GET /v1/president/events/history", app.eventHistory)
	mux.HandleFunc("GET /v1/president/events/stream", app.eventStream)
	mux.HandleFunc("GET /v1/president/applications", app.elcodersApplications)
	mux.HandleFunc("GET /v1/president/applications/{id}", app.elcodersApplicationDetail)
	mux.HandleFunc("POST /v1/president/applications/{id}/stage", app.moveElcodersApplication)
	mux.HandleFunc("POST /v1/president/applications/{id}/interviews", app.scheduleElcodersInterview)
	mux.HandleFunc("GET /v1/president/hiring/applications", app.ecosystemHiringApplications)
	mux.HandleFunc("POST /v1/president/hiring/applications/{id}/stage", app.moveEcosystemHiringApplication)
	mux.HandleFunc("GET /v1/president/hiring/requests", app.ecosystemHiringRequests)
	mux.HandleFunc("POST /v1/president/hiring/requests/{id}/approve", app.reviewElcodersActionRequest("approve"))
	mux.HandleFunc("POST /v1/president/hiring/requests/{id}/reject", app.reviewElcodersActionRequest("reject"))
	mux.HandleFunc("GET /v1/president/agents", app.agentConfigs)
	mux.HandleFunc("PATCH /v1/president/agents/{key}", app.updateAgentConfig)
	mux.HandleFunc("GET /v1/president/agents/activity", app.agentActivity)
	mux.HandleFunc("GET /v1/president/arms", app.arms)
	mux.HandleFunc("GET /v1/president/promotions", app.promotionRequests)
	mux.HandleFunc("POST /v1/president/promotions/{id}/approve", app.reviewPromotion("approve"))
	mux.HandleFunc("POST /v1/president/promotions/{id}/reject", app.reviewPromotion("reject"))
	mux.HandleFunc("GET /v1/president/elcoders/developer-applications", app.elcodersDeveloperApplications)
	mux.HandleFunc("POST /v1/president/elcoders/developer-applications/{user}/approve", app.reviewElcodersDeveloper("approve"))
	mux.HandleFunc("POST /v1/president/elcoders/developer-applications/{user}/reject", app.reviewElcodersDeveloper("reject"))
	mux.HandleFunc("GET /v1/president/elcoders/action-requests", app.elcodersActionRequests)
	mux.HandleFunc("POST /v1/president/elcoders/action-requests/{id}/approve", app.reviewElcodersActionRequest("approve"))
	mux.HandleFunc("POST /v1/president/elcoders/action-requests/{id}/reject", app.reviewElcodersActionRequest("reject"))

	port := os.Getenv("PORT")
	if port == "" {
		port = "10012"
	}
	srv := &http.Server{Addr: ":" + port, Handler: app.securityHeaders(app.cors(mux)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("president service listening on :%s", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("president service stopped: %v", err)
		os.Exit(1)
	}
}

func (s *server) agentConfigs(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "ai_agent_config", "select=agent_key,display_name,arm_scope,model,tools_enabled,tools_disabled,status,daily_token_budget,tokens_used_today,updated_at,updated_by&order=display_name.asc")
	if err != nil {
		http.Error(w, "Agent settings are unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) agentActivity(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "ai_agent_tool_calls", "select=id,agent_key,user_id,tool_name,status,input_tokens,output_tokens,created_at&order=created_at.desc&limit=100")
	if err != nil {
		http.Error(w, "Agent activity is unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) updateAgentConfig(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	actor, role, err := s.requirePresident(r.Context(), r, w)
	if err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	key := r.PathValue("key")
	if len(key) < 2 || len(key) > 80 {
		http.Error(w, "Invalid agent key.", http.StatusBadRequest)
		return
	}
	var in struct {
		Email         string   `json:"email"`
		Password      string   `json:"password"`
		TOTP          string   `json:"totp"`
		Status        string   `json:"status"`
		Model         string   `json:"model"`
		Budget        int64    `json:"daily_token_budget"`
		ToolsEnabled  []string `json:"tools_enabled"`
		ToolsDisabled []string `json:"tools_disabled"`
		Reason        string   `json:"reason"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) || len(strings.TrimSpace(in.Reason)) < 5 || len(in.Reason) > 1000 {
		http.Error(w, "Re-enter President credentials, current authenticator code and a reason.", http.StatusBadRequest)
		return
	}
	if !s.attempts.allow("agent-config:" + clientIP(r)) {
		http.Error(w, "Too many attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
	acc, accountErr := s.presidentAccount(r.Context(), actor)
	secret, secretErr := s.decryptTOTP(acc.TOTPSecretCiphertext)
	if err != nil || session.User.ID != actor || accountErr != nil || secretErr != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
		http.Error(w, "Reauthentication failed.", http.StatusUnauthorized)
		return
	}
	body := mustJSON(map[string]any{"p_actor": actor, "p_agent": key, "p_status": in.Status, "p_model": in.Model, "p_budget": in.Budget, "p_tools_enabled": in.ToolsEnabled, "p_tools_disabled": in.ToolsDisabled, "p_reason": strings.TrimSpace(in.Reason)})
	var result any
	if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/president_update_agent_config", s.cfg.serviceKey, "", body, &result); err != nil {
		http.Error(w, "Agent configuration update was rejected.", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "agent_key": key})
}

func (s *server) ecosystemHiringApplications(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "ecosystem_job_applications", "select=id,arm,job_posting_id,full_name,primary_stack,seniority_claimed,stage,overall_score,assigned_reviewer_id,created_at,updated_at,ecosystem_job_postings(title,slug)&order=created_at.desc&limit=1000")
	if err != nil {
		http.Error(w, "Cross-arm hiring data is unavailable. Apply the ecosystem recruitment migration.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) moveEcosystemHiringApplication(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	actor, role, err := s.requirePresident(r.Context(), r, w)
	if err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		http.Error(w, "Invalid application id.", http.StatusBadRequest)
		return
	}
	var in struct {
		Arm    string `json:"arm"`
		Stage  string `json:"stage"`
		Reason string `json:"reason"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !contains([]string{"elaccess", "elites", "elspace", "nexel"}, in.Arm) || len(strings.TrimSpace(in.Reason)) < 5 || len(in.Reason) > 1000 {
		http.Error(w, "Arm, stage and decision reason are required.", http.StatusBadRequest)
		return
	}
	body := mustJSON(map[string]any{"p_actor": actor, "p_arm": in.Arm, "p_application": id, "p_stage": in.Stage, "p_reason": strings.TrimSpace(in.Reason), "p_president_override": true})
	var result any
	if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/move_ecosystem_application", s.cfg.serviceKey, "", body, &result); err != nil {
		http.Error(w, "Application stage override was rejected.", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "application_id": id, "stage": in.Stage})
}

func (s *server) ecosystemHiringRequests(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "president_action_requests", "select=id,arm,requested_by,action,entity_type,entity_id,payload,reason,status,requested_at&arm=in.(elaccess,elites,elspace,nexel)&action=like.career_posting_*&status=eq.pending&order=requested_at.asc&limit=300")
	if err != nil {
		http.Error(w, "Career authorization requests are unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// elcodersApplications returns a deliberately limited review projection; resume
// text and contact details are not part of the global President listing.
func (s *server) elcodersApplications(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "elcoders_job_applications", "select=id,job_posting_id,full_name,primary_stack,seniority_claimed,stage,overall_score,assigned_reviewer_id,created_at,updated_at&order=created_at.desc&limit=500")
	if err != nil {
		http.Error(w, "EL CODERS recruitment data is unavailable. Apply the recruitment database migration.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) elcodersApplicationDetail(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		http.Error(w, "Invalid application id.", http.StatusBadRequest)
		return
	}
	applications, err := s.getRows(r.Context(), "elcoders_job_applications", "select=id,job_posting_id,applicant_id,full_name,email,phone,country,city,primary_stack,secondary_stacks,seniority_claimed,years_experience,github_url,portfolio_url,linkedin_url,resume_url,resume_text,stage,assigned_reviewer_id,assigned_interviewer_id,screening_score,technical_score,culture_fit_score,overall_score,created_at,updated_at&id=eq."+url.QueryEscape(id)+"&limit=1")
	if err != nil {
		http.Error(w, "Application details are unavailable.", http.StatusServiceUnavailable)
		return
	}
	if len(applications) != 1 {
		http.Error(w, "Application not found.", http.StatusNotFound)
		return
	}
	if key, ok := applications[0]["resume_url"].(string); ok && key != "" {
		if signed, signErr := s.signElcodersResume(r.Context(), key); signErr == nil {
			applications[0]["resume_url"] = signed
		} else {
			applications[0]["resume_url"] = ""
		}
	}
	stages, _ := s.getRows(r.Context(), "elcoders_job_application_stages", "select=id,from_stage,to_stage,changed_at,changed_by,notes&application_id=eq."+url.QueryEscape(id)+"&order=changed_at.desc&limit=100")
	interviews, _ := s.getRows(r.Context(), "elcoders_job_interviews", "select=id,interview_type,scheduled_at,duration_min,meeting_url,interviewer_id,status,notes&application_id=eq."+url.QueryEscape(id)+"&order=scheduled_at.desc&limit=50")
	writeJSON(w, http.StatusOK, map[string]any{"application": applications[0], "stages": stages, "interviews": interviews})
}

func (s *server) signElcodersResume(ctx context.Context, objectKey string) (string, error) {
	if strings.Contains(objectKey, "..") || strings.Contains(objectKey, "/") || len(objectKey) > 100 {
		return "", errors.New("invalid resume object key")
	}
	body := []byte(`{"expiresIn":3600}`)
	var result struct {
		SignedURL string `json:"signedURL"`
	}
	err := s.supabase(ctx, http.MethodPost, "/storage/v1/object/sign/elcoders-resumes/"+url.PathEscape(objectKey), s.cfg.serviceKey, "", body, &result)
	if err != nil || result.SignedURL == "" {
		return "", errors.New("resume link unavailable")
	}
	if strings.HasPrefix(result.SignedURL, "http://") || strings.HasPrefix(result.SignedURL, "https://") {
		return result.SignedURL, nil
	}
	return s.cfg.url + "/storage/v1" + result.SignedURL, nil
}

func (s *server) moveElcodersApplication(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	actor, role, err := s.requirePresident(r.Context(), r, w)
	if err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		http.Error(w, "Invalid application id.", http.StatusBadRequest)
		return
	}
	var in struct {
		Stage  string `json:"stage"`
		Reason string `json:"reason"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(strings.TrimSpace(in.Reason)) < 5 || len(in.Reason) > 1000 {
		http.Error(w, "A stage and decision reason are required.", http.StatusBadRequest)
		return
	}
	body, _ := json.Marshal(map[string]any{"p_actor": actor, "p_application": id, "p_stage": in.Stage, "p_reason": strings.TrimSpace(in.Reason)})
	var result any
	if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/president_move_elcoders_application", s.cfg.serviceKey, "", body, &result); err != nil {
		http.Error(w, "Application stage change was rejected.", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "application_id": id, "stage": in.Stage})
}

func (s *server) scheduleElcodersInterview(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	actor, role, err := s.requirePresident(r.Context(), r, w)
	if err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		http.Error(w, "Invalid application id.", http.StatusBadRequest)
		return
	}
	var in struct {
		Type        string    `json:"interview_type"`
		ScheduledAt time.Time `json:"scheduled_at"`
		Duration    int       `json:"duration_min"`
		MeetingURL  string    `json:"meeting_url"`
		Notes       string    `json:"notes"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || (in.Type != "initial" && in.Type != "technical" && in.Type != "final") || in.ScheduledAt.Before(time.Now().Add(-time.Minute)) || in.Duration < 15 || in.Duration > 240 || len(in.Notes) > 2000 {
		http.Error(w, "Provide a valid interview type, future time, and duration from 15 to 240 minutes.", http.StatusBadRequest)
		return
	}
	rows, lookupErr := s.getRows(r.Context(), "elcoders_job_applications", "select=id,email,full_name,tracking_code,job_posting_id&id=eq."+url.QueryEscape(id)+"&limit=1")
	if lookupErr != nil {
		http.Error(w, "Could not verify application.", http.StatusServiceUnavailable)
		return
	}
	if len(rows) != 1 {
		http.Error(w, "Application not found.", http.StatusNotFound)
		return
	}
	err = s.supabase(r.Context(), http.MethodPost, "/rest/v1/elcoders_job_interviews", s.cfg.serviceKey, "", mustJSON(map[string]any{"application_id": id, "interview_type": in.Type, "scheduled_at": in.ScheduledAt.UTC(), "duration_min": in.Duration, "meeting_url": strings.TrimSpace(in.MeetingURL), "interviewer_id": actor, "notes": strings.TrimSpace(in.Notes)}), nil)
	if err != nil {
		http.Error(w, "Interview could not be scheduled.", http.StatusConflict)
		return
	}
	roleTitle := "EL CODERS"
	if posting, postErr := s.getRows(r.Context(), "elcoders_job_postings", "select=title&id=eq."+url.QueryEscape(fmt.Sprint(rows[0]["job_posting_id"]))+"&limit=1"); postErr == nil && len(posting) == 1 {
		roleTitle = fmt.Sprint(posting[0]["title"])
	}
	emailStatus := s.sendInterviewEmail(r.Context(), fmt.Sprint(rows[0]["email"]), fmt.Sprint(rows[0]["full_name"]), roleTitle, in.Type, in.ScheduledAt, in.Duration, strings.TrimSpace(in.MeetingURL), fmt.Sprint(rows[0]["tracking_code"]))
	writeJSON(w, http.StatusCreated, map[string]string{"status": "scheduled", "application_id": id, "email_status": emailStatus})
}

func (s *server) sendInterviewEmail(ctx context.Context, to, name, role, interviewType string, scheduled time.Time, duration int, meetingURL, trackingCode string) string {
	if s.cfg.mailAPIKey == "" || s.cfg.mailFrom == "" {
		return "not_configured"
	}
	trackingURL := s.cfg.publicSiteURL + "/careers/apply/status"
	data := map[string]any{"Name": name, "Role": role, "Type": strings.ReplaceAll(interviewType, "_", " "), "Time": scheduled.UTC().Format("Monday, 02 January 2006 at 15:04 UTC"), "Duration": duration, "MeetingURL": meetingURL, "TrackingURL": trackingURL, "TrackingCode": trackingCode}
	mailTemplate := template.Must(template.New("interview").Parse(`<html><body style="background:#04070e;color:#f1f5f9;font:16px Arial;padding:32px"><main style="max-width:600px;margin:auto;background:#070c17;padding:28px"><p style="color:#00d4ff">EL CODERS · Hiring</p><h1>Interview scheduled</h1><p>Hello {{.Name}},</p><p>Your {{.Type}} interview for <strong>{{.Role}}</strong> is scheduled for {{.Time}} ({{.Duration}} minutes).</p>{{if .MeetingURL}}<p><a href="{{.MeetingURL}}">Join the interview</a></p>{{end}}<p>Application tracking code: <strong>{{.TrackingCode}}</strong></p><p><a href="{{.TrackingURL}}">View application status</a></p></main></body></html>`))
	var rendered strings.Builder
	if err := mailTemplate.Execute(&rendered, data); err != nil {
		return "failed"
	}
	body := map[string]any{"from": s.cfg.mailFrom, "to": []string{to}, "subject": "Interview scheduled · EL CODERS", "html": rendered.String(), "text": fmt.Sprintf("Hello %s, your %s interview for %s is scheduled for %s (%d minutes). Tracking code: %s", name, interviewType, role, scheduled.UTC().Format(time.RFC1123), duration, trackingCode)}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", strings.NewReader(string(mustJSON(body))))
	if err != nil {
		return "failed"
	}
	request.Header.Set("Authorization", "Bearer "+s.cfg.mailAPIKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := s.cfg.client.Do(request)
	if err != nil {
		return "failed"
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "failed"
	}
	return "sent"
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

type server struct {
	cfg      config
	attempts limiter
}

func loadConfig() (config, error) {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("PRESIDENT_TOTP_ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		return config{}, errors.New("PRESIDENT_TOTP_ENCRYPTION_KEY must be base64 encoded 32-byte key")
	}
	url := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	anon, service := os.Getenv("SUPABASE_ANON_KEY"), os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	if url == "" || anon == "" || service == "" {
		return config{}, errors.New("SUPABASE_URL, SUPABASE_ANON_KEY and SUPABASE_SERVICE_ROLE_KEY are required")
	}
	origins := map[string]struct{}{}
	for _, origin := range strings.Split(os.Getenv("PRESIDENT_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins[origin] = struct{}{}
		}
	}
	if len(origins) == 0 {
		if os.Getenv("ENVIRONMENT") == "production" {
			return config{}, errors.New("PRESIDENT_ALLOWED_ORIGINS is required in production")
		}
		origins["http://localhost:3000"] = struct{}{}
	}
	return config{url: url, anonKey: anon, serviceKey: service, encKey: key, allowedOrigins: origins, mailAPIKey: os.Getenv("RESEND_API_KEY"), mailFrom: os.Getenv("ELCODERS_EMAIL_FROM"), publicSiteURL: strings.TrimRight(os.Getenv("ELCODERS_PUBLIC_SITE_URL"), "/"), client: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	if !s.attempts.allow(clientIP(r)) {
		http.Error(w, "Too many sign-in attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	var in loginRequest
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) {
		http.Error(w, "Email, password and a six-digit authenticator code are required.", http.StatusBadRequest)
		return
	}
	session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
	if err != nil || session.User.ID == "" {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	acc, err := s.presidentAccount(r.Context(), session.User.ID)
	if err != nil || !acc.TOTPVerified || (acc.Role != "president" && acc.Role != "president_deputy") {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	if !ipAllowed(clientIP(r), acc.IPAllowlist) {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	secret, err := s.decryptTOTP(acc.TOTPSecretCiphertext)
	if err != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	setSessionCookies(w, session)
	s.audit(r.Context(), session.User.ID, acc.Role, "auth.login", "president_session", nil, "success")
	writeJSON(w, http.StatusOK, map[string]string{"user_id": session.User.ID, "email": session.User.Email, "role": acc.Role})
}

// setupTOTP requires the provisioned account's verified Supabase password and
// returns a newly generated secret only while MFA has not been activated.
func (s *server) setupTOTP(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	if !s.attempts.allow("totp:" + clientIP(r)) {
		http.Error(w, "Too many setup attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	var in totpSetupRequest
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 {
		http.Error(w, "Email and password are required.", http.StatusBadRequest)
		return
	}
	session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
	if err != nil || session.User.ID == "" {
		http.Error(w, "Credentials were not accepted.", http.StatusUnauthorized)
		return
	}
	acc, err := s.presidentAccount(r.Context(), session.User.ID)
	if err != nil || (acc.Role != "president" && acc.Role != "president_deputy") || acc.TOTPVerified {
		http.Error(w, "TOTP enrollment is unavailable for this account.", http.StatusForbidden)
		return
	}
	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		http.Error(w, "Could not create authenticator secret.", http.StatusInternalServerError)
		return
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)
	ciphertext, err := s.encryptTOTP(secret)
	if err != nil {
		http.Error(w, "Could not store authenticator secret.", http.StatusInternalServerError)
		return
	}
	body, _ := json.Marshal(map[string]string{"totp_secret_ciphertext": ciphertext})
	path := "/rest/v1/president_accounts?user_id=eq." + url.QueryEscape(session.User.ID) + "&totp_verified=eq.false"
	if err := s.supabase(r.Context(), http.MethodPatch, path, s.cfg.serviceKey, "", body, nil); err != nil {
		http.Error(w, "Could not store authenticator secret.", http.StatusServiceUnavailable)
		return
	}
	label := url.QueryEscape("EL VERSE President:" + session.User.Email)
	issuer := url.QueryEscape("EL VERSE President")
	uri := "otpauth://totp/" + label + "?secret=" + secret + "&issuer=" + issuer + "&algorithm=SHA1&digits=6&period=30"
	s.audit(r.Context(), session.User.ID, acc.Role, "auth.totp.setup", "president_account", nil, "success")
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_uri": uri})
}

func (s *server) verifyTOTPEnrollment(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	if !s.attempts.allow("totp:" + clientIP(r)) {
		http.Error(w, "Too many verification attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	var in totpVerifyRequest
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) {
		http.Error(w, "Email, password and authenticator code are required.", http.StatusBadRequest)
		return
	}
	session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
	if err != nil || session.User.ID == "" {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	acc, err := s.presidentAccount(r.Context(), session.User.ID)
	if err != nil || (acc.Role != "president" && acc.Role != "president_deputy") || acc.TOTPVerified {
		http.Error(w, "TOTP enrollment is unavailable for this account.", http.StatusForbidden)
		return
	}
	secret, err := s.decryptTOTP(acc.TOTPSecretCiphertext)
	if err != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
		http.Error(w, "Credentials or authenticator code were not accepted.", http.StatusUnauthorized)
		return
	}
	body, _ := json.Marshal(map[string]bool{"totp_verified": true})
	path := "/rest/v1/president_accounts?user_id=eq." + url.QueryEscape(session.User.ID) + "&totp_verified=eq.false"
	if err := s.supabase(r.Context(), http.MethodPatch, path, s.cfg.serviceKey, "", body, nil); err != nil {
		http.Error(w, "Could not activate authenticator verification.", http.StatusServiceUnavailable)
		return
	}
	s.audit(r.Context(), session.User.ID, acc.Role, "auth.totp.verified", "president_account", nil, "success")
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	if id, role, err := s.requirePresident(r.Context(), r, w); err == nil {
		s.audit(r.Context(), id, role, "auth.logout", "president_session", nil, "success")
	}
	clearCookie(w, "president_access")
	clearCookie(w, "president_refresh")
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) refresh(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	cookie, err := r.Cookie("president_refresh")
	if err != nil || cookie.Value == "" {
		http.Error(w, "President session expired.", http.StatusUnauthorized)
		return
	}
	session, err := s.refreshGrant(r.Context(), cookie.Value)
	if err != nil || session.User.ID == "" {
		clearCookie(w, "president_access")
		clearCookie(w, "president_refresh")
		http.Error(w, "President session expired.", http.StatusUnauthorized)
		return
	}
	acc, err := s.presidentAccount(r.Context(), session.User.ID)
	if err != nil || !acc.TOTPVerified || !ipAllowed(clientIP(r), acc.IPAllowlist) {
		clearCookie(w, "president_access")
		clearCookie(w, "president_refresh")
		http.Error(w, "President access is unavailable.", http.StatusUnauthorized)
		return
	}
	setSessionCookies(w, session)
	writeJSON(w, http.StatusOK, map[string]string{"role": acc.Role})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	id, role, err := s.requirePresident(r.Context(), r, w)
	if err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"user_id": id, "role": role})
}

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	if _, _, err := s.requirePresident(r.Context(), r, w); err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	today := time.Now().UTC().Format("2006-01-02")
	users := s.countRows(r.Context(), "profiles", "select=user_id")
	alerts := s.countRows(r.Context(), "kill_switches", "select=id&active=eq.true")
	agents := s.countRows(r.Context(), "ai_agent_config", "select=id&status=eq.active")
	totalAgents := s.countRows(r.Context(), "ai_agent_config", "select=id")
	moderation := s.countRows(r.Context(), "nexel_moderation_queue", "select=id&status=eq.pending")
	revenue := s.revenueToday(r.Context(), today)
	elcodersProjects := s.countRows(r.Context(), "elcoders_projects", "select=id")
	elcodersActiveProjects := s.countRows(r.Context(), "elcoders_projects", "select=id&status=eq.in_progress")
	elcodersDevelopersPending := s.countRows(r.Context(), "user_roles", "select=id&arm=eq.elcoders&status=eq.pending&role=in.(developer_senior,developer_junior)")
	writeJSON(w, http.StatusOK, map[string]any{"total_users": users, "active_alerts": alerts, "agents_active": agents, "agents_total": totalAgents, "moderation_pending": moderation, "revenue_today": revenue, "elcoders_projects": elcodersProjects, "elcoders_active_projects": elcodersActiveProjects, "elcoders_developers_pending": elcodersDevelopersPending})
}

func (s *server) elcodersDeveloperApplications(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "user_roles", "select=id,user_id,role,status,granted_at&arm=eq.elcoders&status=eq.pending&role=in.(developer_senior,developer_junior)&order=granted_at.asc&limit=200")
	if err != nil {
		http.Error(w, "ELCODERS developer applications are unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) reviewElcodersDeveloper(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sameOrigin(w, r) {
			return
		}
		actorID, role, err := s.requirePresident(r.Context(), r, w)
		if err != nil || role != "president" {
			http.Error(w, "Only the President may review ELCODERS developer applications.", http.StatusForbidden)
			return
		}
		userID := r.PathValue("user")
		if !validUUID(userID) {
			http.Error(w, "Invalid applicant.", http.StatusBadRequest)
			return
		}
		if !s.attempts.allow("elcoders-application:" + clientIP(r)) {
			http.Error(w, "Too many attempts. Try again later.", http.StatusTooManyRequests)
			return
		}
		var in promotionReviewRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) || len(strings.TrimSpace(in.Reason)) < 5 || len(in.Reason) > 1000 {
			http.Error(w, "Re-enter password, current authenticator code, and a review reason.", http.StatusBadRequest)
			return
		}
		session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
		acc, accountErr := s.presidentAccount(r.Context(), actorID)
		secret, secretErr := s.decryptTOTP(acc.TOTPSecretCiphertext)
		if err != nil || session.User.ID != actorID || accountErr != nil || secretErr != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
			http.Error(w, "Reauthentication failed.", http.StatusUnauthorized)
			return
		}
		body, _ := json.Marshal(map[string]any{"p_actor": actorID, "p_user": userID, "p_decision": decision, "p_reason": strings.TrimSpace(in.Reason)})
		var result any
		if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/president_review_elcoders_application", s.cfg.serviceKey, "", body, &result); err != nil {
			http.Error(w, "Developer application review could not be completed.", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": decision, "user_id": userID})
	}
}

func (s *server) elcodersActionRequests(w http.ResponseWriter, r *http.Request) {
	if _, role, err := s.requirePresident(r.Context(), r, w); err != nil || role != "president" {
		http.Error(w, "President authentication required.", http.StatusForbidden)
		return
	}
	rows, err := s.getRows(r.Context(), "president_action_requests", "select=id,requested_by,action,entity_type,entity_id,payload,reason,status,requested_at&arm=eq.elcoders&status=eq.pending&order=requested_at.asc&limit=200")
	if err != nil {
		http.Error(w, "ELCODERS action requests are unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) reviewElcodersActionRequest(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sameOrigin(w, r) {
			return
		}
		actorID, role, err := s.requirePresident(r.Context(), r, w)
		if err != nil || role != "president" {
			http.Error(w, "Only the President may review ELCODERS action requests.", http.StatusForbidden)
			return
		}
		requestID := r.PathValue("id")
		if !validUUID(requestID) {
			http.Error(w, "Invalid action request.", http.StatusBadRequest)
			return
		}
		if !s.attempts.allow("elcoders-action-request:" + clientIP(r)) {
			http.Error(w, "Too many attempts. Try again later.", http.StatusTooManyRequests)
			return
		}
		var in promotionReviewRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) || len(strings.TrimSpace(in.Reason)) < 5 || len(in.Reason) > 1000 {
			http.Error(w, "Re-enter password, current authenticator code, and a review reason.", http.StatusBadRequest)
			return
		}
		session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
		acc, accountErr := s.presidentAccount(r.Context(), actorID)
		secret, secretErr := s.decryptTOTP(acc.TOTPSecretCiphertext)
		if err != nil || session.User.ID != actorID || accountErr != nil || secretErr != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
			http.Error(w, "Reauthentication failed.", http.StatusUnauthorized)
			return
		}
		body, _ := json.Marshal(map[string]any{"p_actor": actorID, "p_request": requestID, "p_decision": decision, "p_reason": strings.TrimSpace(in.Reason)})
		var result any
		if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/president_review_action_request", s.cfg.serviceKey, "", body, &result); err != nil {
			http.Error(w, "ELCODERS action review could not be completed.", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": decision, "request_id": requestID})
	}
}

func (s *server) arms(w http.ResponseWriter, r *http.Request) {
	if _, _, err := s.requirePresident(r.Context(), r, w); err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	arms := []string{"elites", "elcoders", "elspace", "elaccess", "nexel"}
	rows := make([]map[string]any, 0, len(arms))
	for _, arm := range arms {
		rows = append(rows, map[string]any{"arm": arm, "users": s.countRows(r.Context(), "user_roles", "select=user_id&arm=eq."+arm), "active_users": s.countRows(r.Context(), "user_roles", "select=user_id&arm=eq."+arm+"&status=eq.active"), "revenue_today": s.revenueByArm(r.Context(), arm, time.Now().UTC().Format("2006-01-02"))})
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) promotionRequests(w http.ResponseWriter, r *http.Request) {
	if _, _, err := s.requirePresident(r.Context(), r, w); err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	rows, err := s.getRows(r.Context(), "president_promotion_requests", "select=id,subject_user_id,requested_by,arm,current_role,target_role,reason,status,requested_at&status=eq.pending&order=requested_at.asc&limit=200")
	if err != nil {
		http.Error(w, "Promotion requests are unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) reviewPromotion(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sameOrigin(w, r) {
			return
		}
		actorID, role, err := s.requirePresident(r.Context(), r, w)
		if err != nil || role != "president" {
			http.Error(w, "Only the President may approve or reject promotion requests.", http.StatusForbidden)
			return
		}
		if !s.attempts.allow("promotion:" + clientIP(r)) {
			http.Error(w, "Too many attempts. Try again later.", http.StatusTooManyRequests)
			return
		}
		var in promotionReviewRequest
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || !strings.Contains(in.Email, "@") || len(in.Password) < 8 || !validTOTPInput(in.TOTP) || len(in.Reason) > 4000 {
			http.Error(w, "Re-enter password, current authenticator code, and a review reason.", http.StatusBadRequest)
			return
		}
		session, err := s.passwordGrant(r.Context(), in.Email, in.Password)
		acc, accountErr := s.presidentAccount(r.Context(), actorID)
		secret, secretErr := s.decryptTOTP(acc.TOTPSecretCiphertext)
		if err != nil || session.User.ID != actorID || accountErr != nil || secretErr != nil || !verifyTOTP(secret, in.TOTP, time.Now()) {
			http.Error(w, "Reauthentication failed.", http.StatusUnauthorized)
			return
		}
		body, _ := json.Marshal(map[string]any{"p_request_id": r.PathValue("id"), "p_actor_id": actorID, "p_decision": decision, "p_reason": in.Reason})
		var result map[string]any
		if err := s.supabase(r.Context(), http.MethodPost, "/rest/v1/rpc/president_review_promotion", s.cfg.serviceKey, "", body, &result); err != nil {
			http.Error(w, "Promotion review could not be completed.", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func (s *server) eventHistory(w http.ResponseWriter, r *http.Request) {
	if _, _, err := s.requirePresident(r.Context(), r, w); err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n < 101 {
		limit = n
	}
	rows, err := s.getRows(r.Context(), "president_event_stream", "select=id,arm,table_name,action,entity_id,payload,created_at&order=id.desc&limit="+strconv.Itoa(limit))
	if err != nil {
		http.Error(w, "Event history is unavailable.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *server) eventStream(w http.ResponseWriter, r *http.Request) {
	id, _, err := s.requirePresident(r.Context(), r, w)
	if err != nil {
		http.Error(w, "President authentication required.", http.StatusUnauthorized)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming is not supported.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	lastID := int64(0)
	_, _ = fmt.Fprint(w, "retry: 1500\n\n")
	flusher.Flush()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			rows, err := s.getRows(r.Context(), "president_event_stream", "select=id,arm,table_name,action,entity_id,payload,created_at&id=gt."+strconv.FormatInt(lastID, 10)+"&order=id.asc&limit=200")
			if err != nil {
				_, _ = fmt.Fprint(w, ": poll failed\n\n")
				flusher.Flush()
				continue
			}
			for _, row := range rows {
				eventID, _ := row["id"].(float64)
				if int64(eventID) > lastID {
					lastID = int64(eventID)
				}
				data, _ := json.Marshal(row)
				_, _ = fmt.Fprintf(w, "id: %d\nevent: mutation\ndata: %s\n\n", int64(eventID), data)
			}
			flusher.Flush()
			if !s.isPresidentActive(r.Context(), id) {
				return
			}
		}
	}
}

func (s *server) requirePresident(ctx context.Context, r *http.Request, w http.ResponseWriter) (string, string, error) {
	access, err := r.Cookie("president_access")
	if err == nil && access.Value != "" {
		user, err := s.authUser(ctx, access.Value)
		if err == nil {
			acc, err := s.presidentAccount(ctx, user.ID)
			if err == nil && acc.TOTPVerified && (acc.Role == "president" || acc.Role == "president_deputy") && ipAllowed(clientIP(r), acc.IPAllowlist) {
				return user.ID, acc.Role, nil
			}
		}
	}
	refresh, err := r.Cookie("president_refresh")
	if err != nil || refresh.Value == "" {
		return "", "", errors.New("session expired")
	}
	session, err := s.refreshGrant(ctx, refresh.Value)
	if err != nil || session.User.ID == "" {
		return "", "", errors.New("session expired")
	}
	acc, err := s.presidentAccount(ctx, session.User.ID)
	if err != nil || !acc.TOTPVerified || !ipAllowed(clientIP(r), acc.IPAllowlist) {
		return "", "", errors.New("president account inactive")
	}
	if w != nil {
		setSessionCookies(w, session)
	}
	return session.User.ID, acc.Role, nil
}

func (s *server) isPresidentActive(ctx context.Context, userID string) bool {
	acc, err := s.presidentAccount(ctx, userID)
	return err == nil && acc.TOTPVerified
}

func (s *server) passwordGrant(ctx context.Context, email, password string) (authSession, error) {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	var session authSession
	err := s.supabase(ctx, http.MethodPost, "/auth/v1/token?grant_type=password", s.cfg.anonKey, "", body, &session)
	return session, err
}

func (s *server) refreshGrant(ctx context.Context, refreshToken string) (authSession, error) {
	body, _ := json.Marshal(map[string]string{"refresh_token": refreshToken})
	var session authSession
	err := s.supabase(ctx, http.MethodPost, "/auth/v1/token?grant_type=refresh_token", s.cfg.anonKey, "", body, &session)
	return session, err
}

func (s *server) authUser(ctx context.Context, access string) (identity, error) {
	var user identity
	err := s.supabase(ctx, http.MethodGet, "/auth/v1/user", s.cfg.anonKey, access, nil, &user)
	if err == nil && user.ID == "" {
		err = errors.New("empty auth identity")
	}
	return user, err
}

func (s *server) presidentAccount(ctx context.Context, userID string) (account, error) {
	rows, err := s.getRows(ctx, "president_accounts", "select=user_id,role,totp_secret_ciphertext,totp_verified,ip_allowlist&user_id=eq."+url.QueryEscape(userID)+"&limit=1")
	if err != nil || len(rows) != 1 {
		return account{}, errors.New("president account not found")
	}
	b, _ := json.Marshal(rows[0])
	var acc account
	if err := json.Unmarshal(b, &acc); err != nil {
		return account{}, err
	}
	return acc, nil
}

func (s *server) decryptTOTP(ciphertext string) (string, error) {
	if !strings.HasPrefix(ciphertext, "v1:") {
		return "", errors.New("unsupported TOTP ciphertext")
	}
	packed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, "v1:"))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.cfg.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(packed) < gcm.NonceSize() {
		return "", errors.New("invalid TOTP secret ciphertext")
	}
	plain, err := gcm.Open(nil, packed[:gcm.NonceSize()], packed[gcm.NonceSize():], []byte("president_accounts.totp_secret"))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *server) encryptTOTP(secret string) (string, error) {
	block, err := aes.NewCipher(s.cfg.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	packed := append(nonce, gcm.Seal(nil, nonce, []byte(secret), []byte("president_accounts.totp_secret"))...)
	return "v1:" + base64.StdEncoding.EncodeToString(packed), nil
}

func verifyTOTP(secret, code string, now time.Time) bool {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || !validTOTPInput(code) {
		return false
	}
	step := now.Unix() / 30
	for offset := int64(-1); offset <= 1; offset++ {
		var counter [8]byte
		binary.BigEndian.PutUint64(counter[:], uint64(step+offset))
		mac := hmac.New(sha1.New, key)
		_, _ = mac.Write(counter[:])
		sum := mac.Sum(nil)
		index := sum[len(sum)-1] & 0x0f
		value := (uint32(sum[index])&0x7f)<<24 | (uint32(sum[index+1])&0xff)<<16 | (uint32(sum[index+2])&0xff)<<8 | uint32(sum[index+3])&0xff
		candidate := fmt.Sprintf("%06d", value%1000000)
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

func validTOTPInput(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if char != '-' {
				return false
			}
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func ipAllowed(raw string, allowlist []string) bool {
	if len(allowlist) == 0 {
		return true
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return false
	}
	for _, entry := range allowlist {
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			if addr, parseErr := netip.ParseAddr(entry); parseErr == nil && addr == ip {
				return true
			}
			continue
		}
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (l *limiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.entries[key][:0]
	for _, ts := range l.entries[key] {
		if now.Sub(ts) < time.Minute {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= 5 {
		l.entries[key] = kept
		return false
	}
	l.entries[key] = append(kept, now)
	return true
}

func setSessionCookies(w http.ResponseWriter, session authSession) {
	accessAge := session.ExpiresIn
	if accessAge <= 0 || accessAge > 900 {
		accessAge = 900
	}
	http.SetCookie(w, &http.Cookie{Name: "president_access", Value: session.AccessToken, Path: "/v1/president", MaxAge: accessAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	http.SetCookie(w, &http.Cookie{Name: "president_refresh", Value: session.RefreshToken, Path: "/v1/president", MaxAge: 7 * 24 * 60 * 60, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/v1/president", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func (s *server) sameOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if _, ok := s.cfg.allowedOrigins[origin]; !ok {
		http.Error(w, "Forbidden origin.", http.StatusForbidden)
		return false
	}
	return true
}

func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if _, ok := s.cfg.allowedOrigins[origin]; !ok {
				http.Error(w, "Forbidden origin.", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if os.Getenv("ENVIRONMENT") == "production" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) supabase(ctx context.Context, method, path, key, access string, body []byte, out any) error {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.url+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", key)
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.cfg.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Supabase returned status %d", resp.StatusCode)
	}
	if out == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func (s *server) getRows(ctx context.Context, table, query string) ([]map[string]any, error) {
	var rows []map[string]any
	err := s.supabase(ctx, http.MethodGet, "/rest/v1/"+table+"?"+query, s.cfg.serviceKey, "", nil, &rows)
	return rows, err
}

func (s *server) countRows(ctx context.Context, table, query string) int {
	rows, err := s.getRows(ctx, table, query+"&limit=10000")
	if err != nil {
		return 0
	}
	return len(rows)
}

func (s *server) revenueToday(ctx context.Context, today string) string {
	return s.revenueByArm(ctx, "", today)
}

func (s *server) revenueByArm(ctx context.Context, arm, today string) string {
	query := "select=amount&status=eq.success&created_at=gte." + today + "T00:00:00Z&created_at=lt." + time.Now().UTC().Add(24*time.Hour).Format("2006-01-02") + "T00:00:00Z&limit=10000"
	if arm != "" {
		query += "&arm=eq." + url.QueryEscape(arm)
	}
	rows, err := s.getRows(ctx, "payments", query)
	if err != nil {
		return "0.00"
	}
	total := new(big.Rat)
	for _, row := range rows {
		value, ok := row["amount"].(string)
		if !ok {
			if f, valid := row["amount"].(float64); valid && !math.IsInf(f, 0) && !math.IsNaN(f) {
				value = strconv.FormatFloat(f, 'f', 2, 64)
			}
		}
		r, ok := new(big.Rat).SetString(value)
		if ok {
			total.Add(total, r)
		}
	}
	return total.FloatString(2)
}

func (s *server) audit(ctx context.Context, actorID, role, action, entityType string, entityID *string, status string) {
	row := map[string]any{"actor_id": actorID, "actor_role": role, "actor_arm": "president", "action": action, "entity_type": entityType, "payload": map[string]any{}, "status": status}
	if entityID != nil {
		row["entity_id"] = *entityID
	}
	body, _ := json.Marshal(row)
	_ = s.supabase(ctx, http.MethodPost, "/rest/v1/global_audit_log", s.cfg.serviceKey, "", body, nil)
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
