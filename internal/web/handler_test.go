package web_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"reading-log/internal/book"
	"reading-log/internal/store"
	"reading-log/internal/web"
)

func newTestRouter(t *testing.T, cfg web.Config) http.Handler {
	t.Helper()
	repo := store.NewMemoryStore()
	h, err := web.NewHandler(repo)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return h.Router(cfg)
}

func TestAPIScenarios_CreateListGetUpdate(t *testing.T) {
	router := newTestRouter(t, web.Config{})

	// 1. Create a book via API
	createBody := `{"title":"Designing Data-Intensive Applications","author":"Martin Kleppmann","total_pages":616,"current_page":45,"status":"reading","note":"Chapter 2"}`
	req := httptest.NewRequest(http.MethodPost, "/api/books", strings.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created book.Book
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	if created.ID != 1 || created.Title != "Designing Data-Intensive Applications" {
		t.Fatalf("unexpected created book: %+v", created)
	}

	// 2. List with matching and non-matching status filter
	reqList := httptest.NewRequest(http.MethodGet, "/api/books?status=reading", nil)
	recList := httptest.NewRecorder()
	router.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recList.Code)
	}
	var listed []book.Book
	if err := json.Unmarshal(recList.Body.Bytes(), &listed); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("expected 1 book in reading filter, got %+v", listed)
	}

	// 3. Get by ID
	reqGet := httptest.NewRequest(http.MethodGet, "/api/books/1", nil)
	recGet := httptest.NewRecorder()
	router.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on get, got %d", recGet.Code)
	}

	// 4. Update progress and status via PATCH
	patchBody := `{"current_page":616,"status":"finished","note":"Completed!"}`
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/books/1", strings.NewReader(patchBody))
	reqPatch.Header.Set("Content-Type", "application/json")
	recPatch := httptest.NewRecorder()
	router.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("expected 200 on patch, got %d: %s", recPatch.Code, recPatch.Body.String())
	}

	var updated book.Book
	if err := json.Unmarshal(recPatch.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal patch: %v", err)
	}
	if updated.CurrentPage != 616 || updated.Status != book.StatusFinished || updated.Note != "Completed!" {
		t.Fatalf("unexpected updated state: %+v", updated)
	}
}

func TestAPIValidationAndNotFoundErrors(t *testing.T) {
	router := newTestRouter(t, web.Config{})

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{
			name:   "empty title",
			method: http.MethodPost,
			path:   "/api/books",
			body:   `{"title":"","author":"Author","total_pages":100}`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "current_page greater than total_pages",
			method: http.MethodPost,
			path:   "/api/books",
			body:   `{"title":"Book","author":"Author","total_pages":100,"current_page":150}`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "unknown json field",
			method: http.MethodPost,
			path:   "/api/books",
			body:   `{"title":"Book","author":"Author","total_pages":100,"extra":"nope"}`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "invalid status filter",
			method: http.MethodGet,
			path:   "/api/books?status=unknown",
			want:   http.StatusBadRequest,
		},
		{
			name:   "invalid book id",
			method: http.MethodGet,
			path:   "/api/books/abc",
			want:   http.StatusBadRequest,
		},
		{
			name:   "missing book id",
			method: http.MethodGet,
			path:   "/api/books/999",
			want:   http.StatusNotFound,
		},
		{
			name:   "patch missing book",
			method: http.MethodPatch,
			path:   "/api/books/999",
			body:   `{"current_page":10}`,
			want:   http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got status %d, want %d; body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestUIFlows_CreateViewUpdateAndValidation(t *testing.T) {
	router := newTestRouter(t, web.Config{})

	// Invalid form submission returns 400 with error message
	badForm := url.Values{
		"title":        {"Test Book"},
		"author":       {"Author"},
		"total_pages":  {"50"},
		"current_page": {"90"},
		"status":       {"reading"},
	}
	reqBad := httptest.NewRequest(http.MethodPost, "/books", strings.NewReader(badForm.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBad := httptest.NewRecorder()
	router.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid form, got %d", recBad.Code)
	}
	if !strings.Contains(recBad.Body.String(), "current_page cannot exceed total_pages") {
		t.Fatalf("expected validation error message in HTML response")
	}

	// Valid form creation redirects to /books/1
	goodForm := url.Values{
		"title":        {"Clean Architecture"},
		"author":       {"Robert Martin"},
		"total_pages":  {"432"},
		"current_page": {"10"},
		"status":       {"reading"},
		"note":         {"Intro"},
	}
	reqCreate := httptest.NewRequest(http.MethodPost, "/books", strings.NewReader(goodForm.Encode()))
	reqCreate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCreate := httptest.NewRecorder()
	router.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusSeeOther || recCreate.Header().Get("Location") != "/books/1" {
		t.Fatalf("expected redirect to /books/1, got %d %q", recCreate.Code, recCreate.Header().Get("Location"))
	}

	// Detail page renders the book
	reqDetail := httptest.NewRequest(http.MethodGet, "/books/1", nil)
	recDetail := httptest.NewRecorder()
	router.ServeHTTP(recDetail, reqDetail)
	if recDetail.Code != http.StatusOK || !strings.Contains(recDetail.Body.String(), "Clean Architecture") {
		t.Fatalf("expected detail page to render book, got %d", recDetail.Code)
	}

	// Index page renders the book and supports status filtering
	reqIndex := httptest.NewRequest(http.MethodGet, "/?status=reading", nil)
	recIndex := httptest.NewRecorder()
	router.ServeHTTP(recIndex, reqIndex)
	if recIndex.Code != http.StatusOK || !strings.Contains(recIndex.Body.String(), "Clean Architecture") {
		t.Fatalf("expected index page with status=reading to render book, got %d", recIndex.Code)
	}

	// Update form modifies book
	updateForm := url.Values{
		"title":        {"Clean Architecture"},
		"author":       {"Robert Martin"},
		"total_pages":  {"432"},
		"current_page": {"120"},
		"status":       {"reading"},
		"note":         {"Part 3"},
	}
	reqUpd := httptest.NewRequest(http.MethodPost, "/books/1/update", strings.NewReader(updateForm.Encode()))
	reqUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recUpd := httptest.NewRecorder()
	router.ServeHTTP(recUpd, reqUpd)
	if recUpd.Code != http.StatusSeeOther || recUpd.Header().Get("Location") != "/books/1?saved=1" {
		t.Fatalf("expected redirect to /books/1?saved=1, got %d %q", recUpd.Code, recUpd.Header().Get("Location"))
	}
}

func TestBasicAuthProtection(t *testing.T) {
	router := newTestRouter(t, web.Config{
		BasicAuthUser: "student",
		BasicAuthPass: "demo-pass",
	})

	// /healthz stays accessible for hosting health checks
	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200 without auth, got %d", recHealth.Code)
	}

	// Unauthenticated /api/books is rejected
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/books", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", recUnauth.Code)
	}

	// Valid Basic Auth succeeds
	reqAuth := httptest.NewRequest(http.MethodGet, "/api/books", nil)
	reqAuth.SetBasicAuth("student", "demo-pass")
	recAuth := httptest.NewRecorder()
	router.ServeHTTP(recAuth, reqAuth)
	if recAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid credentials, got %d", recAuth.Code)
	}
}
