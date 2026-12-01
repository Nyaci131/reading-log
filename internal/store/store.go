package store

import (
	"context"

	"reading-log/internal/book"
)

// BookRepository defines persistence operations for reading log entries.
type BookRepository interface {
	List(ctx context.Context, query book.ListQuery) ([]book.Book, error)
	Get(ctx context.Context, id int64) (book.Book, error)
	Create(ctx context.Context, in book.CreateInput) (book.Book, error)
	Update(ctx context.Context, id int64, in book.UpdateInput) (book.Book, error)
	Delete(ctx context.Context, id int64) error
	Ping(ctx context.Context) error
	BackendName() string
}
