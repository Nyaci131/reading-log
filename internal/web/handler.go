package web

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"reading-log/internal/book"
	"reading-log/internal/store"
)

//go:embed templates/*.html covers/*.svg
var assetFS embed.FS

// Config configures optional web server middleware.
type Config struct {
	BasicAuthUser string
	BasicAuthPass string
}

// Handler wires HTTP endpoints (HTML UI, static covers, and JSON API) to a BookRepository.
type Handler struct {
	repo      store.BookRepository
	templates *template.Template
	coversFS  http.Handler
}

// NewHandler constructs a Handler and parses embedded HTML templates and cover assets.
func NewHandler(repo store.BookRepository) (*Handler, error) {
	funcMap := template.FuncMap{
		"statusLabel": func(s book.Status) string {
			switch s {
			case book.StatusPlanned:
				return "В планах"
			case book.StatusReading:
				return "Читаю"
			case book.StatusFinished:
				return "Прочитано"
			default:
				return string(s)
			}
		},
		"stars": func(rating int) string {
			if rating <= 0 {
				return ""
			}
			if rating > 5 {
				rating = 5
			}
			return strings.Repeat("★", rating) + strings.Repeat("☆", 5-rating)
		},
	}

	tmpl, err := template.New("").Funcs(funcMap).ParseFS(assetFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	subCovers, err := fs.Sub(assetFS, "covers")
	if err != nil {
		return nil, err
	}

	return &Handler{
		repo:      repo,
		templates: tmpl,
		coversFS:  http.StripPrefix("/covers/", http.FileServer(http.FS(subCovers))),
	}, nil
}

// Router returns the configured http.Handler including optional Basic Auth.
func (h *Handler) Router(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)
	mux.Handle("GET /covers/", h.coversFS)

	// HTML UI routes
	mux.HandleFunc("GET /{$}", h.handleIndex)
	mux.HandleFunc("POST /books", h.handleCreateForm)
	mux.HandleFunc("GET /books/{id}", h.handleDetailPage)
	mux.HandleFunc("POST /books/{id}/update", h.handleUpdateForm)
	mux.HandleFunc("POST /books/{id}/delete", h.handleDeleteForm)
	mux.HandleFunc("POST /books/{id}/progress", h.handleQuickProgress)
	mux.HandleFunc("POST /demo/seed", h.handleDemoSeedForm)

	// JSON API routes
	mux.HandleFunc("GET /api/books", h.handleAPIList)
	mux.HandleFunc("GET /api/books/export", h.handleAPIExport)
	mux.HandleFunc("POST /api/books", h.handleAPICreate)
	mux.HandleFunc("GET /api/books/{id}", h.handleAPIGet)
	mux.HandleFunc("PATCH /api/books/{id}", h.handleAPIUpdate)
	mux.HandleFunc("DELETE /api/books/{id}", h.handleAPIDelete)
	mux.HandleFunc("POST /api/demo/seed", h.handleAPIDemoSeed)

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
	Genre       string
	Rating      string
	CoverURL    string
	Note        string
}

type indexViewData struct {
	Books        []book.Book
	Stats        book.Stats
	StatusFilter string
	SearchQuery  string
	SortBy       string
	Backend      string
	Error        string
	Notice       string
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
	query := book.ListQuery{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Search: strings.TrimSpace(r.URL.Query().Get("q")),
		Sort:   strings.TrimSpace(r.URL.Query().Get("sort")),
	}

	allBooks, err := h.repo.List(r.Context(), book.ListQuery{})
	if err != nil {
		http.Error(w, "failed to load library stats", http.StatusInternalServerError)
		return
	}
	stats := book.ComputeStats(allBooks)

	books, err := h.repo.List(r.Context(), query)
	if err != nil {
		var valErr *book.ValidationError
		if errors.As(err, &valErr) {
			h.renderIndex(w, http.StatusBadRequest, indexViewData{
				Books:   allBooks,
				Stats:   stats,
				Backend: h.repo.BackendName(),
				Error:   valErr.Error(),
				Form:    defaultIndexForm(),
			})
			return
		}
		http.Error(w, "failed to load books", http.StatusInternalServerError)
		return
	}

	h.renderIndex(w, http.StatusOK, indexViewData{
		Books:        books,
		Stats:        stats,
		StatusFilter: query.Status,
		SearchQuery:  query.Search,
		SortBy:       query.Sort,
		Backend:      h.repo.BackendName(),
		Notice:       noticeMessage(r.URL.Query().Get("notice")),
		Form:         defaultIndexForm(),
	})
}

func noticeMessage(code string) string {
	switch code {
	case "deleted":
		return "Книга удалена из журнала."
	case "demo":
		return "Демо-полка загружена! Можно редактировать прогресс, менять обложки или удалять книги."
	case "demo_exists":
		return "Демо-книги уже присутствуют на полке."
	case "progress":
		return "Прогресс чтения обновлён."
	default:
		return ""
	}
}

func defaultIndexForm() indexForm {
	return indexForm{
		TotalPages:  "300",
		CurrentPage: "0",
		Status:      string(book.StatusPlanned),
		Rating:      "0",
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
		Genre:       r.FormValue("genre"),
		Rating:      defaultIfEmpty(r.FormValue("rating"), "0"),
		CoverURL:    r.FormValue("cover_url"),
		Note:        r.FormValue("note"),
	}

	totalPages, errTotal := parseNonNegativeOrZero(form.TotalPages)
	currentPage, errCurrent := parseNonNegativeOrZero(defaultIfEmpty(form.CurrentPage, "0"))
	rating, errRating := parseNonNegativeOrZero(form.Rating)
	if errTotal != nil || errCurrent != nil || errRating != nil {
		allBooks, _ := h.repo.List(r.Context(), book.ListQuery{})
		h.renderIndex(w, http.StatusBadRequest, indexViewData{
			Books:   allBooks,
			Stats:   book.ComputeStats(allBooks),
			Backend: h.repo.BackendName(),
			Error:   "Страницы и оценка должны быть целыми числами",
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
		Genre:       form.Genre,
		Rating:      rating,
		CoverURL:    form.CoverURL,
		Note:        form.Note,
	})
	if err != nil {
		allBooks, _ := h.repo.List(r.Context(), book.ListQuery{})
		status := http.StatusInternalServerError
		var valErr *book.ValidationError
		if errors.As(err, &valErr) {
			status = http.StatusBadRequest
		}
		h.renderIndex(w, status, indexViewData{
			Books:   allBooks,
			Stats:   book.ComputeStats(allBooks),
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
	coverURL := r.FormValue("cover_url")
	genre := r.FormValue("genre")
	statusVal := book.Status(r.FormValue("status"))

	totalPages, errTotal := strconv.Atoi(strings.TrimSpace(r.FormValue("total_pages")))
	currentPage, errCurrent := strconv.Atoi(strings.TrimSpace(defaultIfEmpty(r.FormValue("current_page"), "0")))
	rating, errRating := strconv.Atoi(strings.TrimSpace(defaultIfEmpty(r.FormValue("rating"), "0")))
	if errTotal != nil || errCurrent != nil || errRating != nil {
		existing.Title = title
		existing.Author = author
		existing.Note = note
		existing.CoverURL = coverURL
		existing.Genre = genre
		existing.Status = statusVal
		h.renderDetail(w, http.StatusBadRequest, detailViewData{
			Book:  existing,
			Error: "Страницы и оценка должны быть целыми числами",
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
		CoverURL:    &coverURL,
		Rating:      &rating,
		Genre:       &genre,
	})
	if err != nil {
		existing.Title = title
		existing.Author = author
		existing.TotalPages = totalPages
		existing.CurrentPage = currentPage
		existing.Status = statusVal
		existing.Note = note
		existing.CoverURL = coverURL
		existing.Rating = rating
		existing.Genre = genre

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

func (h *Handler) handleDeleteForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		http.Error(w, "invalid book id", http.StatusBadRequest)
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		if errors.Is(err, book.ErrNotFound) {
			http.Error(w, "book not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to delete book", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice=deleted", http.StatusSeeOther)
}

func (h *Handler) handleQuickProgress(w http.ResponseWriter, r *http.Request) {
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

	newPage := existing.CurrentPage
	newStatus := existing.Status

	switch r.FormValue("action") {
	case "finish":
		newPage = existing.TotalPages
		newStatus = book.StatusFinished
	default:
		delta, err := strconv.Atoi(strings.TrimSpace(defaultIfEmpty(r.FormValue("delta"), "10")))
		if err != nil || delta <= 0 {
			http.Error(w, "invalid progress delta", http.StatusBadRequest)
			return
		}
		newPage += delta
		if newPage >= existing.TotalPages {
			newPage = existing.TotalPages
			newStatus = book.StatusFinished
		} else if newStatus == book.StatusPlanned {
			newStatus = book.StatusReading
		}
	}

	if _, err := h.repo.Update(r.Context(), id, book.UpdateInput{
		CurrentPage: &newPage,
		Status:      &newStatus,
	}); err != nil {
		http.Error(w, "failed to update progress", http.StatusInternalServerError)
		return
	}

	redirectTarget := "/?notice=progress"
	if back := r.FormValue("return_to"); strings.HasPrefix(back, "/") && !strings.HasPrefix(back, "//") {
		if parsed, err := url.Parse(back); err == nil && parsed.Host == "" {
			q := parsed.Query()
			q.Set("notice", "progress")
			parsed.RawQuery = q.Encode()
			redirectTarget = parsed.String()
		}
	}
	http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
}

func (h *Handler) handleDemoSeedForm(w http.ResponseWriter, r *http.Request) {
	added, err := store.SeedDemo(r.Context(), h.repo)
	if err != nil {
		http.Error(w, "failed to seed demo books", http.StatusInternalServerError)
		return
	}
	if len(added) == 0 {
		http.Redirect(w, r, "/?notice=demo_exists", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/?notice=demo", http.StatusSeeOther)
}

func (h *Handler) handleAPIList(w http.ResponseWriter, r *http.Request) {
	query := book.ListQuery{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Search: strings.TrimSpace(r.URL.Query().Get("q")),
		Sort:   strings.TrimSpace(r.URL.Query().Get("sort")),
	}
	books, err := h.repo.List(r.Context(), query)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, books)
}

func (h *Handler) handleAPIExport(w http.ResponseWriter, r *http.Request) {
	books, err := h.repo.List(r.Context(), book.ListQuery{})
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="reading-log-export.json"`)
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(books)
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

func (h *Handler) handleAPIDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid book id"})
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		h.writeRepoError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleAPIDemoSeed(w http.ResponseWriter, r *http.Request) {
	added, err := store.SeedDemo(r.Context(), h.repo)
	if err != nil {
		h.writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"added": len(added),
		"books": added,
	})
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
