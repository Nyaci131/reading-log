package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"reading-log/internal/book"
	"reading-log/internal/store"
	"reading-log/internal/web"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "run database migrations and exit")
	flag.Parse()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	cfg := web.Config{
		BasicAuthUser: os.Getenv("BASIC_AUTH_USER"),
		BasicAuthPass: os.Getenv("BASIC_AUTH_PASS"),
	}
	if (cfg.BasicAuthUser == "") != (cfg.BasicAuthPass == "") {
		log.Fatal("both BASIC_AUTH_USER and BASIC_AUTH_PASS must be set together")
	}

	var repo store.BookRepository
	dsn := os.Getenv("DATABASE_URL")
	if dsn != "" {
		pg, err := connectAndMigrate(dsn)
		if err != nil {
			log.Fatalf("%v", err)
		}
		defer func() { _ = pg.Close() }()
		repo = pg
		log.Printf("migrations applied successfully")
		if *migrateOnly {
			return
		}
	} else {
		if *migrateOnly {
			log.Fatal("DATABASE_URL is required for -migrate-only")
		}
		repo = store.NewMemoryStore()
	}

	if os.Getenv("DEMO_SEED") == "true" {
		seedCtx, seedCancel := context.WithTimeout(context.Background(), 10*time.Second)
		existing, listErr := repo.List(seedCtx, book.ListQuery{})
		if listErr == nil && len(existing) == 0 {
			if added, seedErr := store.SeedDemo(seedCtx, repo); seedErr != nil {
				log.Printf("demo seed skipped due to error: %v", seedErr)
			} else if len(added) > 0 {
				log.Printf("seeded %d demo books", len(added))
			}
		}
		seedCancel()
	}

	handler, err := web.NewHandler(repo)
	if err != nil {
		log.Fatalf("init web handler: %v", err)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler.Router(cfg),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("reading-log listening on :%s (storage=%s)", port, repo.BackendName())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func connectAndMigrate(dsn string) (*store.PostgresStore, error) {
	const maxAttempts = 6
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		pg, err := store.NewPostgresStore(ctx, dsn)
		if err == nil {
			err = pg.Migrate(ctx)
			cancel()
			if err == nil {
				return pg, nil
			}
			_ = pg.Close()
			return nil, fmt.Errorf("run migrations: %w", err)
		}
		cancel()
		lastErr = err
		if attempt < maxAttempts {
			log.Printf("postgres not ready (attempt %d/%d): %v; retrying in 2s", attempt, maxAttempts, err)
			time.Sleep(2 * time.Second)
		}
	}
	return nil, fmt.Errorf("connect postgres after %d attempts: %w", maxAttempts, lastErr)
}
