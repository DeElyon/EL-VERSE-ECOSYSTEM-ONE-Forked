package email

import (
	"bytes"
	"html/template"
	"time"
)

// TemplateData is intentionally limited to facts needed by each applicant email.
// Resume contents and reviewer notes must never be rendered into applicant mail.
type TemplateData struct {
	ApplicantName string
	RoleTitle     string
	InterviewType string
	ScheduledAt   time.Time
	DurationMin   int
	MeetingURL    string
	TrackingURL   string
	StageLabel    string
	OfferURL      string
	ExpiresAt     time.Time
}

type Message struct {
	Subject string
	HTML    string
	Text    string
}

var interviewTemplate = template.Must(template.New("interview").Parse(`<!doctype html><html><body style="margin:0;background:#04070e;color:#f1f5f9;font:16px Arial,sans-serif"><main style="max-width:600px;margin:32px auto;padding:32px;background:#070c17;border:1px solid #142033"><p style="color:#00d4ff">EL CODERS · Hiring</p><h1 style="font-size:24px">Interview scheduled</h1><p>Hello {{.ApplicantName}},</p><p>Your {{.InterviewType}} interview for <strong>{{.RoleTitle}}</strong> is scheduled for {{.ScheduledAt.UTC.Format "Monday, 02 January 2006 at 15:04 UTC"}} ({{.DurationMin}} minutes).</p>{{if .MeetingURL}}<p><a style="color:#00d4ff" href="{{.MeetingURL}}">Join the interview</a></p>{{end}}<p><a style="color:#00d4ff" href="{{.TrackingURL}}">View your application status</a></p><p style="color:#94a3b8">EL CODERS Talent</p></main></body></html>`))
var statusTemplate = template.Must(template.New("status").Parse(`<!doctype html><html><body style="margin:0;background:#04070e;color:#f1f5f9;font:16px Arial,sans-serif"><main style="max-width:600px;margin:32px auto;padding:32px;background:#070c17;border:1px solid #142033"><p style="color:#00d4ff">EL CODERS · Hiring</p><h1 style="font-size:24px">Your application was updated</h1><p>Hello {{.ApplicantName}},</p><p>Your application for <strong>{{.RoleTitle}}</strong> is now at: <strong>{{.StageLabel}}</strong>.</p><p><a style="color:#00d4ff" href="{{.TrackingURL}}">View your application status</a></p><p style="color:#94a3b8">EL CODERS Talent</p></main></body></html>`))
var offerTemplate = template.Must(template.New("offer").Parse(`<!doctype html><html><body style="margin:0;background:#04070e;color:#f1f5f9;font:16px Arial,sans-serif"><main style="max-width:600px;margin:32px auto;padding:32px;background:#070c17;border:1px solid #142033"><p style="color:#00d4ff">EL CODERS · Hiring</p><h1 style="font-size:24px">An offer from EL CODERS</h1><p>Hello {{.ApplicantName}},</p><p>We are pleased to share an offer for <strong>{{.RoleTitle}}</strong>. Please review it by {{.ExpiresAt.UTC.Format "02 January 2006"}}.</p><p><a style="display:inline-block;background:#facc15;color:#04070e;padding:12px 18px;text-decoration:none;font-weight:bold" href="{{.OfferURL}}">Review offer</a></p><p style="color:#94a3b8">EL CODERS Talent</p></main></body></html>`))

func Interview(data TemplateData) (Message, error) {
	return render(interviewTemplate, "Interview scheduled · EL CODERS", data, "Your EL CODERS interview is scheduled. View your application status for details.")
}
func ApplicationStatus(data TemplateData) (Message, error) {
	return render(statusTemplate, "Application update · EL CODERS", data, "Your EL CODERS application was updated. View your application status for details.")
}
func Offer(data TemplateData) (Message, error) {
	return render(offerTemplate, "An offer from EL CODERS", data, "EL CODERS has sent you an offer. Review the secure offer link before it expires.")
}

func render(t *template.Template, subject string, data TemplateData, text string) (Message, error) {
	var body bytes.Buffer
	if err := t.Execute(&body, data); err != nil {
		return Message{}, err
	}
	return Message{Subject: subject, HTML: body.String(), Text: text}, nil
}
