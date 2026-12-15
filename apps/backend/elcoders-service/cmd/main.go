package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/EL-VERSE-ECOSYSTEM/EL-VERSE-ECOSYSTEM-ONE/apps/backend/elcoders-service/internal/resume"
)

type service struct {
	url, anon, service string
	client             *http.Client
}
type identity struct {
	ID          string `json:"id"`
	AccessToken string `json:"-"`
	Role        string `json:"role"`
	Status      string `json:"status"`
}
type deliverableInput struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Files       json.RawMessage `json:"files"`
	GitCommit   string          `json:"gitCommit"`
}
type leadInput struct {
	FullName    string `json:"full_name"`
	Email       string `json:"email"`
	Company     string `json:"company"`
	Phone       string `json:"phone"`
	Description string `json:"description"`
	BudgetRange string `json:"budget_range"`
}

func main() {
	s := service{url: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"), anon: os.Getenv("SUPABASE_ANON_KEY"), service: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"), client: &http.Client{Timeout: 12 * time.Second}}
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]string{"status": "ok", "service": "elcoders-service"})
	})
	m.HandleFunc("POST /v1/elcoders/careers/parse-resume", s.parseResume)
	m.HandleFunc("POST /v1/elcoders/leads/{source}", s.createLead)
	m.HandleFunc("GET /v1/elcoders/admin/leads", s.adminLeads)
	m.HandleFunc("PATCH /v1/elcoders/admin/leads/{id}", s.updateLead)
	m.HandleFunc("GET /v1/elcoders/client/projects", func(w http.ResponseWriter, r *http.Request) { s.projects(w, r, "client") })
	m.HandleFunc("GET /v1/elcoders/developer/projects", func(w http.ResponseWriter, r *http.Request) { s.projects(w, r, "developer") })
	m.HandleFunc("GET /v1/elcoders/client/dashboard", func(w http.ResponseWriter, r *http.Request) { s.dashboard(w, r, "client") })
	m.HandleFunc("GET /v1/elcoders/developer/dashboard", func(w http.ResponseWriter, r *http.Request) { s.dashboard(w, r, "developer") })
	m.HandleFunc("GET /v1/elcoders/client/events", func(w http.ResponseWriter, r *http.Request) { s.eventStream(w, r, "client") })
	m.HandleFunc("GET /v1/elcoders/developer/events", func(w http.ResponseWriter, r *http.Request) { s.eventStream(w, r, "developer") })
	m.HandleFunc("GET /v1/elcoders/client/projects/{id}", func(w http.ResponseWriter, r *http.Request) { s.project(w, r, "client", r.PathValue("id")) })
	m.HandleFunc("GET /v1/elcoders/developer/projects/{id}", func(w http.ResponseWriter, r *http.Request) { s.project(w, r, "developer", r.PathValue("id")) })
	m.HandleFunc("POST /v1/elcoders/developer/projects/{id}/deliverables", func(w http.ResponseWriter, r *http.Request) { s.submitDeliverable(w, r, r.PathValue("id")) })
	m.HandleFunc("GET /v1/elcoders/client/projects/{id}/deliverables", func(w http.ResponseWriter, r *http.Request) { s.deliverables(w, r, r.PathValue("id")) })
	m.HandleFunc("POST /v1/elcoders/client/projects/{id}/deliverables/{deliverable}/approve", func(w http.ResponseWriter, r *http.Request) {
		s.reviewDeliverable(w, r, r.PathValue("id"), r.PathValue("deliverable"), "approve")
	})
	m.HandleFunc("POST /v1/elcoders/client/projects/{id}/deliverables/{deliverable}/request-changes", func(w http.ResponseWriter, r *http.Request) {
		s.reviewDeliverable(w, r, r.PathValue("id"), r.PathValue("deliverable"), "changes")
	})
	m.HandleFunc("POST /v1/elcoders/developer/time-entries/start", func(w http.ResponseWriter, r *http.Request) { s.timer(w, r, "start", "") })
	m.HandleFunc("POST /v1/elcoders/developer/time-entries/{id}/stop", func(w http.ResponseWriter, r *http.Request) { s.timer(w, r, "stop", r.PathValue("id")) })
	m.HandleFunc("GET /v1/elcoders/developer/time-entries", func(w http.ResponseWriter, r *http.Request) { s.timeEntries(w, r) })
	m.HandleFunc("POST /v1/elcoders/admin/projects/{id}/assign", func(w http.ResponseWriter, r *http.Request) { s.assign(w, r, r.PathValue("id")) })
	m.HandleFunc("GET /v1/elcoders/client/invoices", func(w http.ResponseWriter, r *http.Request) { s.invoices(w, r) })
	m.HandleFunc("GET /v1/elcoders/developer/earnings", func(w http.ResponseWriter, r *http.Request) { s.earnings(w, r) })
	port := os.Getenv("PORT")
	if port == "" {
		port = "10011"
	}
	server := &http.Server{Addr: ":" + port, Handler: m, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("EL CODERS service listening on :%s", port)
	log.Fatal(server.ListenAndServe())
}

// parseResume extracts searchable text and contact candidates without saving
// the uploaded document. Callers must explicitly submit the application data.
func (s service) parseResume(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, (5<<20)+(64<<10))
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		fail(w, http.StatusBadRequest, "Upload a PDF resume up to 5 MB")
		return
	}
	file, header, err := r.FormFile("resume")
	if err != nil {
		fail(w, http.StatusBadRequest, "Resume PDF is required")
		return
	}
	defer file.Close()
	if header.Size > 5<<20 {
		fail(w, http.StatusRequestEntityTooLarge, "Resume must be 5 MB or smaller")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, (5<<20)+1))
	if err != nil || len(data) > 5<<20 {
		fail(w, http.StatusBadRequest, "Could not read the resume PDF")
		return
	}
	parsed, err := resume.Parse(data)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(w, http.StatusOK, parsed)
}

func (s service) createLead(w http.ResponseWriter, r *http.Request) {
	source := r.PathValue("source")
	if source != "consultation" && source != "careers" && source != "contact" {
		fail(w, http.StatusNotFound, "Unknown lead form")
		return
	}
	var in leadInput
	if !decode(w, r, &in) {
		fail(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = strings.TrimSpace(in.Email)
	in.Description = strings.TrimSpace(in.Description)
	address, err := mail.ParseAddress(in.Email)
	if err != nil || address.Address != in.Email || len(in.FullName) == 0 || len(in.FullName) > 160 || len(in.Description) < 10 || len(in.Description) > 10000 {
		fail(w, http.StatusBadRequest, "Name, valid email, and a project description of at least 10 characters are required")
		return
	}
	row := map[string]any{
		"source": source, "full_name": in.FullName, "email": in.Email,
		"company": nullable(in.Company), "phone": nullable(in.Phone),
		"description": in.Description, "budget_range": nullable(in.BudgetRange),
	}
	var created []map[string]any
	if err := s.db(r.Context(), http.MethodPost, "elcoders_leads", row, &created); err != nil || len(created) != 1 {
		fail(w, http.StatusServiceUnavailable, "Could not save your request right now")
		return
	}
	respond(w, http.StatusCreated, map[string]any{"id": created[0]["id"], "status": "received"})
}

func (s service) adminLeads(w http.ResponseWriter, r *http.Request) {
	if _, err := s.authorizePermission(r, []string{"admin.leads.read"}, "md_elcoders"); err != nil {
		fail(w, http.StatusForbidden, "MFA verified ELCODERS MD access required")
		return
	}
	var leads []map[string]any
	if err := s.db(r.Context(), http.MethodGet, "elcoders_leads?select=id,source,full_name,email,company,phone,description,budget_range,status,created_at,updated_at&order=created_at.desc&limit=200", nil, &leads); err != nil {
		fail(w, http.StatusServiceUnavailable, "Could not load ELCODERS leads")
		return
	}
	respond(w, http.StatusOK, leads)
}

func (s service) updateLead(w http.ResponseWriter, r *http.Request) {
	u, err := s.authorizePermission(r, []string{"admin.leads.update"}, "md_elcoders")
	if err != nil {
		fail(w, http.StatusForbidden, "MFA verified ELCODERS MD access required")
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, http.StatusBadRequest, "Invalid lead id")
		return
	}
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decode(w, r, &input) || strings.TrimSpace(input.Reason) == "" {
		fail(w, http.StatusBadRequest, "Lead status and a reason are required")
		return
	}
	args := map[string]any{"p_actor": u.ID, "p_lead": id, "p_status": input.Status, "p_reason": strings.TrimSpace(input.Reason)}
	var requestID string
	if err := s.db(r.Context(), http.MethodPost, "rpc/request_elcoders_lead_status", args, &requestID); err != nil {
		fail(w, http.StatusConflict, "Lead update request was rejected")
		return
	}
	respond(w, http.StatusAccepted, map[string]string{"request_id": requestID, "status": "pending_president_approval"})
}

func (s service) projects(w http.ResponseWriter, r *http.Request, kind string) {
	role := "client"
	column := "client_id"
	if kind == "developer" {
		role = "developer_senior"
		column = "developer_id"
	}
	permissions := []string{"project.read"}
	if kind == "client" {
		permissions = append(permissions, "client.projects.read")
	}
	u, err := s.authorizePermission(r, permissions, role, "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS account required")
		return
	}
	path := "elcoders_projects?select=id,title,description,developer_id,senior_dev_id,status,budget,currency,deadline,created_at&" + column + "=eq." + u.ID + "&order=created_at.desc"
	var rows []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, path, nil, &rows); err != nil {
		fail(w, 502, "Could not load projects")
		return
	}
	respond(w, 200, rows)
}
func (s service) project(w http.ResponseWriter, r *http.Request, kind, id string) {
	if !validUUID(id) {
		fail(w, 400, "Invalid project id")
		return
	}
	role := "client"
	if kind == "developer" {
		role = "developer_senior"
	}
	u, err := s.authorizePermission(r, []string{"project.read"}, role, "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS account required")
		return
	}
	var rows []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_projects?select=*&id=eq."+id, nil, &rows); err != nil || len(rows) != 1 {
		fail(w, 404, "Project not found")
		return
	}
	p := rows[0]
	allowed := p["client_id"] == u.ID || p["developer_id"] == u.ID || p["senior_dev_id"] == u.ID
	if kind == "client" && p["client_id"] != u.ID {
		allowed = false
	}
	if kind == "developer" && p["developer_id"] != u.ID && p["senior_dev_id"] != u.ID {
		allowed = false
	}
	if !allowed {
		fail(w, 404, "Project not found")
		return
	}
	respond(w, 200, p)
}
func (s service) submitDeliverable(w http.ResponseWriter, r *http.Request, projectID string) {
	u, err := s.authorizePermission(r, []string{"deliverable.submit"}, "developer_senior", "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS developer account required")
		return
	}
	if !validUUID(projectID) {
		fail(w, 400, "Invalid project id")
		return
	}
	var projects []map[string]any
	if err := s.db(r.Context(), http.MethodGet, "elcoders_projects?select=id&id=eq."+projectID+"&or=(developer_id.eq."+u.ID+",senior_dev_id.eq."+u.ID+")", nil, &projects); err != nil || len(projects) != 1 {
		fail(w, 404, "Assigned project not found")
		return
	}
	var in deliverableInput
	if !decode(w, r, &in) || strings.TrimSpace(in.Title) == "" {
		fail(w, 400, "Title is required")
		return
	}
	files := in.Files
	if len(files) == 0 {
		files = json.RawMessage("[]")
	}
	if !json.Valid(files) || files[0] != '[' {
		fail(w, 400, "Files must be a JSON array")
		return
	}
	var out string
	args := map[string]any{"p_user": u.ID, "p_project": projectID, "p_title": strings.TrimSpace(in.Title), "p_description": strings.TrimSpace(in.Description), "p_files": files, "p_git_commit": nullable(in.GitCommit)}
	if err := s.db(r.Context(), http.MethodPost, "rpc/submit_elcoders_deliverable", args, &out); err != nil {
		fail(w, 500, "Could not submit deliverable")
		return
	}
	respond(w, 201, map[string]string{"id": out, "status": "pending_review"})
}
func (s service) deliverables(w http.ResponseWriter, r *http.Request, id string) {
	u, err := s.authorizePermission(r, []string{"deliverable.read"}, "client")
	if err != nil {
		fail(w, 401, "Active EL CODERS client account required")
		return
	}
	if !validUUID(id) {
		fail(w, 400, "Invalid project id")
		return
	}
	var p []map[string]any
	if err := s.db(r.Context(), http.MethodGet, "elcoders_projects?select=id&id=eq."+id+"&client_id=eq."+u.ID, nil, &p); err != nil || len(p) != 1 {
		fail(w, 404, "Project not found")
		return
	}
	var rows []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_deliverables?select=id,project_id,milestone_id,developer_id,title,description,files,git_commit,status,feedback,submitted_at,revision_count&project_id=eq."+id+"&order=submitted_at.desc", nil, &rows); err != nil {
		fail(w, 502, "Could not load deliverables")
		return
	}
	respond(w, 200, rows)
}
func (s service) reviewDeliverable(w http.ResponseWriter, r *http.Request, project, id, action string) {
	permission := "deliverable.approve"
	if action == "changes" {
		permission = "deliverable.request_changes"
	}
	u, err := s.authorizePermission(r, []string{permission}, "client")
	if err != nil {
		fail(w, 401, "Active EL CODERS client account required")
		return
	}
	if !validUUID(project) || !validUUID(id) {
		fail(w, 400, "Invalid project or deliverable id")
		return
	}
	rpc := "approve_elcoders_deliverable"
	args := map[string]any{"p_user": u.ID, "p_project": project, "p_deliverable": id}
	if action == "changes" {
		rpc = "request_elcoders_changes"
		var in struct {
			Feedback string `json:"feedback"`
		}
		if !decode(w, r, &in) || strings.TrimSpace(in.Feedback) == "" {
			fail(w, 400, "Feedback is required")
			return
		}
		args["p_feedback"] = strings.TrimSpace(in.Feedback)
	}
	if err := s.db(r.Context(), http.MethodPost, "rpc/"+rpc, args, nil); err != nil {
		fail(w, 409, "Deliverable cannot be reviewed in its current state")
		return
	}
	respond(w, 200, map[string]string{"status": action})
}
func (s service) timer(w http.ResponseWriter, r *http.Request, action, id string) {
	permission := "time.start"
	if action == "stop" {
		permission = "time.stop"
	}
	u, err := s.authorizePermission(r, []string{permission}, "developer_senior", "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS developer account required")
		return
	}
	if action == "start" {
		var in struct {
			ProjectID string `json:"projectId"`
		}
		if !decode(w, r, &in) || !validUUID(in.ProjectID) {
			fail(w, 400, "Valid projectId required")
			return
		}
		var out string
		if err := s.db(r.Context(), http.MethodPost, "rpc/start_elcoders_timer", map[string]string{"p_user": u.ID, "p_project": in.ProjectID}, &out); err != nil {
			fail(w, 409, "Could not start timer for project")
			return
		}
		respond(w, 201, map[string]string{"id": out, "status": "running"})
		return
	}
	if !validUUID(id) {
		fail(w, 400, "Invalid time entry id")
		return
	}
	if err := s.db(r.Context(), http.MethodPost, "rpc/stop_elcoders_timer", map[string]string{"p_user": u.ID, "p_entry": id}, nil); err != nil {
		fail(w, 409, "Running timer not found")
		return
	}
	respond(w, 200, map[string]string{"id": id, "status": "completed"})
}
func (s service) timeEntries(w http.ResponseWriter, r *http.Request) {
	u, err := s.authorizePermission(r, []string{"time.read"}, "developer_senior", "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS developer account required")
		return
	}
	var rows []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_time_entries?select=*&developer_id=eq."+u.ID+"&order=started_at.desc&limit=100", nil, &rows); err != nil {
		fail(w, 502, "Could not load time entries")
		return
	}
	respond(w, 200, rows)
}
func (s service) assign(w http.ResponseWriter, r *http.Request, id string) {
	u, err := s.authorizePermission(r, []string{"project.assign_developer"}, "md_elcoders")
	if err != nil {
		fail(w, 403, "EL CODERS MD access required")
		return
	}
	if !validUUID(id) {
		fail(w, 400, "Invalid project id")
		return
	}
	var in struct {
		DeveloperID string `json:"developerId"`
	}
	if !decode(w, r, &in) || !validUUID(in.DeveloperID) {
		fail(w, 400, "Valid developerId required")
		return
	}
	var out string
	if err := s.db(r.Context(), http.MethodPost, "rpc/assign_elcoders_project", map[string]string{"p_md": u.ID, "p_project": id, "p_developer": in.DeveloperID}, &out); err != nil {
		fail(w, 409, "Project assignment failed")
		return
	}
	respond(w, 200, map[string]string{"conversation_id": out})
}
func (s service) invoices(w http.ResponseWriter, r *http.Request) {
	u, err := s.authorizePermission(r, []string{"invoice.read", "client.invoices.read"}, "client")
	if err != nil {
		fail(w, 401, "Active EL CODERS client account required")
		return
	}
	var rows []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_invoices?select=id,project_id,milestone_id,amount,currency,status,due_date,issued_at,paid_at&client_id=eq."+u.ID+"&order=issued_at.desc", nil, &rows); err != nil {
		fail(w, 502, "Could not load invoices")
		return
	}
	respond(w, 200, rows)
}

func (s service) dashboard(w http.ResponseWriter, r *http.Request, kind string) {
	role, column := "client", "client_id"
	if kind == "developer" {
		role, column = "developer_senior", "developer_id"
	}
	permissions := []string{"client.dashboard.read"}
	if kind == "developer" {
		permissions = []string{"project.read"}
	}
	u, err := s.authorizePermission(r, permissions, role, "developer_junior")
	if err != nil {
		fail(w, 401, "Active EL CODERS account required")
		return
	}
	var projects []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_projects?select=id,title,status,budget,currency,deadline,developer_id,client_id&"+column+"=eq."+u.ID+"&order=created_at.desc&limit=100", nil, &projects); err != nil {
		fail(w, 502, "Could not load dashboard projects")
		return
	}
	result := map[string]any{"projects": projects}
	if kind == "client" {
		var invoices []map[string]any
		if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_invoices?select=id,amount,currency,status,due_date,project_id&client_id=eq."+u.ID+"&order=issued_at.desc&limit=100", nil, &invoices); err != nil {
			fail(w, 502, "Could not load dashboard invoices")
			return
		}
		result["invoices"] = invoices
	}
	if kind == "developer" {
		var entries []map[string]any
		if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_time_entries?select=id,project_id,started_at,ended_at,duration_secs,status&developer_id=eq."+u.ID+"&order=started_at.desc&limit=100", nil, &entries); err != nil {
			fail(w, 502, "Could not load dashboard time entries")
			return
		}
		result["time_entries"] = entries
		var wallet []map[string]any
		if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_wallets?select=available,pending_payout,lifetime_earned&user_id=eq."+u.ID, nil, &wallet); err == nil && len(wallet) > 0 {
			result["wallet"] = wallet[0]
		}
	}
	respond(w, 200, result)
}

// eventStream exposes metadata-only President events to a participant after
// resolving each event to a project the signed-in user can already read.
func (s service) eventStream(w http.ResponseWriter, r *http.Request, kind string) {
	role := "client"
	if kind == "developer" {
		role = "developer_senior"
	}
	u, err := s.authorizePermission(r, []string{"project.read"}, role, "developer_junior")
	if err != nil {
		fail(w, http.StatusUnauthorized, "Active ELCODERS account required")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "Event streaming is unavailable")
		return
	}
	lastID, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	if fromQuery, parseErr := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64); parseErr == nil && fromQuery > lastID {
		lastID = fromQuery
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprint(w, "retry: 2000\n\n")
	flusher.Flush()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	nextRoleCheck := time.Now().Add(30 * time.Second)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			var events []map[string]any
			path := "president_event_stream?select=id,table_name,action,entity_id,created_at&arm=eq.elcoders&id=gt." + strconv.FormatInt(lastID, 10) + "&order=id.asc&limit=25"
			if err := s.db(r.Context(), http.MethodGet, path, nil, &events); err != nil {
				_, _ = fmt.Fprint(w, ": event source temporarily unavailable\n\n")
				flusher.Flush()
				continue
			}
			for _, event := range events {
				id, _ := event["id"].(float64)
				if int64(id) > lastID {
					lastID = int64(id)
				}
				if s.eventBelongsToUser(r.Context(), u.ID, kind, event) {
					data, _ := json.Marshal(event)
					_, _ = fmt.Fprintf(w, "id: %d\nevent: mutation\ndata: %s\n\n", int64(id), data)
				}
			}
			flusher.Flush()
			if time.Now().After(nextRoleCheck) {
				if _, err := s.authorize(r, u.Role); err != nil {
					return
				}
				nextRoleCheck = time.Now().Add(30 * time.Second)
			}
		}
	}
}

func (s service) eventBelongsToUser(ctx context.Context, userID, kind string, event map[string]any) bool {
	table, _ := event["table_name"].(string)
	entity, _ := event["entity_id"].(string)
	if !validUUID(entity) {
		return false
	}
	if table == "user_roles" {
		var rows []map[string]any
		return s.db(ctx, http.MethodGet, "user_roles?select=id&id=eq."+entity+"&user_id=eq."+userID+"&arm=eq.elcoders", nil, &rows) == nil && len(rows) == 1
	}
	column := "client_id"
	if kind == "developer" {
		column = "developer_id"
	}
	if table == "elcoders_projects" {
		var rows []map[string]any
		path := "elcoders_projects?select=id&id=eq." + entity + "&" + column + "=eq." + userID
		if kind == "developer" {
			path = "elcoders_projects?select=id&id=eq." + entity + "&or=(developer_id.eq." + userID + ",senior_dev_id.eq." + userID + ")"
		}
		return s.db(ctx, http.MethodGet, path, nil, &rows) == nil && len(rows) == 1
	}
	if table == "elcoders_payouts" && kind == "developer" {
		var rows []map[string]any
		return s.db(ctx, http.MethodGet, "elcoders_payouts?select=id&id=eq."+entity+"&developer_id=eq."+userID, nil, &rows) == nil && len(rows) == 1
	}
	if table == "elcoders_messages" {
		var messages []map[string]any
		if s.db(ctx, http.MethodGet, "elcoders_messages?select=channel_id&id=eq."+entity, nil, &messages) != nil || len(messages) != 1 {
			return false
		}
		channelID, _ := messages[0]["channel_id"].(string)
		if !validUUID(channelID) {
			return false
		}
		var conversations []map[string]any
		if s.db(ctx, http.MethodGet, "elcoders_conversations?select=project_id&id=eq."+channelID, nil, &conversations) != nil || len(conversations) != 1 {
			return false
		}
		projectID, _ := conversations[0]["project_id"].(string)
		if !validUUID(projectID) {
			return false
		}
		var projects []map[string]any
		path := "elcoders_projects?select=id&id=eq." + projectID + "&" + column + "=eq." + userID
		if kind == "developer" {
			path = "elcoders_projects?select=id&id=eq." + projectID + "&or=(developer_id.eq." + userID + ",senior_dev_id.eq." + userID + ")"
		}
		return s.db(ctx, http.MethodGet, path, nil, &projects) == nil && len(projects) == 1
	}
	projectTable := map[string]string{
		"elcoders_milestones":      "elcoders_milestones",
		"elcoders_deliverables":    "elcoders_deliverables",
		"elcoders_time_entries":    "elcoders_time_entries",
		"elcoders_invoices":        "elcoders_invoices",
		"elcoders_project_funding": "elcoders_project_funding",
		"elcoders_conversations":   "elcoders_conversations",
	}
	lookup, ok := projectTable[table]
	if !ok {
		return false
	}
	var rows []map[string]any
	if s.db(ctx, http.MethodGet, lookup+"?select=project_id&id=eq."+entity, nil, &rows) != nil || len(rows) != 1 {
		return false
	}
	projectID, _ := rows[0]["project_id"].(string)
	if !validUUID(projectID) {
		return false
	}
	var projects []map[string]any
	path := "elcoders_projects?select=id&id=eq." + projectID + "&" + column + "=eq." + userID
	if kind == "developer" {
		path = "elcoders_projects?select=id&id=eq." + projectID + "&or=(developer_id.eq." + userID + ",senior_dev_id.eq." + userID + ")"
	}
	return s.db(ctx, http.MethodGet, path, nil, &projects) == nil && len(projects) == 1
}
func (s service) earnings(w http.ResponseWriter, r *http.Request) {
	u, err := s.authorizePermission(r, []string{"payout.read"}, "developer_senior", "developer_junior")
	if err != nil {
		fail(w, 401, "Active developer account required")
		return
	}
	var wallet []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_wallets?select=available,pending_payout,lifetime_earned,currency&user_id=eq."+u.ID, nil, &wallet); err != nil {
		fail(w, 502, "Could not load earnings")
		return
	}
	var payouts []map[string]any
	if err := s.dbAsUser(r.Context(), u.AccessToken, http.MethodGet, "elcoders_payouts?select=id,amount,currency,status,requested_at,paid_at,rejection_reason&developer_id=eq."+u.ID+"&order=requested_at.desc", nil, &payouts); err != nil {
		fail(w, 502, "Could not load payout history")
		return
	}
	respond(w, 200, map[string]any{"wallet": wallet, "payouts": payouts})
}
func (s service) authorize(r *http.Request, role string) (identity, error) {
	if s.url == "" || s.anon == "" || s.service == "" {
		return identity{}, errors.New("service not configured")
	}
	token := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token = strings.TrimPrefix(h, "Bearer ")
	}
	if token == "" {
		if c, e := r.Cookie("elcoders_session"); e == nil {
			token = c.Value
		}
	}
	if token == "" {
		return identity{}, errors.New("session missing")
	}
	req, e := http.NewRequestWithContext(r.Context(), http.MethodGet, s.url+"/auth/v1/user", nil)
	if e != nil {
		return identity{}, e
	}
	req.Header.Set("apikey", s.anon)
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := s.client.Do(req)
	if e != nil {
		return identity{}, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return identity{}, errors.New("invalid session")
	}
	var u identity
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&u) != nil || !validUUID(u.ID) {
		return identity{}, errors.New("invalid identity")
	}
	var roles []struct {
		ID     string `json:"id"`
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if e = s.db(r.Context(), http.MethodGet, "user_roles?select=id&user_id=eq."+u.ID+"&arm=eq.elcoders&role=eq."+url.QueryEscape(role)+"&status=eq.active", nil, &roles); e != nil || len(roles) == 0 {
		return identity{}, errors.New("role missing")
	}
	u.AccessToken = token
	u.Role = role
	u.Status = "active"
	if role == "md_elcoders" {
		var mfa []struct {
			MFAVerified bool `json:"mfa_verified"`
		}
		if e = s.db(r.Context(), http.MethodGet, "admin_profiles?select=mfa_verified&user_id=eq."+u.ID, nil, &mfa); e != nil || len(mfa) != 1 || !mfa[0].MFAVerified {
			return identity{}, errors.New("verified administrator MFA required")
		}
	}
	return u, nil
}

var rolePermissions = map[string]map[string]bool{
	"md_elcoders":      {"*": true},
	"developer_senior": {"project.read": true, "project.assign_developer": true, "deliverable.read": true, "deliverable.submit": true, "milestone.read": true, "time.start": true, "time.stop": true, "time.read": true, "time.edit": true, "payout.read": true, "payout.request": true, "message.read": true, "message.send": true, "file.upload": true, "file.download": true},
	"developer_junior": {"project.read": true, "deliverable.read": true, "deliverable.submit": true, "milestone.read": true, "time.start": true, "time.stop": true, "time.read": true, "time.edit": true, "payout.read": true, "payout.request": true, "message.read": true, "message.send": true, "file.upload": true, "file.download": true},
	"client":           {"client.dashboard.read": true, "client.projects.read": true, "client.invoices.read": true, "client.invoices.pay": true, "client.documents.read": true, "client.settings.update": true, "project.read": true, "project.cancel": true, "deliverable.read": true, "deliverable.approve": true, "deliverable.request_changes": true, "milestone.read": true, "milestone.approve": true, "invoice.read": true, "payment.read": true, "time.read": true, "message.read": true, "message.send": true, "file.upload": true, "file.download": true},
	"support_elcoders": {"project.read": true, "deliverable.read": true, "milestone.read": true, "invoice.read": true, "payment.read": true, "time.read": true, "message.read": true, "message.send": true, "file.download": true, "support.tickets.read": true},
}

func (s service) authorizePermission(r *http.Request, permissions []string, roles ...string) (identity, error) {
	for _, role := range roles {
		allowed := rolePermissions[role]["*"]
		for _, permission := range permissions {
			allowed = allowed || rolePermissions[role][permission]
		}
		if !allowed {
			continue
		}
		if user, err := s.authorize(r, role); err == nil {
			return user, nil
		}
	}
	return identity{}, errors.New("permission denied")
}

func (s service) dbAsUser(ctx context.Context, token, method, path string, body, out any) error {
	return s.dbWithKey(ctx, method, path, body, out, s.anon, token)
}

func (s service) db(ctx context.Context, method, path string, body, out any) error {
	return s.dbWithKey(ctx, method, path, body, out, s.service, s.service)
}

func (s service) dbWithKey(ctx context.Context, method, path string, body, out any, apiKey, bearer string) error {
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		rd = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, s.url+"/rest/v1/"+path, rd)
	if e != nil {
		return e
	}
	req.Header.Set("apikey", apiKey)
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	resp, e := s.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	data, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil {
		return e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("database status %d", resp.StatusCode)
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
func nullable(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return strings.TrimSpace(v)
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}
