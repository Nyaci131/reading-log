package book

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Status represents the reading state of a book.
type Status string

const (
	StatusPlanned  Status = "planned"
	StatusReading  Status = "reading"
	StatusFinished Status = "finished"
)

var (
	// ErrNotFound is returned when a requested book does not exist.
	ErrNotFound = errors.New("book not found")
)

// ValidationError describes invalid user input.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// Book represents a reading log entry.
type Book struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Author      string    `json:"author"`
	TotalPages  int       `json:"total_pages"`
	CurrentPage int       `json:"current_page"`
	Status      Status    `json:"status"`
	Note        string    `json:"note"`
	CoverURL    string    `json:"cover_url"`
	Rating      int       `json:"rating"`
	Genre       string    `json:"genre"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ProgressPercent returns completion percentage in [0, 100].
func (b Book) ProgressPercent() int {
	if b.TotalPages <= 0 {
		return 0
	}
	pct := (b.CurrentPage * 100) / b.TotalPages
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// Initials returns up to two uppercase runes for generated fallback covers.
func (b Book) Initials() string {
	words := strings.Fields(b.Title)
	if len(words) == 0 {
		return "BK"
	}
	var out []rune
	for _, w := range words {
		for _, r := range w {
			out = append(out, r)
			break
		}
		if len(out) == 2 {
			break
		}
	}
	return strings.ToUpper(string(out))
}

// AccentIndex returns a deterministic palette index [0..5] for fallback covers.
func (b Book) AccentIndex() int64 {
	if b.ID > 0 {
		return b.ID % 6
	}
	return int64(len(b.Title)) % 6
}

// CreateInput holds parameters for creating a new book entry.
type CreateInput struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	TotalPages  int    `json:"total_pages"`
	CurrentPage int    `json:"current_page"`
	Status      Status `json:"status"`
	Note        string `json:"note"`
	CoverURL    string `json:"cover_url"`
	Rating      int    `json:"rating"`
	Genre       string `json:"genre"`
}

// UpdateInput holds partial or full updates for an existing book entry.
type UpdateInput struct {
	Title       *string `json:"title"`
	Author      *string `json:"author"`
	TotalPages  *int    `json:"total_pages"`
	CurrentPage *int    `json:"current_page"`
	Status      *Status `json:"status"`
	Note        *string `json:"note"`
	CoverURL    *string `json:"cover_url"`
	Rating      *int    `json:"rating"`
	Genre       *string `json:"genre"`
}

// ListQuery defines optional filtering, search, and sorting for listing books.
type ListQuery struct {
	Status string
	Search string
	Sort   string
}

// Stats aggregates reading metrics across books.
type Stats struct {
	TotalBooks     int
	PlannedBooks   int
	ReadingBooks   int
	FinishedBooks  int
	PagesRead      int
	AverageRating  string
	RatedBooks     int
}

// ComputeStats calculates summary reading metrics for a slice of books.
func ComputeStats(books []Book) Stats {
	var s Stats
	s.TotalBooks = len(books)
	ratingSum := 0
	for _, b := range books {
		switch b.Status {
		case StatusPlanned:
			s.PlannedBooks++
		case StatusReading:
			s.ReadingBooks++
		case StatusFinished:
			s.FinishedBooks++
		}
		s.PagesRead += b.CurrentPage
		if b.Rating > 0 {
			ratingSum += b.Rating
			s.RatedBooks++
		}
	}
	if s.RatedBooks > 0 {
		s.AverageRating = fmt.Sprintf("%.1f", float64(ratingSum)/float64(s.RatedBooks))
	} else {
		s.AverageRating = "—"
	}
	return s
}

// IsValidStatus checks whether s is one of the supported reading statuses.
func IsValidStatus(s Status) bool {
	switch s {
	case StatusPlanned, StatusReading, StatusFinished:
		return true
	default:
		return false
	}
}

// IsValidSort checks whether sort key is empty or supported.
func IsValidSort(sortKey string) bool {
	switch sortKey {
	case "", "updated", "progress", "rating", "title":
		return true
	default:
		return false
	}
}

// ValidateCreate normalizes and validates fields for a new book.
func ValidateCreate(in CreateInput) (CreateInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	in.Note = strings.TrimSpace(in.Note)
	in.CoverURL = strings.TrimSpace(in.CoverURL)
	in.Genre = strings.TrimSpace(in.Genre)
	if in.Status == "" {
		in.Status = StatusPlanned
	}

	if err := validateFields(in.Title, in.Author, in.TotalPages, in.CurrentPage, in.Status, in.Note, in.CoverURL, in.Rating, in.Genre); err != nil {
		return CreateInput{}, err
	}
	return in, nil
}

// ApplyUpdate merges non-nil UpdateInput fields onto existing and validates the result.
func ApplyUpdate(existing Book, in UpdateInput) (Book, error) {
	updated := existing
	if in.Title != nil {
		updated.Title = strings.TrimSpace(*in.Title)
	}
	if in.Author != nil {
		updated.Author = strings.TrimSpace(*in.Author)
	}
	if in.TotalPages != nil {
		updated.TotalPages = *in.TotalPages
	}
	if in.CurrentPage != nil {
		updated.CurrentPage = *in.CurrentPage
	}
	if in.Status != nil {
		updated.Status = *in.Status
	}
	if in.Note != nil {
		updated.Note = strings.TrimSpace(*in.Note)
	}
	if in.CoverURL != nil {
		updated.CoverURL = strings.TrimSpace(*in.CoverURL)
	}
	if in.Rating != nil {
		updated.Rating = *in.Rating
	}
	if in.Genre != nil {
		updated.Genre = strings.TrimSpace(*in.Genre)
	}

	if err := validateFields(updated.Title, updated.Author, updated.TotalPages, updated.CurrentPage, updated.Status, updated.Note, updated.CoverURL, updated.Rating, updated.Genre); err != nil {
		return Book{}, err
	}
	return updated, nil
}

func validateFields(title, author string, totalPages, currentPage int, status Status, note, coverURL string, rating int, genre string) error {
	if title == "" {
		return &ValidationError{Field: "title", Message: "title is required"}
	}
	if len([]rune(title)) > 200 {
		return &ValidationError{Field: "title", Message: "title must be at most 200 characters"}
	}
	if author == "" {
		return &ValidationError{Field: "author", Message: "author is required"}
	}
	if len([]rune(author)) > 120 {
		return &ValidationError{Field: "author", Message: "author must be at most 120 characters"}
	}
	if totalPages <= 0 || totalPages > 50000 {
		return &ValidationError{Field: "total_pages", Message: "total_pages must be between 1 and 50000"}
	}
	if currentPage < 0 {
		return &ValidationError{Field: "current_page", Message: "current_page cannot be negative"}
	}
	if currentPage > totalPages {
		return &ValidationError{Field: "current_page", Message: "current_page cannot exceed total_pages"}
	}
	if !IsValidStatus(status) {
		return &ValidationError{Field: "status", Message: "status must be planned, reading, or finished"}
	}
	if len([]rune(note)) > 2000 {
		return &ValidationError{Field: "note", Message: "note must be at most 2000 characters"}
	}
	if err := validateCoverURL(coverURL); err != nil {
		return err
	}
	if rating < 0 || rating > 5 {
		return &ValidationError{Field: "rating", Message: "rating must be between 0 and 5"}
	}
	if len([]rune(genre)) > 60 {
		return &ValidationError{Field: "genre", Message: "genre must be at most 60 characters"}
	}
	return nil
}

func validateCoverURL(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > 500 {
		return &ValidationError{Field: "cover_url", Message: "cover_url must be at most 500 characters"}
	}
	if strings.HasPrefix(raw, "/covers/") && !strings.Contains(raw, "..") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return &ValidationError{Field: "cover_url", Message: "cover_url must be a valid http(s) URL or /covers/ asset path"}
	}
	return nil
}
