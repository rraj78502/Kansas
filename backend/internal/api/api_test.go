package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

type fakeStore struct {
	enquiries []store.Enquiry
	subs      map[string]bool
}

func (f *fakeStore) CreateEnquiry(_ context.Context, e *store.Enquiry) error {
	e.ID = int64(len(f.enquiries) + 1)
	e.CreatedAt = time.Now()
	f.enquiries = append(f.enquiries, *e)
	return nil
}
func (f *fakeStore) ListEnquiries(context.Context, int) ([]store.Enquiry, error) { return f.enquiries, nil }
func (f *fakeStore) Subscribe(_ context.Context, email string) (bool, error) {
	if f.subs == nil {
		f.subs = map[string]bool{}
	}
	if f.subs[email] {
		return false, nil
	}
	f.subs[email] = true
	return true, nil
}
func (f *fakeStore) ListSubscribers(context.Context, int) ([]store.Subscriber, error) { return nil, nil }
func (f *fakeStore) Ping(context.Context) error                                      { return nil }

func newTestServer(cfg Config) (*fakeStore, http.Handler) {
	fs := &fakeStore{}
	return fs, New(fs, cfg, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func do(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const validEnquiry = `{"name":"Samjhana Niroula","email":" Student@Example.com ","phone":"+977 9800000000","country":"Australia","source":"contact"}`

func TestCreateEnquiry(t *testing.T) {
	fs, h := newTestServer(Config{})
	rec := do(h, "POST", "/api/enquiries", validEnquiry)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if len(fs.enquiries) != 1 {
		t.Fatalf("stored %d enquiries, want 1", len(fs.enquiries))
	}
	if got := fs.enquiries[0].Email; got != "student@example.com" {
		t.Errorf("email = %q, want trimmed and lower-cased", got)
	}
}

func TestCreateEnquiryValidation(t *testing.T) {
	_, h := newTestServer(Config{})
	rec := do(h, "POST", "/api/enquiries", `{"name":"A","email":"nope","phone":"12","source":"contact"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Fields map[string]string `json:"fields"`
	}
	json.NewDecoder(rec.Body).Decode(&body) //nolint:errcheck
	for _, f := range []string{"name", "email", "phone"} {
		if body.Fields[f] == "" {
			t.Errorf("expected an error for %q, got %v", f, body.Fields)
		}
	}
}

func TestCreateEnquiryRejectsUnknownSourceAndFields(t *testing.T) {
	_, h := newTestServer(Config{})
	if rec := do(h, "POST", "/api/enquiries", strings.Replace(validEnquiry, `"contact"`, `"admin"`, 1)); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown source: status = %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/enquiries", `{"name":"Ram","extra":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: status = %d", rec.Code)
	}
}

func TestHoneypotIsSilentlyDropped(t *testing.T) {
	fs, h := newTestServer(Config{})
	body := strings.Replace(validEnquiry, `}`, `,"website":"spam.example"}`, 1)
	if rec := do(h, "POST", "/api/enquiries", body); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(fs.enquiries) != 0 {
		t.Fatal("honeypot submission was stored")
	}
}

func TestNewsletter(t *testing.T) {
	_, h := newTestServer(Config{})
	if rec := do(h, "POST", "/api/newsletter", `{"email":"a@b.co"}`); rec.Code != http.StatusCreated {
		t.Errorf("first subscribe: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/newsletter", `{"email":"A@B.co"}`); rec.Code != http.StatusOK {
		t.Errorf("repeat subscribe: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/newsletter", `{"email":"bad"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid email: %d", rec.Code)
	}
}

func TestRateLimit(t *testing.T) {
	_, h := newTestServer(Config{RateLimit: 2, RateWindow: time.Minute})
	for i, want := range []int{http.StatusCreated, http.StatusOK, http.StatusTooManyRequests} {
		if rec := do(h, "POST", "/api/newsletter", `{"email":"a@b.co"}`); rec.Code != want {
			t.Errorf("request %d: status = %d, want %d", i+1, rec.Code, want)
		}
	}
}

func TestAdminAuth(t *testing.T) {
	_, h := newTestServer(Config{})
	if rec := do(h, "GET", "/api/admin/enquiries", ""); rec.Code != http.StatusNotFound {
		t.Errorf("admin without token configured: %d, want 404", rec.Code)
	}
	_, h = newTestServer(Config{AdminToken: "secret"})
	if rec := do(h, "GET", "/api/admin/enquiries", "", "Authorization", "Bearer wrong"); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/admin/enquiries", "", "Authorization", "Bearer secret"); rec.Code != http.StatusOK {
		t.Errorf("right token: %d", rec.Code)
	}
}
