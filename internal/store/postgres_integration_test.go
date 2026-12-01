package store_test

import (
	"context"
	"os"
	"testing"
	"time"

	"reading-log/internal/book"
	"reading-log/internal/store"
)

func TestPostgresPersistenceAcrossRestart(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping live PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pg1, err := store.NewPostgresStore(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgresStore (run 1): %v", err)
	}
	if err := pg1.Migrate(ctx); err != nil {
		_ = pg1.Close()
		t.Fatalf("Migrate: %v", err)
	}

	created, err := pg1.Create(ctx, book.CreateInput{
		Title:       "Persistence Check Book",
		Author:      "Integration Test",
		TotalPages:  250,
		CurrentPage: 25,
		Status:      book.StatusReading,
		Note:        "Before restart",
	})
	if err != nil {
		_ = pg1.Close()
		t.Fatalf("Create: %v", err)
	}
	_ = pg1.Close()

	// Reopen connection to verify persistence across process/pool restart.
	pg2, err := store.NewPostgresStore(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgresStore (run 2): %v", err)
	}
	defer func() { _ = pg2.Close() }()

	got, err := pg2.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if got.Title != created.Title || got.CurrentPage != 25 {
		t.Fatalf("mismatch after restart: got %+v, want %+v", got, created)
	}

	newPage := 100
	updated, err := pg2.Update(ctx, created.ID, book.UpdateInput{CurrentPage: &newPage})
	if err != nil {
		t.Fatalf("Update after restart: %v", err)
	}
	if updated.CurrentPage != 100 {
		t.Fatalf("expected updated current_page=100, got %d", updated.CurrentPage)
	}
}
