package web

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"reading-log/internal/book"
	"reading-log/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

// Config configures optional web server middleware.
type Config struct {
	BasicAuthUser string
	BasicAuthPass string
}

// Handler wires HTTP endpoints (HTML UI and JSON API) to a BookRepository.
type Handler struct {
	repo      store.BookRepository
	templates *template.Template
}

// NewHandler constructs a Handler and parses embedded HTML templates.
func NewHandler(repo store.BookRepository) (*Handler, error) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handler{
		repo:      repo,
		templates: tmpl,
	}, nil
}

// Router returns the configured http.Handler including optional Basic Auth.
func (h *Handler) Router(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)

	// HTML UI routes
	mux.HandleFunc("GET /{$}", h.handleIndex)
	mux.HandleFunc("POST /books", h.handleCreateForm)
	mux.HandleFunc("GET /books/{id}", h.handleDetailPage)
	mux.HandleFunc("POST /books/{id}/update", h.handleUpdateForm)

	// JSON API routes
	mux.HandleFunc("GET /api/books", h.handleAPIList)
	mux.HandleFunc("POST /api/books", h.handleAPICreate)
	mux.HandleFunc("GET /api/books/{id}", h.handleAPIGet)
	mux.HandleFunc("PATCH /api/books/{id}", h.handleAPIUpdate)

	if cfg.BasicAuthUser != "" && cfg.BasicAuthPass != "" {
		return basicAuthMiddleware(cfg.BasicAuthUser, cfg.BasicAuthPass, mux)
	}
	return mux
}

func basicAuthMiddleware(user, pass string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		userMatch := ok && subtle.ConstantTimeCompare([]byte(u), []byte(user)) == 1
		passMatch := ok && subtle.ConstantTimeCompare([]byte(p), []byte(pass)) == 1
		if !userMatch || !passMatch {
			w.Header().Set("WWW-Authenticate", `Basic realm="reading-log"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type indexForm struct {
	Title       string
	Author      string
	TotalPages  string
	CurrentPage string
	Status      string
	Note        string
}

type indexViewData struct {
	Books        []book.Book
	StatusFilter string
	Backend      string
	Error        string
	Form         indexForm
}

type detailViewData struct {
	Book  book.Book
	Error string
	Saved bool
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status":  "unhealthy",
			"storage": h.repo.BackendName(),
			"error":   "database unavailable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"storage": h.repo.BackendName(),
	})
}

func (h *Handler) handleIndex(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	books, err := h.repo.List(r.Context(), statusFilter)
	if err != nil {
		var valErr *book.ValidationError
		if errors.As(err, &valErr) {
			h.renderIndex(w, http.StatusBadRequest, indexViewData{
				StatusFilter: "",
				Backend:      h.repo.BackendName(),
				Error:        valErr.Error(),
				Form:         defaultIndexForm(),
			})
			return
		}
		http.Error(w, "failed to load books", http.StatusInternalServerError)
		return
	}

	h.renderIndex(w, http.StatusOK, indexViewData{
		Books:        books,
		StatusFilter: statusFilter,
		Backend:      h.repo.BackendName(),
		Form:         defaultIndexForm(),
	})
}

func defaultIndexForm() indexForm {
	return indexForm{
		TotalPages:  "300",
		CurrentPage: "0",
		Status:      string(book.StatusPlanned),
	}
}

func (h *Handler) handleCreateForm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	form := indexForm{
		Title:       r.FormValue("title"),
		Author:      r.FormValue("author"),
		TotalPages:  r.FormValue("total_pages"),
		CurrentPage: r.FormValue("current_page"),
		Status:      r.FormValue("status"),
		Note:        r.FormValue("note"),
	}

	totalPages, errTotal := parseNonNegativeOrZero(form.TotalPages)
	currentPage, errCurrent := parseNonNegativeOrZero(defaultIfEmpty(form.CurrentPage, "0"))
	if errTotal != nil || errCurrent != nil {
		books, _ := h.repo.List(r.Context(), "")
		h.renderIndex(w, http.StatusBadRequest, indexViewData{
			Books:   books,
			Backend: h.repo.BackendName(),
			Error:   "Количество страниц должно быть целым числом",
			Form:    form,
		})
		return
	}

	created, err := h.repo.Create(r.Context(), book.CreateInput{
		Title:       form.Title,
		Author:      form.Author,
		TotalPages:  totalPages,
		CurrentPage: currentPage,
		Status:      book.Status(form.Status),
		Note:        form.Note,
	})
	if err != nil {
		books, _ := h.repo.List(r.Context(), "")
		status := http.StatusInternalServerError
		var valErr *book.ValidationError
		if errors.As(err, &valErr) {
			status = http.StatusBadRequest
		}
		h.renderIndex(w, status, indexViewData{
			Books:   books,
			Backend: h.repo.BackendName(),
			Error:   err.Error(),
			Form:    form,
		})
		return
	}

	http.Redirect(w, r, "/books/"+strconv.FormatInt(created.ID, 10), http.StatusSeeOther)
}

func (h *Handler) handleDetailPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		http.Error(w, "invalid book id", http.StatusBadRequest)
		return
	}

	b, err := h.repo.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, book.ErrNotFound) {
			http.Error(w, "book not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to load book", http.StatusInternalServerError)
		return
	}

	saved := r.URL.Query().Get("saved") == "1"
	h.renderDetail(w, http.StatusOK, detailViewData{Book: b, Saved: saved})
}

func (h *Handler) handleUpdateForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		http.Error(w, "invalid book id", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	existing, err := h.repo.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, book.ErrNotFound) {
			http.Error(w, "book not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to load book", http.StatusInternalServerError)
		return
	}

	title := r.FormValue("title")
	author := r.FormValue("author")
	note := r.FormValue("note")
	statusVal := book.Status(r.FormValue("status"))

	totalPages, errTotal := strconv.Atoi(strings.TrimSpace(r.FormValue("total_pages")))
	currentPage, errCurrent := strconv.Atoi(strings.TrimSpace(defaultIfEmpty(r.FormValue("current_page"), "0")))
	if errTotal != nil || errCurrent != nil {
		existing.Title = title
		existing.Author = author
		existing.Note = note
		existing.Status = statusVal
		h.renderDetail(w, http.StatusBadRequest, detailViewData{
			Book:  existing,
			Error: "Количество страниц должно быть целым числом",
		})
		return
	}

	_, err = h.repo.Update(r.Context(), id, book.UpdateInput{
		Title:       &title,
		Author:      &author,
		TotalPages:  &totalPages,
		CurrentPage: &currentPage,
		Status:      &statusVal,
		Note:        &note,
	})
	if err != nil {
		existing.Title = title
		existing.Author = author
		existing.TotalPages = totalPages
		existing.CurrentPage = currentPage
		existing.Status = statusVal
		existing.Note = note

		code := http.StatusInternalServerError
		var valErr *book.ValidationError
		if errors.As(err, &valErr) {
			code = http.StatusBadRequest
		}
		h.renderDetail(w, code, detailViewData{
			Book:  existing,
			Error: err.Error(),
		})
		return
	}

	http.Redirect(w, r, "/books/"+strconv.FormatInt(id, 10)+"?saved=1", http.StatusSeeOther)
}

func (h *Handler) handleAPIList(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	books, err := h.repo.List(r.Context(), statusFilter)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, books)
}

func (h *Handler) handleAPICreate(w http.ResponseWriter, r *http.Request) {
	var in book.CreateInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	created, err := h.repo.Create(r.Context(), in)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleAPIGet(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid book id"})
		return
	}

	b, err := h.repo.Get(r.Context(), id)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) handleAPIUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid book id"})
		return
	}

	var in book.UpdateInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	updated, err := h.repo.Update(r.Context(), id, in)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) writeRepoError(w http.ResponseWriter, err error) {
	var valErr *book.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": valErr.Error()})
	case errors.Is(err, book.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "book not found"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func (h *Handler) renderIndex(w http.ResponseWriter, status int, data indexViewData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = h.templates.ExecuteTemplate(w, "index.html", data)
}

func (h *Handler) renderDetail(w http.ResponseWriter, status int, data detailViewData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = h.templates.ExecuteTemplate(w, "detail.html", data)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseIDParam(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parseNonNegativeOrZero(raw string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(raw))
}

func defaultIfEmpty(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}
