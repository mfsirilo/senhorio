package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/marcos/ojogodosenhorio/internal/actor"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/repository"
	"github.com/marcos/ojogodosenhorio/internal/repository/memory"
	"github.com/marcos/ojogodosenhorio/internal/repository/postgres"
	"github.com/marcos/ojogodosenhorio/internal/transport/realtime"
)

func main() {
	if err := board.ValidateCatalog(); err != nil {
		log.Fatalf("catálogo inválido do tabuleiro: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		if _, err := os.Stat("web/dist"); err == nil {
			staticDir = "web/dist"
		}
	}
	migrationPath := os.Getenv("MIGRATION_FILE")
	if migrationPath == "" {
		migrationPath = "migrations/001_init_schema.sql"
	}

	var repo repository.MatchRepository
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL != "" {
		if os.Getenv("AUTH_SECRET") == "" {
			log.Fatal("AUTH_SECRET não definida: obrigatória com PostgreSQL, pois assina as sessões dos jogadores")
		}
		log.Printf("Conectando ao PostgreSQL...")
		pool, err := connectPostgresWithRetry(ctx, dbURL, 15)
		if err != nil {
			log.Fatalf("falha ao conectar no PostgreSQL: %v", err)
		}
		defer pool.Close()

		pgStore := postgres.NewStore(pool)
		if sqlBytes, err := os.ReadFile(migrationPath); err == nil {
			if err := pgStore.RunMigrationSQL(ctx, string(sqlBytes)); err != nil {
				log.Fatalf("falha ao aplicar migration %s: %v", migrationPath, err)
			}
			log.Printf("Migration PostgreSQL verificada com sucesso (%s).", migrationPath)
		}
		repo = pgStore
	} else {
		log.Printf("DATABASE_URL não definida — iniciando com repositório transacional em memória.")
		repo = memory.NewStore()
	}

	eng := engine.NewEngine(nil)
	actorMgr := actor.NewManager(repo, eng)
	srv := realtime.NewServer(repo, actorMgr, staticDir)

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("O Jogo do Senhorio (v3.0) escutando em http://0.0.0.0:%s", port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("erro no servidor HTTP: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("Encerrando servidor graciosamente...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

func connectPostgresWithRetry(ctx context.Context, dbURL string, attempts int) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 1; i <= attempts; i++ {
		pool, err := pgxpool.New(ctx, dbURL)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				pool.Close()
				lastErr = pingErr
			}
		} else {
			lastErr = err
		}
		log.Printf("Aguardando PostgreSQL (%d/%d): %v", i, attempts, lastErr)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
	return nil, lastErr
}
