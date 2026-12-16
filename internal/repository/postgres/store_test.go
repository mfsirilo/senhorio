package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository"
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

	user := &repository.UserAccount{
		ID: uuid.NewString(), Handle: "eliza-" + uuid.NewString()[:8], Email: uuid.NewString() + "@example.org",
		PasswordHash: "x", PawnColor: "#9B2F00", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	m := engine.NewMatch("Teste ACID PostgreSQL", engine.ModeAntiMonopolist, nil)
	p1, tx1, _ := m.AddPlayerForUser(user.ID, "Elizabeth", "")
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
	reloaded, err := store.GetMatch(ctx, m.ID)
	if err != nil || !reloaded.UserControls(user.ID, p1.ID) || reloaded.UserControls(user.ID, p2.ID) {
		t.Fatalf("seat ownership not persisted: %+v err=%v", reloaded, err)
	}
	if updated.Version < 3 {
		t.Fatalf("expected version >= 3, got %d", updated.Version)
	}
	// Um lance reinicia o prazo do leilão, que precisa sobreviver a um reinício do servidor
	for _, left := range []time.Duration{time.Minute, time.Hour} {
		want := time.Now().UTC().Add(left).Truncate(time.Millisecond)
		_, _, err = store.UpdateMatchAtomic(ctx, m.ID, func(st *engine.MatchState) (engine.TransitionResult, error) {
			if st.ActiveAuction == nil {
				asset := st.FindAssetByNode(8)
				st.ActiveAuction = &engine.AuctionState{ID: uuid.NewString(), MatchID: st.ID, AssetID: &asset.ID, PassedPlayerIDs: []string{}, Status: "OPEN"}
			}
			st.ActiveAuction.ExpiresAt = want
			return engine.TransitionResult{}, nil
		})
		if err != nil {
			t.Fatalf("auction: %v", err)
		}
		if got, err := store.GetMatch(ctx, m.ID); err != nil || got.ActiveAuction == nil || !got.ActiveAuction.ExpiresAt.Equal(want) {
			t.Fatalf("auction deadline not persisted: %+v err=%v", got.ActiveAuction, err)
		}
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

	// Resignation is accepted by the status constraint and survives a reload
	if _, _, err := store.UpdateMatchAtomic(ctx, m.ID, func(st *engine.MatchState) (engine.TransitionResult, error) {
		return eng.Execute(st, engine.Command{Type: engine.CmdResign, PlayerID: p1.ID})
	}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	reloaded, err = store.GetMatch(ctx, m.ID)
	if err != nil || reloaded.FindPlayer(p1.ID).Status != engine.PlayerResigned || reloaded.Status != engine.StatusFinished {
		t.Fatalf("resignation not persisted: %+v err=%v", reloaded, err)
	}

	// Leaving a waiting room deletes the seat and renumbers the others
	room := engine.NewMatch("Sala de espera", engine.ModeMonopolist, nil)
	_, t1, _ := room.AddPlayerForUser(user.ID, "Elizabeth", "")
	_, t2, _ := room.AddPlayer("Henry")
	_, t3, _ := room.AddBot()
	if err := store.CreateMatch(ctx, room, []ledger.Transaction{t1, t2, t3}); err != nil {
		t.Fatalf("CreateMatch: %v", err)
	}
	if _, _, err := store.UpdateMatchAtomic(ctx, room.ID, func(st *engine.MatchState) (engine.TransitionResult, error) {
		return st.RemoveUser(user.ID)
	}); err != nil {
		t.Fatalf("leave: %v", err)
	}
	reloaded, err = store.GetMatch(ctx, room.ID)
	if err != nil || len(reloaded.Players) != 2 || reloaded.Players[0].UserName != "Henry" || reloaded.Players[0].TurnOrder != 1 || reloaded.Players[1].TurnOrder != 2 || reloaded.Players[0].IsBot || !reloaded.Players[1].IsBot {
		t.Fatalf("seats after leave: %+v err=%v", reloaded, err)
	}
}
