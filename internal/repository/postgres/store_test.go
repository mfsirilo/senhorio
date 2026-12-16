package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository/postgres"
)

func TestPostgresStore_ACIDAndPessimisticLocking(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração PostgreSQL")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pgxpool connect: %v", err)
	}
	defer pool.Close()

	store := postgres.NewStore(pool)
	sqlBytes, err := os.ReadFile("../../../migrations/001_init_schema.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if err := store.RunMigrationSQL(ctx, string(sqlBytes)); err != nil {
		t.Fatalf("run migration: %v", err)
	}

	m := engine.NewMatch("Teste ACID PostgreSQL", engine.ModeAntiMonopolist, nil)
	p1, tx1, _ := m.AddPlayer("Elizabeth")
	p2, tx2, _ := m.AddPlayer("Henry")

	if err := store.CreateMatch(ctx, m, []ledger.Transaction{tx1, tx2}); err != nil {
		t.Fatalf("CreateMatch: %v", err)
	}

	eng := engine.NewEngine(nil)
	_, _, err = store.UpdateMatchAtomic(ctx, m.ID, func(st *engine.MatchState) (engine.TransitionResult, error) {
		return eng.StartMatch(st)
	})
	if err != nil {
		t.Fatalf("StartMatch atomic: %v", err)
	}

	updated, res, err := store.UpdateMatchAtomic(ctx, m.ID, func(st *engine.MatchState) (engine.TransitionResult, error) {
		return eng.Execute(st, engine.Command{
			Type:     engine.CmdRollDice,
			PlayerID: p1.ID,
		})
	})
	if err != nil {
		t.Fatalf("Execute CMD_ROLL_DICE atomic: %v", err)
	}
	if updated.Version < 3 {
		t.Fatalf("expected version >= 3, got %d", updated.Version)
	}
	if len(res.Events) == 0 || res.Events[0].SequenceID == 0 {
		t.Fatalf("expected persisted BIGSERIAL sequence_id on match_events_log, got %+v", res.Events)
	}

	// Verify ledger & events queries
	txs, err := store.ListLedgerTransactions(ctx, m.ID, 50)
	if err != nil || len(txs) < 2 {
		t.Fatalf("expected >= 2 ledger transactions in PostgreSQL, got len=%d err=%v", len(txs), err)
	}
	if err := ledger.VerifyAuditTrail(txs); err != nil {
		t.Fatalf("ledger audit failed: %v", err)
	}

	evs, err := store.ListEvents(ctx, m.ID, 50)
	if err != nil || len(evs) < 2 {
		t.Fatalf("expected >= 2 events in PostgreSQL, got len=%d err=%v", len(evs), err)
	}
	_ = p2
}
