package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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

	var repo store.BookRepository
	dsn := os.Getenv("DATABASE_URL")
	if dsn != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		pg, err := store.NewPostgresStore(ctx, dsn)
		if err != nil {
			cancel()
			log.Fatalf("connect postgres: %v", err)
		}
		if err := pg.Migrate(ctx); err != nil {
			cancel()
			_ = pg.Close()
			log.Fatalf("run migrations: %v", err)
		}
		cancel()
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

	handler, err := web.NewHandler(repo)
	if err != nil {
		log.Fatalf("init web handler: %v", err)
	}

	cfg := web.Config{
		BasicAuthUser: os.Getenv("BASIC_AUTH_USER"),
		BasicAuthPass: os.Getenv("BASIC_AUTH_PASS"),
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
