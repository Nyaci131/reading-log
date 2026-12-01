package store

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"reading-log/internal/book"
)

// MemoryStore is a thread-safe in-memory BookRepository used for local MVP runs and unit tests.
type MemoryStore struct {
	mu     sync.RWMutex
	nextID int64
	items  map[int64]book.Book
}

// NewMemoryStore creates an initialized MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nextID: 1,
		items:  make(map[int64]book.Book),
	}
}

func (m *MemoryStore) BackendName() string {
	return "memory"
}

func (m *MemoryStore) Ping(ctx context.Context) error {
	return nil
}

func (m *MemoryStore) List(ctx context.Context, query book.ListQuery) ([]book.Book, error) {
	statusFilter := strings.TrimSpace(query.Status)
	if statusFilter != "" && !book.IsValidStatus(book.Status(statusFilter)) {
		return nil, &book.ValidationError{Field: "status", Message: "status filter must be planned, reading, or finished"}
	}
	if !book.IsValidSort(query.Sort) {
		return nil, &book.ValidationError{Field: "sort", Message: "sort must be updated, progress, rating, or title"}
	}

	needle := strings.ToLower(strings.TrimSpace(query.Search))

	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]book.Book, 0, len(m.items))
	for _, b := range m.items {
		if statusFilter != "" && string(b.Status) != statusFilter {
			continue
		}
		if needle != "" && !matchesSearch(b, needle) {
			continue
		}
		out = append(out, b)
	}

	sort.Slice(out, func(i, j int) bool {
		switch query.Sort {
		case "progress":
			pi, pj := out[i].ProgressPercent(), out[j].ProgressPercent()
			if pi != pj {
				return pi > pj
			}
		case "rating":
			if out[i].Rating != out[j].Rating {
				return out[i].Rating > out[j].Rating
			}
		case "title":
			ti, tj := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title)
			if ti != tj {
				return ti < tj
			}
		}
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func matchesSearch(b book.Book, needle string) bool {
	return strings.Contains(strings.ToLower(b.Title), needle) ||
		strings.Contains(strings.ToLower(b.Author), needle) ||
		strings.Contains(strings.ToLower(b.Genre), needle) ||
		strings.Contains(strings.ToLower(b.Note), needle)
}

func (m *MemoryStore) Get(ctx context.Context, id int64) (book.Book, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	b, ok := m.items[id]
	if !ok {
		return book.Book{}, book.ErrNotFound
	}
	return b, nil
}

func (m *MemoryStore) Create(ctx context.Context, in book.CreateInput) (book.Book, error) {
	valid, err := book.ValidateCreate(in)
	if err != nil {
		return book.Book{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	b := book.Book{
		ID:          m.nextID,
		Title:       valid.Title,
		Author:      valid.Author,
		TotalPages:  valid.TotalPages,
		CurrentPage: valid.CurrentPage,
		Status:      valid.Status,
		Note:        valid.Note,
		CoverURL:    valid.CoverURL,
		Rating:      valid.Rating,
		Genre:       valid.Genre,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.items[b.ID] = b
	m.nextID++
	return b, nil
}

func (m *MemoryStore) Update(ctx context.Context, id int64, in book.UpdateInput) (book.Book, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.items[id]
	if !ok {
		return book.Book{}, book.ErrNotFound
	}

	updated, err := book.ApplyUpdate(existing, in)
	if err != nil {
		return book.Book{}, err
	}
	updated.UpdatedAt = time.Now().UTC()
	m.items[id] = updated
	return updated, nil
}

func (m *MemoryStore) Delete(ctx context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.items[id]; !ok {
		return book.ErrNotFound
	}
	delete(m.items, id)
	return nil
}
