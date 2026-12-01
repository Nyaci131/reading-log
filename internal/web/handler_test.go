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

func TestAPIScenarios_CreateListGetUpdateDelete(t *testing.T) {
	router := newTestRouter(t, web.Config{})

	// 1. Create a book via API with cover, rating, genre
	createBody := `{"title":"Designing Data-Intensive Applications","author":"Martin Kleppmann","total_pages":616,"current_page":45,"status":"reading","note":"Chapter 2","cover_url":"/covers/architecture.svg","rating":5,"genre":"Архитектура"}`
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
	if created.ID != 1 || created.CoverURL != "/covers/architecture.svg" || created.Rating != 5 || created.Genre != "Архитектура" {
		t.Fatalf("unexpected created book: %+v", created)
	}

	// 2. List with status + search query + sort
	reqList := httptest.NewRequest(http.MethodGet, "/api/books?status=reading&q=Kleppmann&sort=rating", nil)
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
		t.Fatalf("expected 1 book in filtered list, got %+v", listed)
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

	// 5. Export JSON
	reqExp := httptest.NewRequest(http.MethodGet, "/api/books/export", nil)
	recExp := httptest.NewRecorder()
	router.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusOK || !strings.Contains(recExp.Header().Get("Content-Disposition"), "reading-log-export.json") {
		t.Fatalf("unexpected export response: %d %q", recExp.Code, recExp.Header().Get("Content-Disposition"))
	}

	// 6. Delete via API
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/books/1", nil)
	recDel := httptest.NewRecorder()
	router.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on delete, got %d", recDel.Code)
	}

	reqGetDeleted := httptest.NewRequest(http.MethodGet, "/api/books/1", nil)
	recGetDeleted := httptest.NewRecorder()
	router.ServeHTTP(recGetDeleted, reqGetDeleted)
	if recGetDeleted.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", recGetDeleted.Code)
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
			name:   "invalid cover_url scheme",
			method: http.MethodPost,
			path:   "/api/books",
			body:   `{"title":"Book","author":"Author","total_pages":100,"cover_url":"javascript:alert(1)"}`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "invalid rating",
			method: http.MethodPost,
			path:   "/api/books",
			body:   `{"title":"Book","author":"Author","total_pages":100,"rating":9}`,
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
			name:   "invalid sort key",
			method: http.MethodGet,
			path:   "/api/books?sort=random",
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
		{
			name:   "delete missing book",
			method: http.MethodDelete,
			path:   "/api/books/999",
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

func TestUIFlows_CreateProgressUpdateDeleteAndDemo(t *testing.T) {
	router := newTestRouter(t, web.Config{})

	// Built-in SVG cover asset is served
	reqCover := httptest.NewRequest(http.MethodGet, "/covers/architecture.svg", nil)
	recCover := httptest.NewRecorder()
	router.ServeHTTP(recCover, reqCover)
	if recCover.Code != http.StatusOK || !strings.Contains(recCover.Body.String(), "<svg") {
		t.Fatalf("expected SVG cover asset, got %d", recCover.Code)
	}

	// Demo seed endpoint seeds 5 books and redirects
	reqDemo := httptest.NewRequest(http.MethodPost, "/demo/seed", nil)
	recDemo := httptest.NewRecorder()
	router.ServeHTTP(recDemo, reqDemo)
	if recDemo.Code != http.StatusSeeOther || recDemo.Header().Get("Location") != "/?notice=demo" {
		t.Fatalf("expected redirect to /?notice=demo, got %d %q", recDemo.Code, recDemo.Header().Get("Location"))
	}

	// Second demo seed is idempotent
	reqDemo2 := httptest.NewRequest(http.MethodPost, "/demo/seed", nil)
	recDemo2 := httptest.NewRecorder()
	router.ServeHTTP(recDemo2, reqDemo2)
	if recDemo2.Code != http.StatusSeeOther || recDemo2.Header().Get("Location") != "/?notice=demo_exists" {
		t.Fatalf("expected redirect to /?notice=demo_exists, got %d %q", recDemo2.Code, recDemo2.Header().Get("Location"))
	}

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
	if recBad.Code != http.StatusBadRequest || !strings.Contains(recBad.Body.String(), "current_page cannot exceed total_pages") {
		t.Fatalf("expected 400 with validation error, got %d", recBad.Code)
	}

	// Valid form creation redirects to /books/6 (after 5 demo books)
	goodForm := url.Values{
		"title":        {"Clean Architecture"},
		"author":       {"Robert Martin"},
		"total_pages":  {"432"},
		"current_page": {"10"},
		"status":       {"reading"},
		"genre":        {"Архитектура"},
		"rating":       {"5"},
		"cover_url":    {"/covers/craft.svg"},
		"note":         {"Intro"},
	}
	reqCreate := httptest.NewRequest(http.MethodPost, "/books", strings.NewReader(goodForm.Encode()))
	reqCreate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCreate := httptest.NewRecorder()
	router.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusSeeOther || recCreate.Header().Get("Location") != "/books/6" {
		t.Fatalf("expected redirect to /books/6, got %d %q", recCreate.Code, recCreate.Header().Get("Location"))
	}

	// Quick +10 pages action updates page count
	progForm := url.Values{"delta": {"10"}}
	reqProg := httptest.NewRequest(http.MethodPost, "/books/6/progress", strings.NewReader(progForm.Encode()))
	reqProg.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recProg := httptest.NewRecorder()
	router.ServeHTTP(recProg, reqProg)
	if recProg.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on quick progress, got %d", recProg.Code)
	}

	// Detail page renders the book with updated progress (20 / 432)
	reqDetail := httptest.NewRequest(http.MethodGet, "/books/6", nil)
	recDetail := httptest.NewRecorder()
	router.ServeHTTP(recDetail, reqDetail)
	if recDetail.Code != http.StatusOK || !strings.Contains(recDetail.Body.String(), "20 / 432") {
		t.Fatalf("expected detail page to render updated progress, got %d", recDetail.Code)
	}

	// Delete form removes the book and redirects
	reqDel := httptest.NewRequest(http.MethodPost, "/books/6/delete", nil)
	recDel := httptest.NewRecorder()
	router.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusSeeOther || recDel.Header().Get("Location") != "/?notice=deleted" {
		t.Fatalf("expected redirect to /?notice=deleted, got %d %q", recDel.Code, recDel.Header().Get("Location"))
	}

	// Index page renders filtered demo books
	reqIndex := httptest.NewRequest(http.MethodGet, "/?status=reading&q=Kleppmann", nil)
	recIndex := httptest.NewRecorder()
	router.ServeHTTP(recIndex, reqIndex)
	if recIndex.Code != http.StatusOK || !strings.Contains(recIndex.Body.String(), "Designing Data-Intensive Applications") {
		t.Fatalf("expected index page to render filtered demo book, got %d", recIndex.Code)
	}
}

func TestBasicAuthProtection(t *testing.T) {
	router := newTestRouter(t, web.Config{
		BasicAuthUser: "student",
		BasicAuthPass: "demo-pass",
	})

	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200 without auth, got %d", recHealth.Code)
	}

	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/books", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", recUnauth.Code)
	}

	reqAuth := httptest.NewRequest(http.MethodGet, "/api/books", nil)
	reqAuth.SetBasicAuth("student", "demo-pass")
	recAuth := httptest.NewRecorder()
	router.ServeHTTP(recAuth, reqAuth)
	if recAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid credentials, got %d", recAuth.Code)
	}
}
