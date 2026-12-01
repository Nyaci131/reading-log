package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"reading-log/internal/book"
	"reading-log/migrations"
)

// PostgresStore implements BookRepository backed by PostgreSQL.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore connects to PostgreSQL, verifies connectivity, and configures pooling.
func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &PostgresStore{db: db}, nil
}

// Close closes the underlying database pool.
func (p *PostgresStore) Close() error {
	return p.db.Close()
}

func (p *PostgresStore) BackendName() string {
	return "postgres"
}

func (p *PostgresStore) Ping(ctx context.Context) error {
	return p.db.PingContext(ctx)
}

// Migrate applies embedded SQL migrations once in lexical order.
func (p *PostgresStore) Migrate(ctx context.Context) error {
	const createMigrationsTable = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`
	if _, err := p.db.ExecContext(ctx, createMigrationsTable); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		var exists bool
		err := p.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists {
			continue
		}

		rawSQL, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := p.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}

		if _, err := tx.ExecContext(ctx, string(rawSQL)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("exec migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}

func (p *PostgresStore) List(ctx context.Context, statusFilter string) ([]book.Book, error) {
	if statusFilter != "" && !book.IsValidStatus(book.Status(statusFilter)) {
		return nil, &book.ValidationError{Field: "status", Message: "status filter must be planned, reading, or finished"}
	}

	var (
		rows *sql.Rows
		err  error
	)
	if statusFilter == "" {
		rows, err = p.db.QueryContext(ctx, `
			SELECT id, title, author, total_pages, current_page, status, note, created_at, updated_at
			FROM books
			ORDER BY updated_at DESC, id DESC`)
	} else {
		rows, err = p.db.QueryContext(ctx, `
			SELECT id, title, author, total_pages, current_page, status, note, created_at, updated_at
			FROM books
			WHERE status = $1
			ORDER BY updated_at DESC, id DESC`, statusFilter)
	}
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}
	defer rows.Close()

	out := make([]book.Book, 0)
	for rows.Next() {
		var b book.Book
		if err := rows.Scan(
			&b.ID,
			&b.Title,
			&b.Author,
			&b.TotalPages,
			&b.CurrentPage,
			&b.Status,
			&b.Note,
			&b.CreatedAt,
			&b.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan book: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate books: %w", err)
	}
	return out, nil
}

func (p *PostgresStore) Get(ctx context.Context, id int64) (book.Book, error) {
	var b book.Book
	err := p.db.QueryRowContext(ctx, `
		SELECT id, title, author, total_pages, current_page, status, note, created_at, updated_at
		FROM books
		WHERE id = $1`, id).Scan(
		&b.ID,
		&b.Title,
		&b.Author,
		&b.TotalPages,
		&b.CurrentPage,
		&b.Status,
		&b.Note,
		&b.CreatedAt,
		&b.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return book.Book{}, book.ErrNotFound
	}
	if err != nil {
		return book.Book{}, fmt.Errorf("get book %d: %w", id, err)
	}
	return b, nil
}

func (p *PostgresStore) Create(ctx context.Context, in book.CreateInput) (book.Book, error) {
	valid, err := book.ValidateCreate(in)
	if err != nil {
		return book.Book{}, err
	}

	var b book.Book
	err = p.db.QueryRowContext(ctx, `
		INSERT INTO books (title, author, total_pages, current_page, status, note)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, title, author, total_pages, current_page, status, note, created_at, updated_at`,
		valid.Title,
		valid.Author,
		valid.TotalPages,
		valid.CurrentPage,
		string(valid.Status),
		valid.Note,
	).Scan(
		&b.ID,
		&b.Title,
		&b.Author,
		&b.TotalPages,
		&b.CurrentPage,
		&b.Status,
		&b.Note,
		&b.CreatedAt,
		&b.UpdatedAt,
	)
	if err != nil {
		return book.Book{}, fmt.Errorf("insert book: %w", err)
	}
	return b, nil
}

func (p *PostgresStore) Update(ctx context.Context, id int64, in book.UpdateInput) (book.Book, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return book.Book{}, fmt.Errorf("begin update tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existing book.Book
	err = tx.QueryRowContext(ctx, `
		SELECT id, title, author, total_pages, current_page, status, note, created_at, updated_at
		FROM books
		WHERE id = $1
		FOR UPDATE`, id).Scan(
		&existing.ID,
		&existing.Title,
		&existing.Author,
		&existing.TotalPages,
		&existing.CurrentPage,
		&existing.Status,
		&existing.Note,
		&existing.CreatedAt,
		&existing.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return book.Book{}, book.ErrNotFound
	}
	if err != nil {
		return book.Book{}, fmt.Errorf("lock book %d: %w", id, err)
	}

	updated, err := book.ApplyUpdate(existing, in)
	if err != nil {
		return book.Book{}, err
	}

	err = tx.QueryRowContext(ctx, `
		UPDATE books
		SET title = $1,
			author = $2,
			total_pages = $3,
			current_page = $4,
			status = $5,
			note = $6,
			updated_at = NOW()
		WHERE id = $7
		RETURNING id, title, author, total_pages, current_page, status, note, created_at, updated_at`,
		updated.Title,
		updated.Author,
		updated.TotalPages,
		updated.CurrentPage,
		string(updated.Status),
		updated.Note,
		id,
	).Scan(
		&updated.ID,
		&updated.Title,
		&updated.Author,
		&updated.TotalPages,
		&updated.CurrentPage,
		&updated.Status,
		&updated.Note,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)
	if err != nil {
		return book.Book{}, fmt.Errorf("update book %d: %w", id, err)
	}

	if err := tx.Commit(); err != nil {
		return book.Book{}, fmt.Errorf("commit update %d: %w", id, err)
	}
	return updated, nil
}
