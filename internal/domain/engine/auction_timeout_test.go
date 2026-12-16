package engine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
)

func TestAuction_ExpiresForWhoDoesNotAnswer(t *testing.T) {
	start := func(t *testing.T) (*engine.Engine, *engine.MatchState, []*engine.Player) {
		eng, m, p := setupThreePlayerMatch(t, engine.ModeMonopolist, [][2]int{{3, 5}})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdRollDice, PlayerID: p[0].ID})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: p[0].ID})
		return eng, m, p
	}

	t.Run("sem lances continua no Banco", func(t *testing.T) {
		eng, m, _ := start(t)
		if _, err := eng.ExpireAuction(m, time.Now()); !errors.Is(err, engine.ErrAuctionNotExpired) {
			t.Fatalf("closed before the time was over: %v", err)
		}
		version := m.Version
		if _, err := eng.ExpireAuction(m, time.Now().Add(engine.AuctionResponseTime)); err != nil {
			t.Fatal(err)
		}
		if m.ActiveAuction != nil || m.FindAssetByNode(8).OwnerPlayerID != nil || m.TurnPhase != engine.PhaseManagement || m.Version == version {
			t.Fatalf("auction should be cancelled: phase %s version %d", m.TurnPhase, m.Version)
		}
	})

	t.Run("lance reinicia o prazo e vence quando ninguém cobre", func(t *testing.T) {
		eng, m, p := start(t)
		m.ActiveAuction.ExpiresAt = time.Now().Add(time.Second)
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p[1].ID, BidDollars: 40})
		if left := time.Until(m.ActiveAuction.ExpiresAt); left < engine.AuctionResponseTime-time.Second {
			t.Fatalf("a bid should restart the time, left %s", left)
		}
		deadline := m.ActiveAuction.ExpiresAt
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p[2].ID})
		if !m.ActiveAuction.ExpiresAt.Equal(deadline) {
			t.Fatal("passing should not restart the time")
		}
		res, err := eng.ExpireAuction(m, deadline)
		if err != nil {
			t.Fatal(err)
		}
		timedOut := 0
		for _, ev := range res.Events {
			if ev.Type == engine.EvtAuctionTimedOut {
				timedOut++
			}
		}
		if a := m.FindAssetByNode(8); a.OwnerPlayerID == nil || *a.OwnerPlayerID != p[1].ID || timedOut != 1 {
			t.Fatalf("Bob should have won, timed out: %d", timedOut)
		}
	})
}
