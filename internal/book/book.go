package book

import (
	"errors"
	"fmt"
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

// CreateInput holds parameters for creating a new book entry.
type CreateInput struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	TotalPages  int    `json:"total_pages"`
	CurrentPage int    `json:"current_page"`
	Status      Status `json:"status"`
	Note        string `json:"note"`
}

// UpdateInput holds partial or full updates for an existing book entry.
type UpdateInput struct {
	Title       *string `json:"title"`
	Author      *string `json:"author"`
	TotalPages  *int    `json:"total_pages"`
	CurrentPage *int    `json:"current_page"`
	Status      *Status `json:"status"`
	Note        *string `json:"note"`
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

// ValidateCreate normalizes and validates fields for a new book.
func ValidateCreate(in CreateInput) (CreateInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	in.Note = strings.TrimSpace(in.Note)
	if in.Status == "" {
		in.Status = StatusPlanned
	}

	if err := validateFields(in.Title, in.Author, in.TotalPages, in.CurrentPage, in.Status, in.Note); err != nil {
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

	if err := validateFields(updated.Title, updated.Author, updated.TotalPages, updated.CurrentPage, updated.Status, updated.Note); err != nil {
		return Book{}, err
	}
	return updated, nil
}

func validateFields(title, author string, totalPages, currentPage int, status Status, note string) error {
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
	return nil
}
