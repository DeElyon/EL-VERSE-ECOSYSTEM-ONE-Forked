package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

type config struct{ URL, AnonKey, ServiceKey string }
type authReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         struct {
		ID          string     `json:"id"`
		Email       string     `json:"email"`
		ConfirmedAt *time.Time `json:"email_confirmed_at"`
	} `json:"user"`
}
type request struct {
	Email         string         `json:"email"`
	Password      string         `json:"password"`
	FullName      string         `json:"full_name"`
	Role          string         `json:"role"`
	Metadata      map[string]any `json:"metadata"`
	TermsAccepted bool           `json:"terms_accepted"`
}
type roleRow struct {
	Role   string `json:"role"`
	Status string `json:"status"`
}
type identity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func main() {
	cfg := config{URL: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"), AnonKey: os.Getenv("SUPABASE_ANON_KEY"), ServiceKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY")}
	if cfg.URL == "" || cfg.AnonKey == "" || cfg.ServiceKey == "" {
		log.Fatal("SUPABASE_URL, SUPABASE_ANON_KEY and SUPABASE_SERVICE_ROLE_KEY are required")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"auth-service"}`))
	})
	for _, arm := range []string{"elcoders", "elspace", "elites", "elaccess"} {
		mux.HandleFunc("POST /v1/"+arm+"/auth/register", func(w http.ResponseWriter, r *http.Request) { register(w, r, cfg, arm) })
		mux.HandleFunc("POST /v1/"+arm+"/auth/login", func(w http.ResponseWriter, r *http.Request) { login(w, r, cfg, arm) })
		mux.HandleFunc("POST /v1/"+arm+"/auth/logout", func(w http.ResponseWriter, r *http.Request) { logout(w, r, arm) })
		mux.HandleFunc("POST /v1/"+arm+"/auth/refresh", func(w http.ResponseWriter, r *http.Request) { refresh(w, r, cfg, arm) })
		mux.HandleFunc("POST /v1/"+arm+"/auth/forgot-password", func(w http.ResponseWriter, r *http.Request) { passwordLink(w, r, cfg, arm) })
		mux.HandleFunc("POST /v1/"+arm+"/auth/reset-password", func(w http.ResponseWriter, r *http.Request) { resetPassword(w, r, cfg) })
		mux.HandleFunc("GET /v1/"+arm+"/auth/me", func(w http.ResponseWriter, r *http.Request) { me(w, r, cfg, arm) })
	}
	mux.HandleFunc("POST /v1/elaccess/documents/upload", func(w http.ResponseWriter, r *http.Request) { uploadElaccessDocument(w, r, cfg) })
	mux.HandleFunc("POST /v1/elaccess/admin/documents/{id}/verify", func(w http.ResponseWriter, r *http.Request) {
		reviewElaccessDocument(w, r, cfg, r.PathValue("id"), true)
	})
	mux.HandleFunc("POST /v1/elaccess/admin/documents/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		reviewElaccessDocument(w, r, cfg, r.PathValue("id"), false)
	})
	mux.HandleFunc("GET /v1/elaccess/admin/documents/{id}/signed-url", func(w http.ResponseWriter, r *http.Request) { signedElaccessDocumentURL(w, r, cfg, r.PathValue("id")) })
	mux.HandleFunc("GET /v1/elaccess/admin/documents/pending", func(w http.ResponseWriter, r *http.Request) { listPendingElaccessDocuments(w, r, cfg) })
	mux.HandleFunc("POST /v1/elites/leads/survey", func(w http.ResponseWriter, r *http.Request) { submitElitesSurvey(w, r, cfg) })
	mux.HandleFunc("POST /v1/elites/learn/courses/{id}/enroll", func(w http.ResponseWriter, r *http.Request) { enrollFreeElitesCourse(w, r, cfg, r.PathValue("id")) })
	mux.HandleFunc("GET /v1/elaccess/internships", func(w http.ResponseWriter, r *http.Request) { listPublicElaccessInternships(w, r, cfg) })
	mux.HandleFunc("GET /v1/elaccess/internships/{slug}", func(w http.ResponseWriter, r *http.Request) {
		getPublicElaccessInternship(w, r, cfg, r.PathValue("slug"))
	})
	mux.HandleFunc("GET /v1/elaccess/companies", func(w http.ResponseWriter, r *http.Request) { listPublicElaccessCompanies(w, r, cfg) })
	mux.HandleFunc("GET /v1/elaccess/companies/{slug}", func(w http.ResponseWriter, r *http.Request) { getPublicElaccessCompany(w, r, cfg, r.PathValue("slug")) })
	mux.HandleFunc("POST /v1/elaccess/applications", func(w http.ResponseWriter, r *http.Request) { submitElaccessApplication(w, r, cfg) })
	mux.HandleFunc("GET /v1/elaccess/intern/applications", func(w http.ResponseWriter, r *http.Request) { listElaccessInternApplications(w, r, cfg) })
	port := os.Getenv("PORT")
	if port == "" {
		port = "10001"
	}
	server := &http.Server{Addr: ":" + port, Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Auth service listening on :%s", port)
	log.Fatal(server.ListenAndServe())
}

func register(w http.ResponseWriter, r *http.Request, c config, arm string) {
	var in request
	if !decode(w, r, &in) || !validCredentials(in) || !validRole(arm, in.Role) || !validRegistrationDetails(arm, in) {
		http.Error(w, "Valid email, password and arm role are required", 400)
		return
	}
	// Supabase has one auth identity per email. On a second-arm registration,
	// authenticate the existing identity first, then attach only this arm's role.
	var auth authReply
	// Keep confirmation links on the registration arm. A shared Supabase
	// project must not send EL CODERS users through EL SPACE (or vice versa).
	verifyURL := strings.TrimRight(os.Getenv(strings.ToUpper(arm)+"_SITE_URL"), "/")
	if verifyURL == "" {
		verifyURL = "https://" + arm + ".elverse.com"
	}
	verifyURL += "/verify-email?verified=1"
	err := call(r, http.MethodPost, c.URL+"/auth/v1/signup?redirect_to="+url.QueryEscape(verifyURL), c.AnonKey, "", map[string]any{"email": in.Email, "password": in.Password, "data": map[string]any{"full_name": in.FullName}}, &auth)
	if err != nil {
		err = call(r, http.MethodPost, c.URL+"/auth/v1/token?grant_type=password", c.AnonKey, "", map[string]any{"email": in.Email, "password": in.Password}, &auth)
		if err != nil || auth.User.ID == "" {
			http.Error(w, "This email already has an account. Sign in here to register for this arm.", 409)
			return
		}
	}
	status := "active"
	if arm == "elcoders" && strings.HasPrefix(in.Role, "developer_") || arm == "elspace" && in.Role == "freelancer" {
		status = "pending"
	}
	if arm == "elites" || arm == "elaccess" {
		status = "pending"
	}
	var existing []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+auth.User.ID+"&arm=eq."+arm, c.ServiceKey, "", nil, &existing); err != nil {
		http.Error(w, "Unable to check arm registration", 502)
		return
	}
	if len(existing) != 0 {
		http.Error(w, "An account already exists for this arm. Sign in instead.", 409)
		return
	}
	role := map[string]any{"user_id": auth.User.ID, "arm": arm, "role": in.Role, "status": status}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/user_roles?on_conflict=user_id,arm,role", c.ServiceKey, "resolution=ignore-duplicates,return=minimal", role, nil); err != nil {
		http.Error(w, "Could not create arm registration", 500)
		return
	}
	legacyRole, profileRole := in.Role, "client"
	if strings.HasPrefix(in.Role, "developer_") {
		legacyRole, profileRole = "client", "developer"
	}
	if in.Role == "freelancer" {
		legacyRole, profileRole = "freelancer", "client"
	}
	if arm == "elites" || arm == "elaccess" {
		legacyRole, profileRole = in.Role, "client"
	}
	armLabel := "EL CODERS"
	if arm == "elspace" {
		armLabel = "EL SPACE"
	} else if arm == "elites" {
		armLabel = "ELITES"
	} else if arm == "elaccess" {
		armLabel = "EL ACCESS"
	}
	armAccess := []string{armLabel}
	var oldProfiles []struct {
		ArmAccess []string `json:"arm_access"`
	}
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/profiles?select=arm_access&user_id=eq."+auth.User.ID, c.ServiceKey, "", nil, &oldProfiles); err == nil && len(oldProfiles) > 0 {
		armAccess = oldProfiles[0].ArmAccess
		found := false
		for _, existing := range armAccess {
			if existing == armLabel {
				found = true
			}
		}
		if !found {
			armAccess = append(armAccess, armLabel)
		}
	}
	legacyProfile := map[string]any{"user_id": auth.User.ID, "full_name": in.FullName, "email": in.Email, "role": legacyRole, "user_role": profileRole, "arm_access": armAccess}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/profiles?on_conflict=user_id", c.ServiceKey, "resolution=merge-duplicates,return=minimal", legacyProfile, nil); err != nil {
		http.Error(w, "Could not create shared profile", 500)
		return
	}
	profile := map[string]any{"user_id": auth.User.ID, "arm": arm, "full_name": in.FullName, "metadata": in.Metadata}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/arm_profiles?on_conflict=user_id,arm", c.ServiceKey, "resolution=merge-duplicates,return=minimal", profile, nil); err != nil {
		http.Error(w, "Could not save registration details", 500)
		return
	}
	if arm == "elites" && in.Role == "tutor" {
		application := map[string]any{"user_id": auth.User.ID, "stack": strings.TrimSpace(fmt.Sprint(in.Metadata["primary_stack"])), "pitch": strings.TrimSpace(fmt.Sprint(in.Metadata["teaching_pitch"])), "status": "submitted"}
		if err := call(r, http.MethodPost, c.URL+"/rest/v1/elites_mentor_applications", c.ServiceKey, "return=minimal", application, nil); err != nil {
			http.Error(w, "Could not save tutor application", 500)
			return
		}
	}
	if arm == "elaccess" && in.Role == "company" {
		companyName, _ := in.Metadata["company_name"].(string)
		industry, _ := in.Metadata["industry"].(string)
		website, _ := in.Metadata["website"].(string)
		country, _ := in.Metadata["country"].(string)
		companySize, _ := in.Metadata["company_size"].(string)
		slugBase := slugify(companyName)
		if slugBase == "" {
			slugBase = "company"
		}
		slug := slugBase + "-" + strings.ToLower(auth.User.ID[:8])
		company := map[string]any{"user_id": auth.User.ID, "company_name": strings.TrimSpace(companyName), "slug": slug, "industry": strings.TrimSpace(industry), "company_size": companySize, "website": website, "country": country}
		if err := call(r, http.MethodPost, c.URL+"/rest/v1/elaccess_company_profiles", c.ServiceKey, "resolution=merge-duplicates,return=minimal", company, nil); err != nil {
			http.Error(w, "Could not save company profile", 500)
			return
		}
	}
	respond(w, 200, map[string]string{"redirect": "/verify-email", "message": "Check your email to verify your account."})
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var out strings.Builder
	separator := false
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
			separator = false
		} else if !separator && out.Len() > 0 {
			out.WriteByte('-')
			separator = true
		}
	}
	return strings.Trim(out.String(), "-")
}

func login(w http.ResponseWriter, r *http.Request, c config, arm string) {
	var in request
	if !decode(w, r, &in) || in.Email == "" || in.Password == "" {
		http.Error(w, "Email and password are required", 400)
		return
	}
	var auth authReply
	if err := call(r, http.MethodPost, c.URL+"/auth/v1/token?grant_type=password", c.AnonKey, "", map[string]any{"email": in.Email, "password": in.Password}, &auth); err != nil || auth.AccessToken == "" {
		http.Error(w, "Email or password is incorrect", 401)
		return
	}
	var roles []roleRow
	err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+auth.User.ID+"&arm=eq."+arm, c.ServiceKey, "", nil, &roles)
	if err != nil {
		http.Error(w, "Unable to check arm registration", 502)
		return
	}
	if len(roles) == 0 {
		http.Error(w, "No account for this arm. Register on its own registration page before signing in.", 403)
		return
	}
	var active *roleRow
	if arm == "elites" && in.Role == "" {
		// A unified ELITES login chooses the highest available assigned role.
		// No role is granted by this ordering; every candidate came from user_roles.
		for _, preferred := range []string{"md_elites", "tutor", "learner"} {
			for i := range roles {
				if roles[i].Status == "active" && roles[i].Role == preferred {
					active = &roles[i]
					break
				}
			}
			if active != nil {
				break
			}
		}
	} else {
		for i := range roles {
			if roles[i].Status == "active" && (in.Role == "" || roles[i].Role == in.Role) {
				active = &roles[i]
				break
			}
		}
	}
	// ELITES learners activate automatically after Supabase confirms their
	// email. EL ACCESS applicants remain pending until their documents pass review.
	if active == nil && in.Role != "tutor" && (in.Role == "" || in.Role == "learner") && arm == "elites" && auth.User.ConfirmedAt != nil {
		for _, role := range roles {
			if role.Role == "learner" && role.Status == "pending" {
				if err := call(r, http.MethodPatch, c.URL+"/rest/v1/user_roles?user_id=eq."+auth.User.ID+"&arm=eq.elites&role=eq.learner", c.ServiceKey, "return=minimal", map[string]string{"status": "active"}, nil); err == nil {
					active = &roleRow{Role: role.Role, Status: "active"}
				}
			}
		}
	}
	if active == nil {
		for _, role := range roles {
			if role.Status == "suspended" {
				redirect := "/suspended"
				if arm == "elcoders" {
					redirect = "https://elcoders.elverse.com/suspended"
				}
				respond(w, 403, map[string]string{"redirect": redirect})
				return
			}
		}
		for _, role := range roles {
			if role.Status == "pending" {
				pending := "/pending-approval"
				if arm == "elcoders" {
					pending = "https://elcoders.elverse.com/pending-approval"
				}
				if arm == "elaccess" {
					pending = "/pending-verification"
					setArmCookies(w, r, arm, auth.AccessToken, auth.RefreshToken)
				}
				respond(w, 403, map[string]string{"redirect": pending})
				return
			}
		}
		http.Error(w, "No active account for this arm", 403)
		return
	}
	setArmCookies(w, r, arm, auth.AccessToken, auth.RefreshToken)
	redirect := "/client"
	switch active.Role {
	case "md_" + arm:
		redirect = "/admin"
	case "support_" + arm:
		redirect = "/support"
	case "freelancer":
		redirect = "/freelancer"
	case "learner":
		redirect = "/learn"
	case "tutor":
		redirect = "/tutor"
	case "intern":
		redirect = "/intern"
	case "company":
		redirect = "/company"
	case "developer_senior", "developer_junior":
		redirect = os.Getenv("ELCODERS_DEVELOPER_DASHBOARD_URL")
		if redirect == "" {
			redirect = "https://dev.elcoders.elverse.com"
		}
	case "client":
		if arm == "elcoders" {
			redirect = os.Getenv("ELCODERS_CLIENT_DASHBOARD_URL")
			if redirect == "" {
				redirect = "https://portal.elcoders.elverse.com"
			}
		}
	}
	respond(w, 200, map[string]string{"redirect": redirect})
}

func me(w http.ResponseWriter, r *http.Request, c config, arm string) {
	token, err := r.Cookie(arm + "_session")
	if err != nil {
		http.Error(w, "Not authenticated", 401)
		return
	}
	var out map[string]any
	if err := call(r, http.MethodGet, c.URL+"/auth/v1/user", c.AnonKey, token.Value, nil, &out); err != nil {
		http.Error(w, "Not authenticated", 401)
		return
	}
	respond(w, 200, out)
}
func refresh(w http.ResponseWriter, r *http.Request, c config, arm string) {
	cookie, err := r.Cookie(arm + "_refresh")
	if err != nil {
		http.Error(w, "Session expired", 401)
		return
	}
	var out authReply
	if call(r, http.MethodPost, c.URL+"/auth/v1/token?grant_type=refresh_token", c.AnonKey, "", map[string]string{"refresh_token": cookie.Value}, &out) != nil {
		http.Error(w, "Session expired", 401)
		return
	}
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	http.SetCookie(w, &http.Cookie{Name: arm + "_session", Value: out.AccessToken, Domain: "." + arm + ".elverse.com", Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 3600})
	http.SetCookie(w, &http.Cookie{Name: arm + "_refresh", Value: out.RefreshToken, Domain: "." + arm + ".elverse.com", Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600})
	respond(w, 200, map[string]bool{"ok": true})
}
func logout(w http.ResponseWriter, r *http.Request, arm string) {
	for _, name := range []string{arm + "_session", arm + "_refresh"} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Domain: "." + arm + ".elverse.com", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	}
	respond(w, 200, map[string]bool{"ok": true})
}
func passwordLink(w http.ResponseWriter, r *http.Request, c config, arm string) {
	var in request
	if !decode(w, r, &in) || in.Email == "" {
		http.Error(w, "Email is required", 400)
		return
	}
	if err := call(r, http.MethodPost, c.URL+"/auth/v1/recover", c.AnonKey, "", map[string]string{"email": in.Email}, nil); err != nil {
		http.Error(w, "Could not send password email", 502)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}
func resetPassword(w http.ResponseWriter, r *http.Request, c config) {
	token := r.Header.Get("Authorization")
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) || len(in.Password) < 8 || token == "" {
		http.Error(w, "A valid recovery session and password are required", 400)
		return
	}
	if err := call(r, http.MethodPut, c.URL+"/auth/v1/user", c.AnonKey, strings.TrimPrefix(token, "Bearer "), map[string]string{"password": in.Password}, nil); err != nil {
		http.Error(w, "Password reset failed", 400)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}

func setArmCookies(w http.ResponseWriter, r *http.Request, arm, accessToken, refreshToken string) {
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	domain := os.Getenv(strings.ToUpper(arm) + "_COOKIE_DOMAIN")
	if domain == "" && strings.HasSuffix(r.Host, ".elverse.com") {
		domain = "." + arm + ".elverse.com"
	}
	http.SetCookie(w, &http.Cookie{Name: arm + "_session", Value: accessToken, Domain: domain, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 3600})
	http.SetCookie(w, &http.Cookie{Name: arm + "_refresh", Value: refreshToken, Domain: domain, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600})
}

func uploadElaccessDocument(w http.ResponseWriter, r *http.Request, c config) {
	cookie, err := r.Cookie("elaccess_session")
	if err != nil {
		http.Error(w, "Sign in to EL ACCESS before uploading documents", http.StatusUnauthorized)
		return
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := call(r, http.MethodGet, c.URL+"/auth/v1/user", c.AnonKey, cookie.Value, nil, &user); err != nil || user.ID == "" {
		http.Error(w, "Your EL ACCESS session has expired", http.StatusUnauthorized)
		return
	}
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Choose a document smaller than 10 MB", http.StatusBadRequest)
		return
	}
	documentType := strings.TrimSpace(r.FormValue("document_type"))
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "A document file is required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (10<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 10<<20 {
		http.Error(w, "Document must be under 10 MB", http.StatusBadRequest)
		return
	}
	mime := http.DetectContentType(data)
	if mime != "application/pdf" && mime != "image/jpeg" && mime != "image/png" {
		http.Error(w, "Upload a PDF, JPG or PNG document", http.StatusBadRequest)
		return
	}
	var roles []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq.elaccess", c.ServiceKey, "", nil, &roles); err != nil || len(roles) == 0 {
		http.Error(w, "No EL ACCESS registration was found", http.StatusForbidden)
		return
	}
	role := roles[0].Role
	allowed := false
	if role == "intern" {
		switch documentType {
		case "ssce", "degree_enrollment", "degree_certificate", "skill_portfolio", "skill_certificate", "skill_github", "cv", "application_letter":
			allowed = true
		}
	} else if role == "company" && documentType == "business_registration" {
		allowed = true
	}
	if !allowed {
		http.Error(w, "Document type does not match this account", http.StatusBadRequest)
		return
	}
	randomID := make([]byte, 16)
	if _, err := rand.Read(randomID); err != nil {
		http.Error(w, "Could not reserve a private file name", http.StatusInternalServerError)
		return
	}
	filename := path.Base(header.Filename)
	if filename == "." || filename == "/" || filename == "" {
		filename = "document"
	}
	objectKey := user.ID + "/" + hex.EncodeToString(randomID) + "/" + url.PathEscape(filename)
	uploadURL := c.URL + "/storage/v1/object/elaccess-documents/" + objectKey
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, uploadURL, bytes.NewReader(data))
	if err != nil {
		http.Error(w, "Could not prepare private file upload", http.StatusInternalServerError)
		return
	}
	request.Header.Set("apikey", c.ServiceKey)
	request.Header.Set("Authorization", "Bearer "+c.ServiceKey)
	request.Header.Set("Content-Type", mime)
	request.Header.Set("x-upsert", "false")
	response, err := http.DefaultClient.Do(request)
	if err != nil || response == nil {
		http.Error(w, "Private file storage is unavailable", http.StatusBadGateway)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		http.Error(w, "Private file could not be stored", http.StatusBadGateway)
		return
	}
	doc := map[string]any{"user_id": user.ID, "document_type": documentType, "file_url": objectKey, "file_name": filename, "verified": false}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/elaccess_documents", c.ServiceKey, "return=minimal", doc, nil); err != nil {
		http.Error(w, "File was stored but its verification record could not be created", http.StatusInternalServerError)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"status": "pending_verification", "document_type": documentType, "file_name": filename})
}

type elaccessDocument struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	DocumentType string `json:"document_type"`
	FileURL      string `json:"file_url"`
	Verified     bool   `json:"verified"`
}

func reviewElaccessDocument(w http.ResponseWriter, r *http.Request, c config, id string, approve bool) {
	if !validID(id) {
		http.Error(w, "Invalid document id", http.StatusBadRequest)
		return
	}
	admin, err := requireElaccessAdmin(r, c)
	if err != nil {
		http.Error(w, "EL ACCESS administrator access required", http.StatusForbidden)
		return
	}
	var docs []elaccessDocument
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_documents?select=id,user_id,document_type,file_url,verified&id=eq."+id, c.ServiceKey, "", nil, &docs); err != nil || len(docs) != 1 {
		http.Error(w, "Document not found", http.StatusNotFound)
		return
	}
	doc := docs[0]
	patch := map[string]any{"verified": approve, "verified_by": admin.ID}
	if approve {
		patch["verified_at"] = time.Now().UTC().Format(time.RFC3339)
		patch["rejection_reason"] = nil
	} else {
		var input struct {
			Reason string `json:"reason"`
		}
		if !decode(w, r, &input) || strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 500 {
			http.Error(w, "A rejection reason of at most 500 characters is required", http.StatusBadRequest)
			return
		}
		patch["verified_at"] = nil
		patch["rejection_reason"] = strings.TrimSpace(input.Reason)
	}
	if err := call(r, http.MethodPatch, c.URL+"/rest/v1/elaccess_documents?id=eq."+id, c.ServiceKey, "return=minimal", patch, nil); err != nil {
		http.Error(w, "Could not save document review", http.StatusInternalServerError)
		return
	}
	if approve {
		var roles []roleRow
		if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+doc.UserID+"&arm=eq.elaccess", c.ServiceKey, "", nil, &roles); err != nil {
			http.Error(w, "Could not check applicant account", http.StatusBadGateway)
			return
		}
		if len(roles) > 0 && roles[0].Status == "pending" {
			if roles[0].Role == "company" && doc.DocumentType == "business_registration" {
				activateElaccessRole(r, c, doc.UserID, "company")
				_ = call(r, http.MethodPatch, c.URL+"/rest/v1/elaccess_company_profiles?user_id=eq."+doc.UserID, c.ServiceKey, "return=minimal", map[string]any{"verified": true, "updated_at": time.Now().UTC().Format(time.RFC3339)}, nil)
			} else if roles[0].Role == "intern" && elaccessDocumentsComplete(r, c, doc.UserID) {
				activateElaccessRole(r, c, doc.UserID, "intern")
			}
		}
	}
	status := "rejected"
	if approve {
		status = "verified"
	}
	respond(w, http.StatusOK, map[string]string{"document_id": id, "status": status})
}

func elaccessDocumentsComplete(r *http.Request, c config, userID string) bool {
	var docs []elaccessDocument
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_documents?select=document_type,verified&user_id=eq."+userID, c.ServiceKey, "", nil, &docs); err != nil {
		return false
	}
	ssce, education, skill := false, false, false
	for _, doc := range docs {
		if !doc.Verified {
			continue
		}
		switch doc.DocumentType {
		case "ssce":
			ssce = true
		case "degree_enrollment", "degree_certificate":
			education = true
		case "skill_portfolio", "skill_certificate", "skill_github":
			skill = true
		}
	}
	return ssce && education && skill
}

func activateElaccessRole(r *http.Request, c config, userID, role string) {
	_ = call(r, http.MethodPatch, c.URL+"/rest/v1/user_roles?user_id=eq."+userID+"&arm=eq.elaccess&role=eq."+role+"&status=eq.pending", c.ServiceKey, "return=minimal", map[string]any{"status": "active"}, nil)
}

func requireElaccessAdmin(r *http.Request, c config) (identity, error) {
	user, err := authUserFromCookie(r, c, "elaccess")
	if err != nil {
		return identity{}, err
	}
	var roles []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq.elaccess&role=eq.md_elaccess&status=eq.active", c.ServiceKey, "", nil, &roles); err != nil || len(roles) == 0 {
		return identity{}, fmt.Errorf("EL ACCESS MD role required")
	}
	return user, nil
}

func authUserFromCookie(r *http.Request, c config, arm string) (identity, error) {
	cookie, err := r.Cookie(arm + "_session")
	if err != nil {
		return identity{}, err
	}
	var user identity
	if err := call(r, http.MethodGet, c.URL+"/auth/v1/user", c.AnonKey, cookie.Value, nil, &user); err != nil || user.ID == "" {
		return identity{}, fmt.Errorf("invalid session")
	}
	return user, nil
}

func signedElaccessDocumentURL(w http.ResponseWriter, r *http.Request, c config, id string) {
	if !validID(id) {
		http.Error(w, "Invalid document id", http.StatusBadRequest)
		return
	}
	if _, err := requireElaccessAdmin(r, c); err != nil {
		http.Error(w, "EL ACCESS administrator access required", http.StatusForbidden)
		return
	}
	var docs []elaccessDocument
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_documents?select=file_url&id=eq."+id, c.ServiceKey, "", nil, &docs); err != nil || len(docs) != 1 {
		http.Error(w, "Document not found", http.StatusNotFound)
		return
	}
	objectKey := docs[0].FileURL
	endpoint := c.URL + "/storage/v1/object/sign/elaccess-documents/" + objectKey
	var result struct {
		SignedURL string `json:"signedURL"`
	}
	if err := call(r, http.MethodPost, endpoint, c.ServiceKey, "", map[string]any{"expiresIn": 600}, &result); err != nil {
		http.Error(w, "Could not create private preview link", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusOK, map[string]string{"url": c.URL + "/storage/v1" + result.SignedURL})
}

func listPendingElaccessDocuments(w http.ResponseWriter, r *http.Request, c config) {
	if _, err := requireElaccessAdmin(r, c); err != nil {
		http.Error(w, "EL ACCESS administrator access required", http.StatusForbidden)
		return
	}
	var docs []struct {
		ID              string    `json:"id"`
		UserID          string    `json:"user_id"`
		DocumentType    string    `json:"document_type"`
		FileName        string    `json:"file_name"`
		Verified        bool      `json:"verified"`
		RejectionReason string    `json:"rejection_reason"`
		UploadedAt      time.Time `json:"uploaded_at"`
	}
	query := "elaccess_documents?select=id,user_id,document_type,file_name,verified,rejection_reason,uploaded_at&verified=eq.false&order=uploaded_at.asc"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.ServiceKey, "", nil, &docs); err != nil {
		http.Error(w, "Could not load verification queue", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusOK, docs)
}

func validID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func submitElitesSurvey(w http.ResponseWriter, r *http.Request, c config) {
	var in struct {
		Goal            string   `json:"goal"`
		CurrentLevel    string   `json:"current_level"`
		PreferredStacks []string `json:"preferred_stacks"`
		TimeCommitment  string   `json:"time_commitment"`
		BiggestBlocker  string   `json:"biggest_blocker"`
		Email           string   `json:"email"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if !decode(w, r, &in) || !strings.Contains(in.Email, "@") || in.Goal == "" || in.CurrentLevel == "" || len(in.PreferredStacks) == 0 || in.TimeCommitment == "" || in.BiggestBlocker == "" {
		http.Error(w, "Complete the survey and enter a valid email address", http.StatusBadRequest)
		return
	}
	randomCode := make([]byte, 6)
	if _, err := rand.Read(randomCode); err != nil {
		http.Error(w, "Could not create coupon", http.StatusInternalServerError)
		return
	}
	code := "EL50-" + strings.ToUpper(hex.EncodeToString(randomCode))
	email := strings.ToLower(strings.TrimSpace(in.Email))
	metadata := map[string]any{"goal": in.Goal, "current_level": in.CurrentLevel, "preferred_stacks": in.PreferredStacks, "time_commitment": in.TimeCommitment, "biggest_blocker": in.BiggestBlocker}
	lead := map[string]any{"name": email, "email": email, "source": "onboarding", "status": "new", "arm": "elites", "metadata": metadata}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/crm_leads", c.ServiceKey, "return=minimal", lead, nil); err != nil {
		http.Error(w, "Could not save survey", http.StatusBadGateway)
		return
	}
	coupon := map[string]any{"email": email, "code": code, "percent_off": 50, "applies_to": "first_course", "expires_at": time.Now().UTC().Add(30 * 24 * time.Hour).Format(time.RFC3339)}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/elites_coupons", c.ServiceKey, "return=minimal", coupon, nil); err != nil {
		http.Error(w, "Survey was saved but coupon could not be created", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"coupon": code, "redirect": "/register?coupon=" + url.QueryEscape(code), "message": "Your 50% first-course coupon is ready. It expires in 30 days."})
}

func enrollFreeElitesCourse(w http.ResponseWriter, r *http.Request, c config, courseID string) {
	if !validID(courseID) {
		http.Error(w, "Invalid course id", http.StatusBadRequest)
		return
	}
	user, err := authUserFromCookie(r, c, "elites")
	if err != nil {
		http.Error(w, "Sign in to ELITES to enroll", http.StatusUnauthorized)
		return
	}
	var roles []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq.elites&status=eq.active", c.ServiceKey, "", nil, &roles); err != nil {
		http.Error(w, "Could not verify your ELITES role", http.StatusBadGateway)
		return
	}
	allowed := false
	for _, role := range roles {
		if role.Role == "learner" || role.Role == "tutor" {
			allowed = true
		}
	}
	if !allowed {
		http.Error(w, "Active ELITES learner access is required", http.StatusForbidden)
		return
	}
	var courses []struct {
		ID           string `json:"id"`
		Stack        string `json:"stack"`
		RankRequired string `json:"rank_required"`
		Price        string `json:"price"`
		Status       string `json:"status"`
	}
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elites_courses?select=id,stack,rank_required,price,status&id=eq."+courseID+"&status=eq.published", c.ServiceKey, "", nil, &courses); err != nil || len(courses) != 1 {
		http.Error(w, "Published course not found", http.StatusNotFound)
		return
	}
	var ranks []struct {
		ToRank string `json:"to_rank"`
	}
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elites_rank_history?select=to_rank&user_id=eq."+user.ID+"&stack=eq."+url.QueryEscape(courses[0].Stack)+"&order=created_at.desc&limit=1", c.ServiceKey, "", nil, &ranks); err != nil {
		http.Error(w, "Could not check learner rank", http.StatusBadGateway)
		return
	}
	learnerRank := "E"
	if len(ranks) > 0 {
		learnerRank = ranks[0].ToRank
	}
	if rankValue(learnerRank) < rankValue(courses[0].RankRequired) {
		http.Error(w, "Course rank requirement has not been met", http.StatusForbidden)
		return
	}
	if courses[0].Price != "0" && courses[0].Price != "0.00" && courses[0].Price != "0.000" {
		respond(w, http.StatusPaymentRequired, map[string]string{"error": "This course requires Paystack checkout", "payment": "required"})
		return
	}
	var existing []map[string]any
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elites_enrollments?select=id&user_id=eq."+user.ID+"&course_id=eq."+courseID, c.ServiceKey, "", nil, &existing); err != nil {
		http.Error(w, "Could not check enrollment", http.StatusBadGateway)
		return
	}
	if len(existing) > 0 {
		respond(w, http.StatusOK, map[string]string{"status": "enrolled", "course_id": courseID})
		return
	}
	enrollment := map[string]string{"user_id": user.ID, "course_id": courseID}
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/elites_enrollments?on_conflict=user_id,course_id", c.ServiceKey, "resolution=ignore-duplicates,return=minimal", enrollment, nil); err != nil {
		http.Error(w, "Could not create enrollment", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"status": "enrolled", "course_id": courseID})
}

func rankValue(rank string) int {
	for i, value := range []string{"E", "D", "C", "B", "A", "S"} {
		if value == rank {
			return i
		}
	}
	return -1
}

func listPublicElaccessInternships(w http.ResponseWriter, r *http.Request, c config) {
	var internships []map[string]any
	query := "elaccess_internships?select=id,company_id,title,slug,description,stack,duration_months,stipend,currency,location_type,location_city,openings,deadline,created_at&status=eq.open&order=created_at.desc&limit=100"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.AnonKey, "", nil, &internships); err != nil {
		http.Error(w, "Could not load internship listings", http.StatusBadGateway)
		return
	}
	for _, item := range internships {
		companyID, _ := item["company_id"].(string)
		var company []map[string]any
		if companyID != "" && call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_company_profiles?select=company_name,slug,industry,logo_url,verified&user_id=eq."+companyID+"&verified=eq.true", c.AnonKey, "", nil, &company) == nil && len(company) > 0 {
			item["company"] = company[0]
		}
	}
	respond(w, http.StatusOK, map[string]any{"items": internships})
}

func getPublicElaccessInternship(w http.ResponseWriter, r *http.Request, c config, slug string) {
	if slug == "" || strings.ContainsAny(slug, "/?#") {
		http.Error(w, "Invalid internship slug", http.StatusBadRequest)
		return
	}
	var items []map[string]any
	query := "elaccess_internships?select=*&slug=eq." + url.QueryEscape(slug) + "&status=eq.open&limit=1"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.AnonKey, "", nil, &items); err != nil || len(items) != 1 {
		http.Error(w, "Internship not found", http.StatusNotFound)
		return
	}
	companyID, _ := items[0]["company_id"].(string)
	var company []map[string]any
	_ = call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_company_profiles?select=company_name,slug,industry,website,country,about,logo_url,verified&user_id=eq."+companyID+"&verified=eq.true", c.AnonKey, "", nil, &company)
	if len(company) > 0 {
		items[0]["company"] = company[0]
	}
	respond(w, http.StatusOK, items[0])
}

func listPublicElaccessCompanies(w http.ResponseWriter, r *http.Request, c config) {
	var companies []map[string]any
	query := "elaccess_company_profiles?select=user_id,company_name,slug,industry,company_size,country,logo_url&verified=eq.true&order=company_name.asc"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.AnonKey, "", nil, &companies); err != nil {
		http.Error(w, "Could not load company directory", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusOK, map[string]any{"items": companies})
}

func getPublicElaccessCompany(w http.ResponseWriter, r *http.Request, c config, slug string) {
	if slug == "" || strings.ContainsAny(slug, "/?#") {
		http.Error(w, "Invalid company slug", http.StatusBadRequest)
		return
	}
	var companies []map[string]any
	query := "elaccess_company_profiles?select=user_id,company_name,slug,industry,company_size,country,website,about,logo_url&verified=eq.true&slug=eq." + url.QueryEscape(slug) + "&limit=1"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.AnonKey, "", nil, &companies); err != nil || len(companies) != 1 {
		http.Error(w, "Company not found", http.StatusNotFound)
		return
	}
	respond(w, http.StatusOK, companies[0])
}

func submitElaccessApplication(w http.ResponseWriter, r *http.Request, c config) {
	var in struct {
		InternshipID string           `json:"internshipId"`
		Why          string           `json:"why"`
		Projects     []map[string]any `json:"projects"`
		StartDate    string           `json:"startDate"`
	}
	if !decode(w, r, &in) || !validID(in.InternshipID) || len([]rune(strings.TrimSpace(in.Why))) < 200 {
		http.Error(w, "A valid internship and a 200-character application statement are required", http.StatusBadRequest)
		return
	}
	user, err := authUserFromCookie(r, c, "elaccess")
	if err != nil {
		http.Error(w, "Sign in to EL ACCESS before applying", http.StatusUnauthorized)
		return
	}
	var roles []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq.elaccess&role=eq.intern&status=eq.active", c.ServiceKey, "", nil, &roles); err != nil || len(roles) == 0 {
		http.Error(w, "Your EL ACCESS documents must be verified before applying", http.StatusForbidden)
		return
	}
	if !elaccessDocumentsComplete(r, c, user.ID) {
		http.Error(w, "Your required documents must be verified before applying", http.StatusForbidden)
		return
	}
	var internships []map[string]any
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/elaccess_internships?select=id,company_id&status=eq.open&id=eq."+in.InternshipID, c.ServiceKey, "", nil, &internships); err != nil || len(internships) != 1 {
		http.Error(w, "Internship is closed or not found", http.StatusNotFound)
		return
	}
	application := map[string]any{"internship_id": in.InternshipID, "intern_id": user.ID, "why": strings.TrimSpace(in.Why), "projects": in.Projects, "start_date": in.StartDate, "status": "submitted"}
	var created []map[string]any
	if err := call(r, http.MethodPost, c.URL+"/rest/v1/elaccess_applications", c.ServiceKey, "return=representation", application, &created); err != nil || len(created) != 1 {
		http.Error(w, "Could not submit application", http.StatusConflict)
		return
	}
	respond(w, http.StatusCreated, created[0])
}

func listElaccessInternApplications(w http.ResponseWriter, r *http.Request, c config) {
	user, err := authUserFromCookie(r, c, "elaccess")
	if err != nil {
		http.Error(w, "Sign in to EL ACCESS to view applications", http.StatusUnauthorized)
		return
	}
	var roles []roleRow
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq.elaccess&role=eq.intern&status=eq.active", c.ServiceKey, "", nil, &roles); err != nil || len(roles) == 0 {
		http.Error(w, "Active intern access is required", http.StatusForbidden)
		return
	}
	var applications []map[string]any
	query := "elaccess_applications?select=id,internship_id,status,applied_at,status_changed_at,elaccess_internships(title,slug,stack,company_id)&intern_id=eq." + user.ID + "&order=applied_at.desc"
	if err := call(r, http.MethodGet, c.URL+"/rest/v1/"+query, c.ServiceKey, "", nil, &applications); err != nil {
		http.Error(w, "Could not load applications", http.StatusBadGateway)
		return
	}
	respond(w, http.StatusOK, map[string]any{"items": applications})
}

func call(r *http.Request, method, url, key, bearer string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		rd = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(r.Context(), method, url, rd)
	if e != nil {
		return e
	}
	req.Header.Set("apikey", key)
	req.Header.Set("Content-Type", "application/json")
	if strings.Contains(url, "/rest/v1/") {
		req.Header.Set("Authorization", "Bearer "+key)
		if bearer != "" {
			req.Header.Set("Prefer", bearer)
		}
	} else if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if e != nil {
		return e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v) == nil
}
func validCredentials(v request) bool {
	if !strings.Contains(v.Email, "@") || len(v.Password) < 8 || strings.TrimSpace(v.FullName) == "" || !v.TermsAccepted {
		return false
	}
	var upper, lower, digit, symbol bool
	for _, r := range v.Password {
		switch {
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	return upper && lower && digit && symbol
}
func validRegistrationDetails(arm string, v request) bool {
	if v.Metadata == nil {
		return false
	}
	get := func(key string) string { s, _ := v.Metadata[key].(string); return strings.TrimSpace(s) }
	if arm == "elcoders" {
		if v.Role == "client" {
			tier := get("client_type")
			return (tier != "Business" && tier != "Enterprise") || get("company_name") != ""
		}
		if v.Role == "developer_senior" {
			years, _ := v.Metadata["years_experience"].(float64)
			return years >= 2 && get("github_url") != ""
		}
		return true
	}
	if arm == "elites" {
		if v.Role == "tutor" {
			return get("primary_stack") != "" && get("country") != "" && len([]rune(get("teaching_pitch"))) >= 300
		}
		return get("primary_stack") != "" && get("country") != ""
	}
	if arm == "elaccess" {
		if v.Role == "company" {
			return get("company_name") != "" && get("industry") != ""
		}
		if v.Role == "intern" {
			birth, err := time.Parse("2006-01-02", get("date_of_birth"))
			if err != nil {
				return false
			}
			age := time.Now().Year() - birth.Year()
			if time.Now().YearDay() < birth.YearDay() {
				age--
			}
			return age >= 16 && get("country") != ""
		}
	}
	if v.Role == "client" {
		return get("company_name") != ""
	}
	if v.Role == "freelancer" {
		skills, ok := v.Metadata["skills"].([]any)
		return ok && len(skills) > 0 && len([]rune(get("bio"))) >= 100 && get("country") != ""
	}
	return false
}
func validRole(arm, role string) bool {
	if arm == "elcoders" {
		return role == "client" || role == "developer_senior" || role == "developer_junior"
	}
	if arm == "elites" {
		return role == "learner" || role == "tutor"
	}
	if arm == "elaccess" {
		return role == "intern" || role == "company"
	}
	return role == "client" || role == "freelancer"
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
