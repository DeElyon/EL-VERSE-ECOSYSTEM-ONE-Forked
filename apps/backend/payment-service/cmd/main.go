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
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/EL-VERSE-ECOSYSTEM/EL-VERSE-ECOSYSTEM-ONE/apps/backend/payment-service/internal/provider"
)

type config struct {
	paystackKey, paystackURL, supabaseURL, anonKey, serviceKey string
	client                                                     *http.Client
}
type initializeRequest struct {
	Purpose   string `json:"purpose"`
	RelatedID string `json:"relatedId"`
	Coupon    string `json:"coupon"`
}
type bankAccountRequest struct {
	BankName      string `json:"bank_name"`
	BankCode      string `json:"bank_code"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
}
type payoutRequest struct {
	Amount        json.Number `json:"amount"`
	BankAccountID string      `json:"bankAccountId"`
}
type identity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}
type resource struct {
	ID           string      `json:"id"`
	ClientID     string      `json:"client_id"`
	Amount       json.Number `json:"amount"`
	TotalAmount  json.Number `json:"total_amount"`
	Budget       json.Number `json:"budget"`
	ProjectID    string      `json:"project_id"`
	Status       string      `json:"status"`
	Currency     string      `json:"currency"`
	Stack        string      `json:"stack"`
	RankRequired string      `json:"rank_required"`
	LearnerID    string      `json:"learner_id"`
	InternID     string      `json:"intern_id"`
}
type payment struct {
	ID        string         `json:"id"`
	Arm       string         `json:"arm"`
	UserID    string         `json:"user_id"`
	Purpose   string         `json:"purpose"`
	RelatedID string         `json:"related_id"`
	Amount    json.Number    `json:"amount"`
	Currency  string         `json:"currency"`
	Status    string         `json:"status"`
	Reference string         `json:"reference"`
	Metadata  map[string]any `json:"metadata"`
}
type courseCoupon struct {
	Code       string `json:"code"`
	Email      string `json:"email"`
	PercentOff int    `json:"percent_off"`
}
type paystackResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string         `json:"authorization_url"`
		AccessCode       string         `json:"access_code"`
		Reference        string         `json:"reference"`
		ID               int64          `json:"id"`
		Status           string         `json:"status"`
		Amount           int64          `json:"amount"`
		Currency         string         `json:"currency"`
		Metadata         map[string]any `json:"metadata"`
		TransferCode     string         `json:"transfer_code"`
		RecipientCode    string         `json:"recipient_code"`
	} `json:"data"`
}
type webhookEvent struct {
	Event string `json:"event"`
	Data  struct {
		Reference    string `json:"reference"`
		TransferCode string `json:"transfer_code"`
	} `json:"data"`
}

func main() {
	c := config{paystackKey: os.Getenv("PAYSTACK_SECRET_KEY"), paystackURL: "https://api.paystack.co", supabaseURL: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"), anonKey: os.Getenv("SUPABASE_ANON_KEY"), serviceKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"), client: &http.Client{Timeout: 12 * time.Second}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/webhooks/paystack", func(w http.ResponseWriter, r *http.Request) { webhook(w, r, c) })
	mux.HandleFunc("POST /v1/{arm}/payments/initialize", func(w http.ResponseWriter, r *http.Request) { initialize(w, r, c, r.PathValue("arm")) })
	mux.HandleFunc("POST /v1/{arm}/admin/payouts/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		approvePayout(w, r, c, r.PathValue("arm"), r.PathValue("id"))
	})
	mux.HandleFunc("GET /v1/{arm}/admin/payouts", func(w http.ResponseWriter, r *http.Request) { listPayouts(w, r, c, r.PathValue("arm")) })
	mux.HandleFunc("POST /v1/{arm}/admin/payouts/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		rejectPayout(w, r, c, r.PathValue("arm"), r.PathValue("id"))
	})
	mux.HandleFunc("POST /v1/{arm}/payouts/request", func(w http.ResponseWriter, r *http.Request) { requestPayout(w, r, c, r.PathValue("arm")) })
	mux.HandleFunc("POST /v1/elspace/freelancer/payouts/request", func(w http.ResponseWriter, r *http.Request) { requestPayout(w, r, c, "elspace") })
	mux.HandleFunc("POST /v1/{arm}/bank-accounts", func(w http.ResponseWriter, r *http.Request) { addBankAccount(w, r, c, r.PathValue("arm")) })
	mux.HandleFunc("GET /v1/payments/callback", func(w http.ResponseWriter, r *http.Request) { callback(w, r, c) })
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]string{"status": "ok", "service": "payment-service"})
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "10002"
	}
	s := &http.Server{Addr: ":" + port, Handler: headers(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Payment service listening on :%s", port)
	log.Fatal(s.ListenAndServe())
}

func initialize(w http.ResponseWriter, r *http.Request, c config, arm string) {
	if arm != "elcoders" && arm != "elspace" && arm != "elites" && arm != "elaccess" {
		http.Error(w, "Unknown arm", 404)
		return
	}
	if c.paystackKey == "" || c.supabaseURL == "" || c.anonKey == "" || c.serviceKey == "" {
		http.Error(w, "Payment service is not configured", 503)
		return
	}
	var in initializeRequest
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !validUUID(in.RelatedID) {
		http.Error(w, "A valid relatedId is required", 400)
		return
	}
	if arm == "elcoders" && in.Purpose != "invoice" && in.Purpose != "deposit" && in.Purpose != "milestone" {
		http.Error(w, "Unsupported EL CODERS payment purpose", 400)
		return
	}
	if arm == "elspace" && in.Purpose != "escrow" && in.Purpose != "subscription" {
		http.Error(w, "Unsupported EL SPACE payment purpose", 400)
		return
	}
	if arm == "elites" && in.Purpose != "course" && in.Purpose != "mentorship_session" {
		http.Error(w, "Unsupported ELITES payment purpose", 400)
		return
	}
	if arm == "elaccess" && in.Purpose != "premium_verification" {
		http.Error(w, "Unsupported EL ACCESS payment purpose", 400)
		return
	}
	user, token, err := authenticate(r, c, arm)
	if err != nil {
		http.Error(w, "Authentication required", 401)
		return
	}
	roles := []struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}{}
	if err := db(r.Context(), c, http.MethodGet, "user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq."+arm+"&status=eq.active", nil, &roles); err != nil || len(roles) == 0 {
		http.Error(w, "Active account required on this arm", 403)
		return
	}
	if arm == "elites" {
		allowed := false
		for _, role := range roles {
			if role.Role == "learner" || role.Role == "tutor" {
				allowed = true
			}
		}
		if !allowed {
			http.Error(w, "ELITES learner access is required", 403)
			return
		}
	}
	var res []resource
	table, filter := "", ""
	if arm == "elcoders" && in.Purpose == "invoice" {
		table = "elcoders_invoices"
		filter = "client_id=eq." + user.ID + "&status=eq.pending"
	} else if arm == "elcoders" && in.Purpose == "deposit" {
		table = "elcoders_projects"
		filter = "client_id=eq." + user.ID + "&status=eq.scoping"
	} else if arm == "elcoders" && in.Purpose == "milestone" {
		table = "elcoders_milestones"
		filter = "status=eq.pending"
	}
	if arm == "elspace" && in.Purpose == "escrow" {
		table = "elspace_contracts"
		filter = "client_id=eq." + user.ID + "&status=eq.pending_escrow"
	}
	if arm == "elites" && in.Purpose == "course" {
		table, filter = "elites_courses", "status=eq.published"
	}
	if arm == "elites" && in.Purpose == "mentorship_session" {
		table, filter = "elites_mentorship_sessions", "learner_id=eq."+user.ID+"&status=eq.pending_payment"
	}
	if arm == "elaccess" && in.Purpose == "premium_verification" {
		table, filter = "elaccess_premium_verifications", "intern_id=eq."+user.ID+"&status=eq.pending"
	}
	if table == "" {
		http.Error(w, "Payment purpose requires a supported billable record", 400)
		return
	}
	selectFields := "id,client_id,amount,status,currency"
	if arm == "elcoders" && in.Purpose == "deposit" {
		selectFields = "id,client_id,budget,status,currency"
	}
	if arm == "elcoders" && in.Purpose == "milestone" {
		var funding []map[string]any
		if err := db(r.Context(), c, http.MethodGet, "elcoders_project_funding?select=id&milestone_id=eq."+in.RelatedID, nil, &funding); err != nil || len(funding) > 0 {
			http.Error(w, "Milestone is already funded", 409)
			return
		}
	}
	if arm == "elcoders" && in.Purpose == "milestone" {
		selectFields = "id,amount,status,project_id"
		var ms []resource
		if err := db(r.Context(), c, http.MethodGet, "elcoders_milestones?select=id,amount,status,project_id&id=eq."+in.RelatedID+"&status=eq.pending", nil, &ms); err != nil || len(ms) != 1 {
			http.Error(w, "Milestone is not payable", 404)
			return
		}
		var projects []resource
		if err := db(r.Context(), c, http.MethodGet, "elcoders_projects?select=id,client_id,currency&id=eq."+ms[0].ProjectID+"&client_id=eq."+user.ID, nil, &projects); err != nil || len(projects) != 1 {
			http.Error(w, "Milestone project not found", 404)
			return
		}
		ms[0].ClientID = projects[0].ClientID
		ms[0].Currency = projects[0].Currency
		res = ms
	}
	if arm == "elcoders" && in.Purpose == "deposit" {
		var funding []map[string]any
		if err := db(r.Context(), c, http.MethodGet, "elcoders_project_funding?select=id&project_id=eq."+in.RelatedID+"&kind=eq.deposit", nil, &funding); err != nil || len(funding) > 0 {
			http.Error(w, "Project deposit is already funded", 409)
			return
		}
	}
	if arm == "elspace" {
		selectFields = "id,client_id,total_amount,status,currency"
	}
	if arm == "elites" && in.Purpose == "course" {
		selectFields = "id,amount:price,currency,stack,rank_required,status"
	}
	if arm == "elites" && in.Purpose == "mentorship_session" {
		selectFields = "id,amount,currency,status,learner_id"
	}
	if arm == "elaccess" && in.Purpose == "premium_verification" {
		selectFields = "id,amount,currency,status,intern_id"
	}
	if !(arm == "elcoders" && in.Purpose == "milestone") {
		if err := db(r.Context(), c, http.MethodGet, table+"?select="+selectFields+"&id=eq."+in.RelatedID+"&"+filter, nil, &res); err != nil || len(res) != 1 {
			http.Error(w, "Billable record not found or not payable", 404)
			return
		}
	}
	if arm == "elites" && in.Purpose == "course" {
		var ranks []struct {
			ToRank string `json:"to_rank"`
		}
		if err := db(r.Context(), c, http.MethodGet, "elites_rank_history?select=to_rank&user_id=eq."+user.ID+"&stack=eq."+url.QueryEscape(res[0].Stack)+"&order=created_at.desc&limit=1", nil, &ranks); err != nil {
			http.Error(w, "Could not check learner rank", 500)
			return
		}
		learnerRank := "E"
		if len(ranks) > 0 {
			learnerRank = ranks[0].ToRank
		}
		if rankValue(learnerRank) < rankValue(res[0].RankRequired) {
			http.Error(w, "Course rank requirement has not been met", 403)
			return
		}
		var enrolled []map[string]any
		if err := db(r.Context(), c, http.MethodGet, "elites_enrollments?select=id&user_id=eq."+user.ID+"&course_id=eq."+in.RelatedID, nil, &enrolled); err != nil || len(enrolled) > 0 {
			http.Error(w, "Learner is already enrolled", 409)
			return
		}
	}
	metadata := map[string]any{"arm": arm, "purpose": in.Purpose, "related_id": in.RelatedID, "user_id": user.ID}
	amount := res[0].Amount
	if strings.TrimSpace(in.Coupon) != "" {
		if arm != "elites" || in.Purpose != "course" {
			http.Error(w, "Coupon codes apply only to an ELITES course purchase", 400)
			return
		}
		var coupons []courseCoupon
		query := "elites_coupons?select=code,email,percent_off&code=eq." + url.QueryEscape(strings.TrimSpace(in.Coupon)) + "&email=eq." + url.QueryEscape(user.Email) + "&redeemed_at=is.null&expires_at=gt." + url.QueryEscape(time.Now().UTC().Format(time.RFC3339))
		if err := db(r.Context(), c, http.MethodGet, query, nil, &coupons); err != nil || len(coupons) != 1 || coupons[0].PercentOff <= 0 || coupons[0].PercentOff > 100 {
			http.Error(w, "Coupon is invalid, expired, or belongs to another email", 400)
			return
		}
		fullPriceMinor, err := toMinor(string(amount))
		if err != nil || fullPriceMinor <= 0 {
			http.Error(w, "Coupon cannot be used for a free course", 409)
			return
		}
		discounted := (fullPriceMinor*int64(100-coupons[0].PercentOff) + 50) / 100
		amount = json.Number(fmt.Sprintf("%d.%02d", discounted/100, discounted%100))
		metadata["coupon_code"] = coupons[0].Code
	}
	if arm == "elites" && in.Purpose == "mentorship_session" {
		if len(res) != 1 || res[0].LearnerID != user.ID {
			http.Error(w, "Mentorship session is not payable by this learner", 404)
			return
		}
	}
	if arm == "elaccess" && in.Purpose == "premium_verification" && (len(res) != 1 || res[0].InternID != user.ID) {
		http.Error(w, "Premium verification is not payable by this intern", 404)
		return
	}
	if amount == "" {
		amount = res[0].Amount
	}
	if arm == "elcoders" && in.Purpose == "deposit" {
		amount, err = thirtyPercent(res[0].Budget)
		if err != nil {
			http.Error(w, "Project has no valid budget", 409)
			return
		}
	}
	if amount == "" {
		amount = res[0].TotalAmount
	}
	currency := res[0].Currency
	if currency == "" {
		currency = "NGN"
	}
	kobo, err := toMinor(string(amount))
	if err != nil || kobo <= 0 {
		http.Error(w, "Invalid billable amount", 500)
		return
	}
	feeMinor, feeErr := paystackFeeMinor(currency, kobo)
	if feeErr != nil {
		http.Error(w, "Unsupported payment currency", 400)
		return
	}
	grossMinor := kobo + feeMinor
	grossAmount, grossErr := minorToMajor(grossMinor)
	if grossErr != nil {
		http.Error(w, "Could not calculate checkout amount", 500)
		return
	}
	ref, err := newReference()
	if err != nil {
		http.Error(w, "Unable to create payment reference", 500)
		return
	}
	metadata["base_amount_minor"] = kobo
	metadata["paystack_fee_minor"] = feeMinor
	metadata["gross_amount_minor"] = grossMinor
	metadata["fee_bearer"] = "customer"
	row := payment{Arm: arm, UserID: user.ID, Purpose: in.Purpose, RelatedID: in.RelatedID, Amount: grossAmount, Currency: currency, Status: "pending", Reference: ref, Metadata: metadata}
	created := []payment{}
	if err := db(r.Context(), c, http.MethodPost, "payments", row, &created); err != nil || len(created) != 1 {
		http.Error(w, "Could not create payment record", 500)
		return
	}
	row = created[0]
	if in.Purpose == "escrow" {
		hold := map[string]any{"contract_id": in.RelatedID, "amount": amount, "currency": currency, "status": "pending", "payment_id": row.ID}
		var oldHolds []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := db(r.Context(), c, http.MethodGet, "elspace_escrow_holds?select=id,status&contract_id=eq."+in.RelatedID, nil, &oldHolds); err != nil {
			_ = patchPayment(r.Context(), c, ref, map[string]any{"status": "failed"})
			http.Error(w, "Could not check escrow hold", 500)
			return
		}
		var holdErr error
		if len(oldHolds) == 1 && oldHolds[0].Status == "pending" {
			holdErr = db(r.Context(), c, http.MethodPatch, "elspace_escrow_holds?id=eq."+oldHolds[0].ID+"&status=eq.pending", map[string]any{"payment_id": row.ID}, nil)
		} else if len(oldHolds) == 0 {
			holdErr = db(r.Context(), c, http.MethodPost, "elspace_escrow_holds", hold, nil)
		} else {
			holdErr = errors.New("escrow already funded or multiple holds found")
		}
		if holdErr != nil {
			_ = patchPayment(r.Context(), c, ref, map[string]any{"status": "failed"})
			http.Error(w, "Could not create escrow hold", 500)
			return
		}
	}
	body := map[string]any{"email": user.Email, "amount": grossMinor, "currency": currency, "reference": ref, "callback_url": os.Getenv("PAYSTACK_CALLBACK_URL"), "metadata": metadata}
	var ps paystackResponse
	if err := paystack(r.Context(), c, http.MethodPost, "transaction/initialize", body, &ps); err != nil || !ps.Status || ps.Data.AuthorizationURL == "" {
		_ = patchPayment(r.Context(), c, ref, map[string]any{"status": "failed"})
		http.Error(w, "Paystack could not initialize checkout", 502)
		return
	}
	_ = token
	respond(w, 200, map[string]any{"authorization_url": ps.Data.AuthorizationURL, "reference": ref, "base_amount_minor": kobo, "paystack_fee_minor": feeMinor, "gross_amount_minor": grossMinor, "currency": currency})
}

func webhook(w http.ResponseWriter, r *http.Request, c config) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Invalid body", 400)
		return
	}
	if !provider.VerifyPaystackWebhook(raw, r.Header.Get("x-paystack-signature")) {
		http.Error(w, "Invalid signature", 401)
		return
	}
	var evt webhookEvent
	if json.Unmarshal(raw, &evt) != nil || evt.Data.Reference == "" {
		http.Error(w, "Invalid event", 400)
		return
	}
	if evt.Event != "charge.success" && evt.Event != "transfer.success" && evt.Event != "transfer.failed" {
		w.WriteHeader(200)
		return
	}
	if evt.Event == "transfer.success" || evt.Event == "transfer.failed" {
		if err := fulfillTransfer(r.Context(), c, evt.Event, evt.Data.TransferCode); err != nil {
			http.Error(w, "Transfer fulfillment failed", 500)
			return
		}
		w.WriteHeader(200)
		return
	}
	if evt.Data.Reference == "" {
		http.Error(w, "Missing transaction reference", 400)
		return
	}
	var verified paystackResponse
	if err := paystack(r.Context(), c, http.MethodGet, "transaction/verify/"+url.PathEscape(evt.Data.Reference), nil, &verified); err != nil {
		http.Error(w, "Could not verify transaction", 502)
		return
	}
	if !verified.Status || verified.Data.Status != "success" || verified.Data.Reference != evt.Data.Reference {
		http.Error(w, "Transaction is not successful", 400)
		return
	}
	var rows []payment
	if err := db(r.Context(), c, http.MethodGet, "payments?select=id,arm,user_id,purpose,related_id,amount,currency,status,reference,metadata&reference=eq."+url.QueryEscape(evt.Data.Reference), nil, &rows); err != nil || len(rows) != 1 {
		http.Error(w, "Payment reference not found", 404)
		return
	}
	p := rows[0]
	kobo, err := toMinor(string(p.Amount))
	if err != nil || kobo != verified.Data.Amount || !strings.EqualFold(p.Currency, verified.Data.Currency) {
		http.Error(w, "Verified amount does not match payment ledger", 400)
		return
	}
	if p.Status != "pending" && p.Status != "success" {
		http.Error(w, "Payment is not pending", 409)
		return
	}
	if p.Status == "pending" {
		if err := patchPayment(r.Context(), c, p.Reference, map[string]any{"status": "success", "paystack_transaction_id": verified.Data.ID}); err != nil {
			http.Error(w, "Could not update payment ledger", 500)
			return
		}
	}
	if p.Status == "success" {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("Already processed"))
		return
	}
	if err := fulfill(r.Context(), c, p); err != nil {
		http.Error(w, "Payment verified; fulfillment will retry", 500)
		return
	}
	w.WriteHeader(200)
	if p.Status == "success" {
		_, _ = w.Write([]byte("Already processed"))
	} else {
		_, _ = w.Write([]byte("Accepted"))
	}
}

func fulfill(ctx context.Context, c config, p payment) error {
	switch p.Purpose {
	case "invoice":
		return db(ctx, c, http.MethodPost, "rpc/fulfill_elcoders_payment", map[string]string{"p_payment": p.ID}, nil)
	case "deposit", "milestone":
		return db(ctx, c, http.MethodPost, "rpc/fulfill_elcoders_payment", map[string]string{"p_payment": p.ID}, nil)
	case "escrow":
		return db(ctx, c, http.MethodPost, "rpc/fund_elspace_escrow", map[string]string{"p_contract": p.RelatedID, "p_payment": p.ID}, nil)
	case "course", "mentorship_session", "premium_verification":
		return db(ctx, c, http.MethodPost, "rpc/fulfill_arm_payment", map[string]string{"p_payment": p.ID}, nil)
	default:
		return fmt.Errorf("no fulfillment for purpose %q", p.Purpose)
	}
}

func rankValue(rank string) int {
	for i, value := range []string{"E", "D", "C", "B", "A", "S"} {
		if rank == value {
			return i
		}
	}
	return -1
}

func approvePayout(w http.ResponseWriter, r *http.Request, c config, arm, id string) {
	if (arm != "elcoders" && arm != "elspace") || !validUUID(id) {
		http.Error(w, "Invalid payout", 400)
		return
	}
	if c.paystackKey == "" {
		http.Error(w, "Paystack is not configured", 503)
		return
	}
	user, _, err := authenticate(r, c, arm)
	if err != nil {
		http.Error(w, "Authentication required", 401)
		return
	}
	var admins []struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err := db(r.Context(), c, http.MethodGet, "user_roles?select=role,status&user_id=eq."+user.ID+"&arm=eq."+arm+"&role=eq.md_"+arm+"&status=eq.active", nil, &admins); err != nil || len(admins) == 0 {
		http.Error(w, "Arm administrator access required", 403)
		return
	}
	table, ownerColumn := "elcoders_payouts", "developer_id"
	if arm == "elspace" {
		table, ownerColumn = "elspace_payouts", "freelancer_id"
	}
	var rows []struct {
		ID                string      `json:"id"`
		Amount            json.Number `json:"amount"`
		Currency          string      `json:"currency"`
		Recipient         string      `json:"paystack_recipient_code"`
		TransferReference string      `json:"paystack_transfer_reference"`
		Status            string      `json:"status"`
	}
	selectSQL := "id," + ownerColumn + ",amount,currency,paystack_recipient_code,paystack_transfer_reference,status"
	if arm == "elspace" {
		selectSQL = "id,freelancer_id,amount,currency,paystack_recipient_code,paystack_transfer_reference,status"
	} else {
		selectSQL = "id,developer_id,amount,currency,paystack_recipient_code,paystack_transfer_reference,status"
	}
	if err := db(r.Context(), c, http.MethodGet, table+"?select="+selectSQL+"&id=eq."+id, nil, &rows); err != nil || len(rows) != 1 {
		http.Error(w, "Payout not found", 404)
		return
	}
	p := rows[0]
	if p.Status == "processing" || p.Status == "paid" {
		respond(w, 200, map[string]string{"status": p.Status})
		return
	}
	if p.Status != "pending" && p.Status != "approved" {
		http.Error(w, "Payout cannot be approved", 409)
		return
	}
	if p.Recipient == "" {
		http.Error(w, "Payout recipient has not been configured", 409)
		return
	}
	minor, err := toMinor(string(p.Amount))
	if err != nil || minor <= 0 {
		http.Error(w, "Invalid payout amount", 500)
		return
	}
	if p.TransferReference == "" {
		p.TransferReference, err = newReference()
		if err != nil {
			http.Error(w, "Could not reserve transfer reference", 500)
			return
		}
		if p.Status == "pending" {
			var reserved []map[string]any
			if err := db(r.Context(), c, http.MethodPatch, table+"?id=eq."+id+"&status=eq.pending", map[string]any{"status": "approved", "approved_by": user.ID, "paystack_transfer_reference": p.TransferReference}, &reserved); err != nil || len(reserved) != 1 {
				http.Error(w, "Payout is already being processed", 409)
				return
			}
		} else {
			if err := db(r.Context(), c, http.MethodPatch, table+"?id=eq."+id+"&status=eq.approved", map[string]any{"paystack_transfer_reference": p.TransferReference}, nil); err != nil {
				http.Error(w, "Could not reserve transfer reference", 500)
				return
			}
		}
	} else if p.Status == "pending" {
		var reserved []map[string]any
		if err := db(r.Context(), c, http.MethodPatch, table+"?id=eq."+id+"&status=eq.pending", map[string]any{"status": "approved", "approved_by": user.ID}, &reserved); err != nil || len(reserved) != 1 {
			http.Error(w, "Payout is already being processed", 409)
			return
		}
	}
	ref := p.TransferReference
	var transfer paystackResponse
	err = paystack(r.Context(), c, http.MethodPost, "transfer", map[string]any{"source": "balance", "amount": minor, "recipient": p.Recipient, "reference": ref, "reason": arm + " payout"}, &transfer)
	if err != nil || !transfer.Status || transfer.Data.TransferCode == "" {
		_ = db(r.Context(), c, http.MethodPatch, table+"?id=eq."+id+"&status=eq.approved", map[string]any{"status": "pending", "paystack_transfer_reference": nil}, nil)
		http.Error(w, "Paystack transfer could not be started", 502)
		return
	}
	if err := db(r.Context(), c, http.MethodPatch, table+"?id=eq."+id+"&status=eq.approved", map[string]any{"status": "processing", "approved_by": user.ID, "paystack_transfer_code": transfer.Data.TransferCode}, nil); err != nil {
		http.Error(w, "Could not save payout transfer", 500)
		return
	}
	respond(w, 200, map[string]string{"status": "processing", "transfer_code": transfer.Data.TransferCode})
}

func requireArmAdmin(r *http.Request, c config, arm string) (identity, error) {
	user, _, err := authenticate(r, c, arm)
	if err != nil {
		return identity{}, err
	}
	var roles []struct {
		Role string `json:"role"`
	}
	if err := db(r.Context(), c, http.MethodGet, "user_roles?select=role&user_id=eq."+user.ID+"&arm=eq."+arm+"&role=eq.md_"+arm+"&status=eq.active", nil, &roles); err != nil {
		return identity{}, err
	}
	if len(roles) == 0 {
		return identity{}, errors.New("administrator role required")
	}
	return user, nil
}

func listPayouts(w http.ResponseWriter, r *http.Request, c config, arm string) {
	if arm != "elcoders" && arm != "elspace" {
		http.Error(w, "Unknown arm", 404)
		return
	}
	if _, err := requireArmAdmin(r, c, arm); err != nil {
		http.Error(w, "Arm administrator access required", 403)
		return
	}
	table, owner := "elcoders_payouts", "developer_id"
	if arm == "elspace" {
		table, owner = "elspace_payouts", "freelancer_id"
	}
	var rows []map[string]any
	if err := db(r.Context(), c, http.MethodGet, table+"?select=id,"+owner+",amount,currency,status,requested_at,paid_at,rejection_reason&order=requested_at.desc", nil, &rows); err != nil {
		http.Error(w, "Could not load payouts", 502)
		return
	}
	respond(w, 200, rows)
}

func rejectPayout(w http.ResponseWriter, r *http.Request, c config, arm, id string) {
	if (arm != "elcoders" && arm != "elspace") || !validUUID(id) {
		http.Error(w, "Invalid payout", 400)
		return
	}
	if _, err := requireArmAdmin(r, c, arm); err != nil {
		http.Error(w, "Arm administrator access required", 403)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 500 {
		http.Error(w, "A rejection reason of at most 500 characters is required", 400)
		return
	}
	rpc := "reject_elcoders_payout"
	if arm == "elspace" {
		rpc = "reject_elspace_payout"
	}
	if err := db(r.Context(), c, http.MethodPost, "rpc/"+rpc, map[string]any{"p_id": id, "p_reason": strings.TrimSpace(in.Reason)}, nil); err != nil {
		http.Error(w, "Payout could not be rejected", 409)
		return
	}
	respond(w, 200, map[string]string{"id": id, "status": "rejected"})
}

func requestPayout(w http.ResponseWriter, r *http.Request, c config, arm string) {
	if arm != "elcoders" && arm != "elspace" {
		http.Error(w, "Unknown arm", 404)
		return
	}
	var in payoutRequest
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || !validUUID(in.BankAccountID) {
		http.Error(w, "Valid amount and bankAccountId are required", 400)
		return
	}
	if _, err := toMinor(string(in.Amount)); err != nil || in.Amount == "" {
		http.Error(w, "Invalid payout amount", 400)
		return
	}
	user, _, err := authenticate(r, c, arm)
	if err != nil {
		http.Error(w, "Authentication required", 401)
		return
	}
	role := "developer_junior"
	rpc := "request_elcoders_payout"
	if arm == "elspace" {
		role = "freelancer"
		rpc = "request_elspace_payout"
	}
	var roles []struct {
		Role string `json:"role"`
	}
	if err := db(r.Context(), c, http.MethodGet, "user_roles?select=role&user_id=eq."+user.ID+"&arm=eq."+arm+"&status=eq.active", nil, &roles); err != nil {
		http.Error(w, "Could not check account role", 502)
		return
	}
	ok := false
	for _, v := range roles {
		if v.Role == role || (arm == "elcoders" && v.Role == "developer_senior") {
			ok = true
		}
	}
	if !ok {
		http.Error(w, "Active freelancer or developer account required", 403)
		return
	}
	var payoutID string
	args := map[string]any{"p_user": user.ID, "p_amount": string(in.Amount), "p_bank_account": in.BankAccountID}
	if err := db(r.Context(), c, http.MethodPost, "rpc/"+rpc, args, &payoutID); err != nil || payoutID == "" {
		http.Error(w, "Insufficient balance or bank account unavailable", 409)
		return
	}
	respond(w, 201, map[string]string{"id": payoutID, "status": "pending"})
}

func addBankAccount(w http.ResponseWriter, r *http.Request, c config, arm string) {
	if arm != "elcoders" && arm != "elspace" {
		http.Error(w, "Unknown arm", 404)
		return
	}
	var in bankAccountRequest
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.BankCode == "" || in.BankName == "" || in.AccountName == "" || len(in.AccountNumber) != 10 {
		http.Error(w, "Bank name, bank code, account name and 10-digit account number are required", 400)
		return
	}
	for _, ch := range in.AccountNumber {
		if ch < '0' || ch > '9' {
			http.Error(w, "Account number must contain 10 digits", 400)
			return
		}
	}
	user, _, err := authenticate(r, c, arm)
	if err != nil {
		http.Error(w, "Authentication required", 401)
		return
	}
	role := "developer_junior"
	if arm == "elspace" {
		role = "freelancer"
	}
	var roles []struct {
		Role string `json:"role"`
	}
	if err := db(r.Context(), c, http.MethodGet, "user_roles?select=role&user_id=eq."+user.ID+"&arm=eq."+arm+"&status=eq.active", nil, &roles); err != nil {
		http.Error(w, "Could not check account role", 502)
		return
	}
	allowed := false
	for _, x := range roles {
		if x.Role == role || (arm == "elcoders" && x.Role == "developer_senior") {
			allowed = true
		}
	}
	if !allowed {
		http.Error(w, "Active payout account required", 403)
		return
	}
	var recipient paystackResponse
	body := map[string]string{"type": "nuban", "name": in.AccountName, "account_number": in.AccountNumber, "bank_code": in.BankCode, "currency": "NGN"}
	if err := paystack(r.Context(), c, http.MethodPost, "transferrecipient", body, &recipient); err != nil || !recipient.Status || recipient.Data.RecipientCode == "" {
		http.Error(w, "Paystack could not verify the bank recipient", 502)
		return
	}
	account := map[string]any{"user_id": user.ID, "arm": arm, "bank_name": in.BankName, "account_name": in.AccountName, "account_number_last4": in.AccountNumber[6:], "currency": "NGN", "paystack_recipient_code": recipient.Data.RecipientCode, "active": true}
	var created []struct {
		ID          string `json:"id"`
		BankName    string `json:"bank_name"`
		AccountName string `json:"account_name"`
		Last4       string `json:"account_number_last4"`
	}
	if err := db(r.Context(), c, http.MethodPost, "arm_bank_accounts", account, &created); err != nil || len(created) != 1 {
		http.Error(w, "Could not save payout account", 500)
		return
	}
	respond(w, 201, map[string]string{"id": created[0].ID, "bank_name": created[0].BankName, "account_name": created[0].AccountName, "account_number_last4": created[0].Last4})
}

func fulfillTransfer(ctx context.Context, c config, event, transferCode string) error {
	if transferCode == "" {
		return errors.New("missing Paystack transfer code")
	}
	for _, table := range []string{"elcoders_payouts", "elspace_payouts"} {
		var rows []struct {
			ID     string `json:"id"`
			UserID string `json:"developer_id"`
			Status string `json:"status"`
		}
		column := "developer_id"
		if table == "elspace_payouts" {
			column = "freelancer_id"
		}
		if err := db(ctx, c, http.MethodGet, table+"?select=id,"+column+",status&paystack_transfer_code=eq."+url.QueryEscape(transferCode), nil, &rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		if len(rows) != 1 {
			return errors.New("ambiguous payout transfer")
		}
		rpc := "settle_elcoders_payout"
		if table == "elspace_payouts" {
			rpc = "settle_elspace_payout"
		}
		if err := db(ctx, c, http.MethodPost, "rpc/"+rpc, map[string]any{"p_id": rows[0].ID, "p_succeeded": event == "transfer.success"}, nil); err != nil {
			return err
		}
		return nil
	}
	return errors.New("payout transfer not found")
}

func callback(w http.ResponseWriter, r *http.Request, c config) {
	ref := r.URL.Query().Get("reference")
	if ref == "" {
		ref = r.URL.Query().Get("trxref")
	}
	if ref == "" {
		http.Error(w, "Missing transaction reference", 400)
		return
	}
	var v paystackResponse
	if err := paystack(r.Context(), c, http.MethodGet, "transaction/verify/"+url.PathEscape(ref), nil, &v); err != nil {
		http.Error(w, "Verification unavailable", 502)
		return
	}
	respond(w, 200, map[string]any{"reference": ref, "status": v.Data.Status})
}

func authenticate(r *http.Request, c config, arm string) (identity, string, error) {
	token := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token = strings.TrimPrefix(h, "Bearer ")
	}
	if token == "" {
		if ck, e := r.Cookie(arm + "_session"); e == nil {
			token = ck.Value
		}
	}
	if token == "" {
		return identity{}, "", errors.New("missing session")
	}
	req, e := http.NewRequestWithContext(r.Context(), http.MethodGet, c.supabaseURL+"/auth/v1/user", nil)
	if e != nil {
		return identity{}, "", e
	}
	req.Header.Set("apikey", c.anonKey)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, e := c.client.Do(req)
	if e != nil {
		return identity{}, "", e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return identity{}, "", errors.New("invalid session")
	}
	var u identity
	e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u)
	if e != nil || u.ID == "" || u.Email == "" {
		return identity{}, "", errors.New("invalid identity")
	}
	return u, token, nil
}

func db(ctx context.Context, c config, method, path string, body, out any) error {
	if c.supabaseURL == "" || c.serviceKey == "" {
		return errors.New("database is not configured")
	}
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		rd = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.supabaseURL+"/rest/v1/"+path, rd)
	if e != nil {
		return e
	}
	req.Header.Set("apikey", c.serviceKey)
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	resp, e := c.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if e != nil {
		return e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("database returned %d", resp.StatusCode)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}
func patchPayment(ctx context.Context, c config, ref string, values any) error {
	return db(ctx, c, http.MethodPatch, "payments?reference=eq."+url.QueryEscape(ref)+"&status=eq.pending", values, nil)
}
func paystack(ctx context.Context, c config, method, path string, body, out any) error {
	if c.paystackKey == "" {
		return errors.New("Paystack is not configured")
	}
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		rd = bytes.NewReader(b)
	}
	baseURL := c.paystackURL
	if baseURL == "" {
		baseURL = "https://api.paystack.co"
	}
	req, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(baseURL, "/")+"/"+path, rd)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.paystackKey)
	req.Header.Set("Content-Type", "application/json")
	resp, e := c.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if e != nil {
		return e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Paystack returned %d", resp.StatusCode)
	}
	return json.Unmarshal(b, out)
}
func newReference() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return fmt.Sprintf("elv_%s-%s-%s-%s-%s", h[:8], h[8:12], h[12:16], h[16:20], h[20:]), nil
}
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, ch := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if ch != '-' {
				return false
			}
			continue
		}
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}
func toMinor(value string) (int64, error) {
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return 0, errors.New("invalid amount")
	}
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() {
		return 0, errors.New("amount has sub-kobo precision")
	}
	if !r.Num().IsInt64() {
		return 0, errors.New("amount too large")
	}
	return r.Num().Int64(), nil
}

func paystackFeeMinor(currency string, baseMinor int64) (int64, error) {
	if !strings.EqualFold(currency, "NGN") {
		return 0, errors.New("only NGN Paystack fees are supported")
	}
	if baseMinor <= 0 {
		return 0, errors.New("base amount must be positive")
	}
	fee := (baseMinor*15)/1000 + 10000
	if fee > 200000 {
		fee = 200000
	}
	return fee, nil
}

func minorToMajor(minor int64) (json.Number, error) {
	if minor < 0 {
		return "", errors.New("invalid minor amount")
	}
	whole, cents := new(big.Int), new(big.Int)
	whole.QuoRem(big.NewInt(minor), big.NewInt(100), cents)
	return json.Number(fmt.Sprintf("%s.%02d", whole.String(), cents.Int64())), nil
}
func thirtyPercent(amount json.Number) (json.Number, error) {
	r, ok := new(big.Rat).SetString(string(amount))
	if !ok || r.Sign() <= 0 {
		return "", errors.New("invalid project budget")
	}
	// Thirty percent in major units, converted to minor units: budget * 30.
	r.Mul(r, big.NewRat(30, 1))
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	whole, cents := new(big.Int).QuoRem(q, big.NewInt(100), new(big.Int))
	return json.Number(fmt.Sprintf("%s.%02d", whole.String(), cents.Int64())), nil
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
