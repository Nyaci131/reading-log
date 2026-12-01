package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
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

const bookSelectCols = `id, title, author, total_pages, current_page, status, note, cover_url, rating, genre, created_at, updated_at`

func scanBook(scanner interface {
	Scan(dest ...any) error
}) (book.Book, error) {
	var b book.Book
	err := scanner.Scan(
		&b.ID,
		&b.Title,
		&b.Author,
		&b.TotalPages,
		&b.CurrentPage,
		&b.Status,
		&b.Note,
		&b.CoverURL,
		&b.Rating,
		&b.Genre,
		&b.CreatedAt,
		&b.UpdatedAt,
	)
	return b, err
}

func (p *PostgresStore) List(ctx context.Context, query book.ListQuery) ([]book.Book, error) {
	statusFilter := strings.TrimSpace(query.Status)
	if statusFilter != "" && !book.IsValidStatus(book.Status(statusFilter)) {
		return nil, &book.ValidationError{Field: "status", Message: "status filter must be planned, reading, or finished"}
	}
	if !book.IsValidSort(query.Sort) {
		return nil, &book.ValidationError{Field: "sort", Message: "sort must be updated, progress, rating, or title"}
	}

	var (
		clauses []string
		args    []any
	)
	if statusFilter != "" {
		args = append(args, statusFilter)
		clauses = append(clauses, "status = $"+strconv.Itoa(len(args)))
	}
	if needle := strings.TrimSpace(query.Search); needle != "" {
		args = append(args, "%"+needle+"%")
		pNum := "$" + strconv.Itoa(len(args))
		clauses = append(clauses, fmt.Sprintf("(title ILIKE %s OR author ILIKE %s OR genre ILIKE %s OR note ILIKE %s)", pNum, pNum, pNum, pNum))
	}

	sqlQuery := "SELECT " + bookSelectCols + " FROM books"
	if len(clauses) > 0 {
		sqlQuery += " WHERE " + strings.Join(clauses, " AND ")
	}

	switch query.Sort {
	case "progress":
		sqlQuery += " ORDER BY (current_page::float / GREATEST(total_pages, 1)) DESC, updated_at DESC, id DESC"
	case "rating":
		sqlQuery += " ORDER BY rating DESC, updated_at DESC, id DESC"
	case "title":
		sqlQuery += " ORDER BY LOWER(title) ASC, id DESC"
	default:
		sqlQuery += " ORDER BY updated_at DESC, id DESC"
	}

	rows, err := p.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}
	defer rows.Close()

	out := make([]book.Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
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
	b, err := scanBook(p.db.QueryRowContext(ctx, `
		SELECT `+bookSelectCols+`
		FROM books
		WHERE id = $1`, id))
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

	b, err := scanBook(p.db.QueryRowContext(ctx, `
		INSERT INTO books (title, author, total_pages, current_page, status, note, cover_url, rating, genre)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+bookSelectCols,
		valid.Title,
		valid.Author,
		valid.TotalPages,
		valid.CurrentPage,
		string(valid.Status),
		valid.Note,
		valid.CoverURL,
		valid.Rating,
		valid.Genre,
	))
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

	existing, err := scanBook(tx.QueryRowContext(ctx, `
		SELECT `+bookSelectCols+`
		FROM books
		WHERE id = $1
		FOR UPDATE`, id))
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

	saved, err := scanBook(tx.QueryRowContext(ctx, `
		UPDATE books
		SET title = $1,
			author = $2,
			total_pages = $3,
			current_page = $4,
			status = $5,
			note = $6,
			cover_url = $7,
			rating = $8,
			genre = $9,
			updated_at = NOW()
		WHERE id = $10
		RETURNING `+bookSelectCols,
		updated.Title,
		updated.Author,
		updated.TotalPages,
		updated.CurrentPage,
		string(updated.Status),
		updated.Note,
		updated.CoverURL,
		updated.Rating,
		updated.Genre,
		id,
	))
	if err != nil {
		return book.Book{}, fmt.Errorf("update book %d: %w", id, err)
	}

	if err := tx.Commit(); err != nil {
		return book.Book{}, fmt.Errorf("commit update %d: %w", id, err)
	}
	return saved, nil
}

func (p *PostgresStore) Delete(ctx context.Context, id int64) error {
	res, err := p.db.ExecContext(ctx, `DELETE FROM books WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete book %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete book %d rows affected: %w", id, err)
	}
	if affected == 0 {
		return book.ErrNotFound
	}
	return nil
}
