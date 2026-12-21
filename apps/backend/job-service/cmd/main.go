package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
)

var arms = map[string]bool{"elaccess": true, "elites": true, "elspace": true, "nexel": true}

type service struct {
	url, anon, key string
	origins        map[string]bool
	client         *http.Client
}

func main() {
	origins := map[string]bool{}
	for _, origin := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if value := strings.TrimRight(strings.TrimSpace(origin), "/"); value != "" {
			origins[value] = true
		}
	}
	if len(origins) == 0 {
		for _, origin := range []string{"http://localhost:3000", "http://localhost:3001", "http://localhost:3002", "http://localhost:3003"} {
			origins[origin] = true
		}
	}
	s := service{url: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"), anon: os.Getenv("SUPABASE_ANON_KEY"), key: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"), origins: origins, client: &http.Client{Timeout: 12 * time.Second}}
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, map[string]string{"status": "ok", "service": "job-service"})
	})
	m.HandleFunc("GET /v1/{arm}/careers/postings", s.listPostings)
	m.HandleFunc("GET /v1/{arm}/careers/status", s.careerStatus)
	m.HandleFunc("GET /v1/{arm}/careers/postings/events", s.postingEvents)
	m.HandleFunc("GET /v1/{arm}/careers/postings/{slug}", s.getPosting)
	m.HandleFunc("POST /v1/{arm}/careers/apply", s.apply)
	m.HandleFunc("POST /v1/{arm}/careers/resumes", s.uploadResume)
	m.HandleFunc("GET /v1/{arm}/careers/status/{code}", s.status)
	m.HandleFunc("POST /v1/{arm}/admin/careers/postings", s.requestPostingChange)
	m.HandleFunc("PATCH /v1/{arm}/admin/careers/postings/{id}", s.requestPostingChange)
	m.HandleFunc("DELETE /v1/{arm}/admin/careers/postings/{id}", s.requestPostingChange)
	m.HandleFunc("GET /v1/{arm}/admin/careers/applications", s.listApplications)
	m.HandleFunc("POST /v1/{arm}/admin/careers/applications/{id}/stage", s.moveStage)
	port := os.Getenv("PORT")
	if port == "" {
		port = "10015"
	}
	log.Printf("career service listening on :%s", port)
	log.Fatal((&http.Server{Addr: ":" + port, Handler: securityHeaders(cors(origins, m)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}

func armOf(r *http.Request) (string, bool) { a := r.PathValue("arm"); return a, arms[a] }
func (s service) listPostings(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	var rows []map[string]any
	path := "ecosystem_job_postings?select=id,arm,title,slug,description,responsibilities,requirements,stack,seniority,employment_type,location,remote_ok,salary_min,salary_max,currency,openings,published_at,updated_at&arm=eq." + a + "&status=eq.open&order=published_at.desc"
	if err := s.db(r.Context(), http.MethodGet, path, nil, &rows); err != nil {
		fail(w, 503, "Career listings are unavailable")
		return
	}
	respond(w, 200, rows)
}
func (s service) careerStatus(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	respond(w, 200, map[string]any{"acceptingApplications": !s.recruitmentPaused(r.Context(), a)})
}
func (s service) getPosting(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	slug := strings.TrimSpace(r.PathValue("slug"))
	if !ok || slug == "" || len(slug) > 120 {
		fail(w, 404, "Open role not found")
		return
	}
	var rows []map[string]any
	path := "ecosystem_job_postings?select=id,arm,title,slug,description,responsibilities,requirements,stack,seniority,employment_type,location,remote_ok,salary_min,salary_max,currency,openings,published_at&arm=eq." + a + "&status=eq.open&slug=eq." + url.QueryEscape(slug) + "&limit=1"
	if err := s.db(r.Context(), http.MethodGet, path, nil, &rows); err != nil || len(rows) != 1 {
		fail(w, 404, "Open role not found")
		return
	}
	respond(w, 200, rows[0])
}
func (s service) postingEvents(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "Live listings unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	last := ""
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			var rows []map[string]any
			path := "ecosystem_job_postings?select=id,arm,title,slug,description,responsibilities,requirements,stack,seniority,employment_type,location,remote_ok,salary_min,salary_max,currency,openings,published_at,updated_at&arm=eq." + a + "&status=eq.open&order=published_at.desc"
			if err := s.db(r.Context(), http.MethodGet, path, nil, &rows); err != nil {
				_, _ = fmt.Fprint(w, ": feed unavailable\n\n")
				flusher.Flush()
				continue
			}
			data, _ := json.Marshal(rows)
			snapshot := string(data)
			if snapshot != last {
				_, _ = fmt.Fprintf(w, "event: postings_changed\ndata: %s\n\n", data)
				last = snapshot
				flusher.Flush()
			}
		}
	}
}
func (s service) apply(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	if s.recruitmentPaused(r.Context(), a) {
		fail(w, 503, "Applications are temporarily paused by the President")
		return
	}
	var in struct {
		PostingID            string `json:"jobPostingId"`
		Name                 string `json:"fullName"`
		Email                string `json:"email"`
		Phone                string `json:"phone"`
		Country              string `json:"country"`
		City                 string `json:"city"`
		Stack                string `json:"primaryStack"`
		Seniority            string `json:"seniorityClaimed"`
		Years                *int   `json:"yearsExperience"`
		ResumeKey            string `json:"resumeKey"`
		ApplicationLetterKey string `json:"applicationLetterKey"`
		ResumeText           string `json:"resumeText"`
		CoverLetter          string `json:"coverLetterText"`
		GitHub               string `json:"githubUrl"`
		Portfolio            string `json:"portfolioUrl"`
		LinkedIn             string `json:"linkedinUrl"`
	}
	if !decode(w, r, &in) {
		fail(w, 400, "Invalid application")
		return
	}
	addr, mailErr := mail.ParseAddress(in.Email)
	if !validUUID(in.PostingID) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 160 || mailErr != nil || addr.Address != in.Email || len(in.ResumeText) > 200000 || len(in.CoverLetter) > 10000 || !validUUID(strings.TrimSuffix(in.ResumeKey, ".pdf")) || !strings.HasSuffix(in.ResumeKey, ".pdf") || !validUUID(strings.TrimSuffix(in.ApplicationLetterKey, ".pdf")) || !strings.HasSuffix(in.ApplicationLetterKey, ".pdf") {
		fail(w, 400, "Name, valid email, open role, CV and application letter PDFs are required")
		return
	}
	var postings []map[string]any
	if err := s.db(r.Context(), http.MethodGet, "ecosystem_job_postings?select=id&arm=eq."+a+"&id=eq."+in.PostingID+"&status=eq.open&limit=1", nil, &postings); err != nil || len(postings) != 1 {
		fail(w, 404, "Open role not found")
		return
	}
	code, err := trackingCode()
	if err != nil {
		fail(w, 500, "Could not create tracking code")
		return
	}
	userID := ""
	if u, e := s.identity(r); e == nil {
		userID = u.ID
	}
	row := map[string]any{"arm": a, "job_posting_id": in.PostingID, "applicant_id": nullable(userID), "full_name": strings.TrimSpace(in.Name), "email": strings.TrimSpace(in.Email), "phone": nullable(in.Phone), "country": nullable(in.Country), "city": nullable(in.City), "primary_stack": strings.TrimSpace(in.Stack), "seniority_claimed": in.Seniority, "years_experience": in.Years, "resume_key": in.ResumeKey, "application_letter_key": in.ApplicationLetterKey, "resume_text": in.ResumeText, "cover_letter_text": in.CoverLetter, "github_url": nullable(in.GitHub), "portfolio_url": nullable(in.Portfolio), "linkedin_url": nullable(in.LinkedIn), "tracking_code": code}
	var created []map[string]any
	if err := s.db(r.Context(), http.MethodPost, "ecosystem_job_applications", row, &created); err != nil || len(created) != 1 {
		fail(w, 503, "Application could not be saved")
		return
	}
	respond(w, 201, map[string]any{"applicationId": created[0]["id"], "trackingCode": code})
}
func (s service) uploadResume(w http.ResponseWriter, r *http.Request) {
	if _, ok := armOf(r); !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (5<<20)+(64<<10))
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		fail(w, 400, "Upload a PDF resume up to 5 MB")
		return
	}
	field := "resume"
	if r.FormValue("document_type") == "application_letter" {
		field = "application_letter"
	}
	f, h, err := r.FormFile(field)
	if err != nil {
		fail(w, 400, "PDF document is required")
		return
	}
	defer f.Close()
	if h.Size > 5<<20 {
		fail(w, 413, "PDF document must be 5 MB or smaller")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, (5<<20)+1))
	if err != nil || len(data) > 5<<20 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		fail(w, 400, "A valid PDF document is required")
		return
	}
	key := uuidString() + ".pdf"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.url+"/storage/v1/object/ecosystem-resumes/"+key, bytes.NewReader(data))
	if err != nil {
		fail(w, 500, "Resume upload failed")
		return
	}
	req.Header.Set("apikey", s.key)
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Content-Type", "application/pdf")
	req.Header.Set("x-upsert", "false")
	res, err := s.client.Do(req)
	if err != nil {
		fail(w, 503, "Resume storage is unavailable")
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		fail(w, 503, "Resume storage is unavailable")
		return
	}
	if field == "resume" {
		respond(w, 201, map[string]string{"resumeKey": key})
	} else {
		respond(w, 201, map[string]string{"applicationLetterKey": key})
	}
}
func (s service) status(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	code := strings.TrimSpace(r.PathValue("code"))
	if !ok || len(code) < 12 || len(code) > 40 {
		fail(w, 404, "Application not found")
		return
	}
	var rows []map[string]any
	path := "ecosystem_job_applications?select=arm,tracking_code,stage,created_at,updated_at,ecosystem_job_postings(title,slug)&arm=eq." + a + "&tracking_code=eq." + url.QueryEscape(code) + "&limit=1"
	if err := s.db(r.Context(), http.MethodGet, path, nil, &rows); err != nil || len(rows) != 1 {
		fail(w, 404, "Application not found")
		return
	}
	respond(w, 200, rows[0])
}
func (s service) requestPostingChange(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	if s.recruitmentPaused(r.Context(), a) {
		fail(w, 503, "Recruitment changes are temporarily paused by the President")
		return
	}
	u, err := s.authorizeMD(r, a)
	if err != nil {
		fail(w, 403, "MFA verified arm managing director required")
		return
	}
	action := map[string]string{http.MethodPost: "create", http.MethodPatch: "update", http.MethodDelete: "close"}[r.Method]
	id := r.PathValue("id")
	if action == "create" {
		id = uuidString()
	}
	if !validUUID(id) {
		fail(w, 400, "Invalid posting id")
		return
	}
	payload := map[string]any{}
	if action != "close" {
		var in struct {
			Title            string   `json:"title"`
			Slug             string   `json:"slug"`
			Description      string   `json:"description"`
			Responsibilities []string `json:"responsibilities"`
			Requirements     []string `json:"requirements"`
			Stack            string   `json:"stack"`
			Seniority        string   `json:"seniority"`
			Type             string   `json:"employmentType"`
			Location         string   `json:"location"`
			Remote           bool     `json:"remoteOk"`
			SalaryMin        any      `json:"salaryMin"`
			SalaryMax        any      `json:"salaryMax"`
			Currency         string   `json:"currency"`
			Openings         int      `json:"openings"`
		}
		if !decode(w, r, &in) {
			fail(w, 400, "Invalid job posting")
			return
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
		if in.Title == "" || len(in.Title) > 160 || in.Slug == "" || len(in.Slug) > 120 || in.Description == "" || len(in.Description) > 20000 || in.Openings < 1 || in.Openings > 100 || !oneOf(in.Seniority, "intern", "junior", "mid", "senior", "lead", "principal") || !oneOf(in.Type, "full_time", "contract", "part_time", "internship") {
			fail(w, 400, "Complete the role title, slug, description, seniority, type and openings")
			return
		}
		payload = map[string]any{"title": in.Title, "slug": in.Slug, "description": in.Description, "responsibilities": in.Responsibilities, "requirements": in.Requirements, "stack": in.Stack, "seniority": in.Seniority, "employment_type": in.Type, "location": nullable(in.Location), "remote_ok": in.Remote, "salary_min": in.SalaryMin, "salary_max": in.SalaryMax, "currency": in.Currency, "openings": in.Openings}
	}
	var requestID string
	args := map[string]any{"p_actor": u.ID, "p_arm": a, "p_id": id, "p_action": action, "p_payload": payload, "p_reason": "Career posting change submitted by arm managing director"}
	if err := s.db(r.Context(), http.MethodPost, "rpc/request_ecosystem_job_change", args, &requestID); err != nil {
		fail(w, 409, "Career change request was rejected")
		return
	}
	respond(w, 202, map[string]string{"requestId": requestID, "status": "pending_president_approval"})
}
func (s service) listApplications(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	if _, err := s.authorizeMD(r, a); err != nil {
		fail(w, 403, "MFA verified arm managing director required")
		return
	}
	var rows []map[string]any
	path := "ecosystem_job_applications?select=id,arm,job_posting_id,full_name,primary_stack,seniority_claimed,stage,overall_score,assigned_reviewer_id,created_at,updated_at,ecosystem_job_postings(title,slug)&arm=eq." + a + "&order=created_at.desc&limit=500"
	if err := s.db(r.Context(), http.MethodGet, path, nil, &rows); err != nil {
		fail(w, 503, "Recruitment pipeline unavailable")
		return
	}
	respond(w, 200, rows)
}
func (s service) moveStage(w http.ResponseWriter, r *http.Request) {
	a, ok := armOf(r)
	if !ok {
		fail(w, 404, "Unknown arm")
		return
	}
	if s.recruitmentPaused(r.Context(), a) {
		fail(w, 503, "Recruitment changes are temporarily paused by the President")
		return
	}
	u, err := s.authorizeMD(r, a)
	if err != nil {
		fail(w, 403, "MFA verified arm managing director required")
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, 400, "Invalid application id")
		return
	}
	var in struct {
		Stage  string `json:"stage"`
		Reason string `json:"reason"`
	}
	if !decode(w, r, &in) || !oneOf(in.Stage, "screening", "initial_interview", "technical_assessment", "final_interview", "offer", "hired", "offer_declined", "rejected") || len(strings.TrimSpace(in.Reason)) < 5 {
		fail(w, 400, "Valid stage and reason required")
		return
	}
	var updated any
	args := map[string]any{"p_actor": u.ID, "p_arm": a, "p_application": id, "p_stage": in.Stage, "p_reason": strings.TrimSpace(in.Reason), "p_president_override": false}
	if err := s.db(r.Context(), http.MethodPost, "rpc/move_ecosystem_application", args, &updated); err != nil {
		fail(w, 409, "Invalid stage transition or application")
		return
	}
	respond(w, 200, updated)
}

func (s service) recruitmentPaused(ctx context.Context, arm string) bool {
	var global []struct {
		ExpiresAt *time.Time `json:"expires_at"`
	}
	var scoped []struct {
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if s.db(ctx, http.MethodGet, "kill_switches?select=expires_at&active=eq.true&scope=eq.global", nil, &global) != nil ||
		s.db(ctx, http.MethodGet, "kill_switches?select=expires_at&active=eq.true&key=eq."+url.QueryEscape(arm+"_recruitment"), nil, &scoped) != nil {
		return true
	}
	now := time.Now().UTC()
	for _, rows := range [][]struct {
		ExpiresAt *time.Time `json:"expires_at"`
	}{global, scoped} {
		for _, row := range rows {
			if row.ExpiresAt == nil || row.ExpiresAt.After(now) {
				return true
			}
		}
	}
	return false
}

type identity struct {
	ID     string `json:"id"`
	Access string `json:"-"`
}

func (s service) identity(r *http.Request) (identity, error) {
	token := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token = strings.TrimPrefix(h, "Bearer ")
	}
	if token == "" {
		if a, ok := armOf(r); ok {
			if c, e := r.Cookie(a + "_session"); e == nil {
				token = c.Value
			}
		}
	}
	if token == "" {
		return identity{}, errors.New("missing session")
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, s.url+"/auth/v1/user", nil)
	req.Header.Set("apikey", s.anon)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := s.client.Do(req)
	if err != nil {
		return identity{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return identity{}, errors.New("invalid session")
	}
	var u identity
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&u) != nil || !validUUID(u.ID) {
		return identity{}, errors.New("invalid identity")
	}
	u.Access = token
	return u, nil
}
func (s service) authorizeMD(r *http.Request, arm string) (identity, error) {
	u, err := s.identity(r)
	if err != nil {
		return identity{}, err
	}
	var roles []map[string]any
	path := "user_roles?select=id&user_id=eq." + u.ID + "&arm=eq." + arm + "&role=eq.md_" + arm + "&status=eq.active&limit=1"
	if err = s.db(r.Context(), http.MethodGet, path, nil, &roles); err != nil || len(roles) != 1 {
		return identity{}, errors.New("MD role required")
	}
	var profiles []map[string]any
	if err = s.db(r.Context(), http.MethodGet, "admin_profiles?select=mfa_verified&user_id=eq."+u.ID+"&limit=1", nil, &profiles); err != nil || len(profiles) != 1 || profiles[0]["mfa_verified"] != true {
		return identity{}, errors.New("MFA required")
	}
	return u, nil
}
func (s service) postingEventsQuery(ctx context.Context, arm string) ([]map[string]any, error) {
	var rows []map[string]any
	err := s.db(ctx, http.MethodGet, "ecosystem_job_postings?select=id,arm,title,slug,description,responsibilities,requirements,stack,seniority,employment_type,location,remote_ok,salary_min,salary_max,currency,openings,published_at,updated_at&arm=eq."+arm+"&status=eq.open&order=published_at.desc", nil, &rows)
	return rows, err
}
func (s service) db(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+"/rest/v1/"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", s.key)
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Supabase status %d: %s", res.StatusCode, string(data))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(out) == nil
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}
func nullable(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return strings.TrimSpace(v)
}
func oneOf(value string, values ...string) bool {
	for _, v := range values {
		if value == v {
			return true
		}
	}
	return false
}
func validUUID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, c := range v {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
func uuidString() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
func trackingCode() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "EV-" + strings.ToUpper(hex.EncodeToString(b)), nil
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func cors(origins map[string]bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimRight(r.Header.Get("Origin"), "/")
		if origins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if !origins[origin] {
				fail(w, http.StatusForbidden, "Origin is not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Requested-With")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
