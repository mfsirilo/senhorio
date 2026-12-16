package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

func setupThreePlayerMatch(t *testing.T, mode engine.GameMode, dice [][2]int) (*engine.Engine, *engine.MatchState, []*engine.Player) {
	t.Helper()
	m := engine.NewMatch("Desistência", mode, nil)
	for _, name := range []string{"Ada", "Bob", "Caio"} {
		if _, _, err := m.AddPlayer(name); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.NewEngine(&queuedDice{rolls: dice})
	if _, err := eng.StartMatch(m); err != nil {
		t.Fatal(err)
	}
	return eng, m, m.Players
}

func mustExec(t *testing.T, eng *engine.Engine, m *engine.MatchState, cmd engine.Command) engine.TransitionResult {
	t.Helper()
	res, err := eng.Execute(m, cmd)
	if err != nil {
		t.Fatalf("%s: %v", cmd.Type, err)
	}
	if err := ledger.VerifyAuditTrail(res.Transactions); err != nil {
		t.Fatalf("%s: ledger: %v", cmd.Type, err)
	}
	return res
}

func give(m *engine.MatchState, p *engine.Player, index int) *engine.AssetState {
	a := m.FindAssetByNode(index)
	id := p.ID
	a.OwnerPlayerID = &id
	return a
}

func TestResign_OutOfTurnReturnsHoldings(t *testing.T) {
	for _, tc := range []struct {
		mode         engine.GameMode
		wantTreasury board.Money
	}{
		{engine.ModeAntiMonopolist, board.InitialPlayerBalance},
		{engine.ModeMonopolist, 0},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			eng, m, p := setupThreePlayerMatch(t, tc.mode, nil)
			lot := give(m, p[1], 1)
			lot.ImprovementsCount = 2
			mortgaged := give(m, p[1], 8)
			mortgaged.IsMortgaged = true
			bobID := p[1].ID
			m.LaborSectors[1].OwnerPlayerID = &bobID

			mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: bobID})

			if p[1].Status != engine.PlayerResigned || p[1].Balance != 0 || p[1].NetWorth != 0 {
				t.Fatalf("resigned player: %+v", p[1])
			}
			if lot.OwnerPlayerID != nil || lot.ImprovementsCount != 0 || mortgaged.OwnerPlayerID != nil || mortgaged.IsMortgaged || m.LaborSectors[1].OwnerPlayerID != nil {
				t.Fatalf("holdings were not returned clean to the Bank")
			}
			if m.Treasury.FundBalance != tc.wantTreasury {
				t.Fatalf("treasury = %d, want %d", m.Treasury.FundBalance, tc.wantTreasury)
			}
			if m.Status != engine.StatusInProgress || m.CurrentPlayer().ID != p[0].ID || m.TurnPhase != engine.PhaseAwaitingRoll {
				t.Fatalf("Ada's turn should be untouched: %s %s", m.Status, m.TurnPhase)
			}
			if _, err := eng.Execute(m, engine.Command{Type: engine.CmdResign, PlayerID: bobID}); !errors.Is(err, engine.ErrPlayerOut) {
				t.Fatalf("resigning twice: %v", err)
			}
		})
	}
}

func TestResign_OnOwnTurnAdvancesAndIsSkippedLater(t *testing.T) {
	eng, m, p := setupThreePlayerMatch(t, engine.ModeMonopolist, [][2]int{{1, 2}, {1, 2}})
	p[0].Balance = -30_00
	m.TurnPhase = engine.PhaseDebtResolution
	m.RolledDoublesExtra = true
	mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p[0].ID})
	if p[0].Balance != 0 || m.CurrentPlayer().ID != p[1].ID || m.TurnPhase != engine.PhaseAwaitingRoll || m.RolledDoublesExtra {
		t.Fatalf("turn did not move to Bob: balance=%d phase=%s", p[0].Balance, m.TurnPhase)
	}
	// Bob -> Caio -> Bob: Ada is skipped and the round still counts
	for i, next := range []*engine.Player{p[2], p[1]} {
		m.TurnPhase = engine.PhaseManagement
		mustExec(t, eng, m, engine.Command{Type: engine.CmdEndTurn, PlayerID: m.CurrentPlayer().ID})
		if m.CurrentPlayer().ID != next.ID {
			t.Fatalf("step %d: current is %s", i, m.CurrentPlayer().UserName)
		}
	}
	if m.CurrentTurn != 2 {
		t.Fatalf("round = %d, want 2", m.CurrentTurn)
	}
}

func TestResign_DuringAuction(t *testing.T) {
	start := func(t *testing.T) (*engine.Engine, *engine.MatchState, []*engine.Player) {
		eng, m, p := setupThreePlayerMatch(t, engine.ModeMonopolist, [][2]int{{3, 5}})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdRollDice, PlayerID: p[0].ID})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: p[0].ID})
		return eng, m, p
	}

	t.Run("maior lance é cancelado e quem passou volta a disputar", func(t *testing.T) {
		eng, m, p := start(t)
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p[1].ID, BidDollars: 40})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p[2].ID})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p[1].ID})
		if auc := m.ActiveAuction; auc == nil || auc.HighestBid != 0 || auc.HighestBidderID != nil || len(auc.PassedPlayerIDs) != 0 {
			t.Fatalf("auction should reopen clean: %+v", auc)
		}
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p[2].ID, BidDollars: 5})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p[0].ID})
		if a := m.FindAssetByNode(8); a.OwnerPlayerID == nil || *a.OwnerPlayerID != p[2].ID || m.TurnPhase != engine.PhaseManagement {
			t.Fatalf("Caio should have won the auction")
		}
	})

	t.Run("dono do turno desiste e a vez passa quando o leilão fecha", func(t *testing.T) {
		eng, m, p := start(t)
		mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p[0].ID})
		if m.TurnPhase != engine.PhaseAuctionInProgress {
			t.Fatalf("auction should go on, got %s", m.TurnPhase)
		}
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p[2].ID, BidDollars: 5})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p[1].ID})
		if m.ActiveAuction != nil || m.CurrentPlayer().ID != p[1].ID || m.TurnPhase != engine.PhaseAwaitingRoll {
			t.Fatalf("turn should be Bob's: %s", m.TurnPhase)
		}
	})

	t.Run("último que faltava decidir desiste e o leilão fecha", func(t *testing.T) {
		eng, m, p := start(t)
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p[1].ID, BidDollars: 40})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p[0].ID})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p[2].ID})
		if a := m.FindAssetByNode(8); a.OwnerPlayerID == nil || *a.OwnerPlayerID != p[1].ID || m.CurrentPlayer().ID != p[0].ID {
			t.Fatalf("Bob should own Casa 8 and Ada should still hold the turn")
		}
	})
}

func TestResign_LastPlayerEndsMatch(t *testing.T) {
	for _, tc := range []struct {
		mode engine.GameMode
		want string
	}{
		{engine.ModeMonopolist, "Vitória Monopolista de Henry George! Não restam concorrentes"},
		{engine.ModeAntiMonopolist, "Mesa encerrada sem vencedor"},
	} {
		eng, m, p1, p2 := setupTwoPlayerMatch(t, tc.mode, [][2]int{{3, 5}})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
		mustExec(t, eng, m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: p1.ID})
		p2.Balance = 5000_00 // nem rico o bastante para a vitória coletiva sozinho
		res := mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p1.ID})
		if m.Status != engine.StatusFinished || m.TurnPhase != engine.PhaseGameOver || m.ActiveAuction != nil || !strings.HasPrefix(m.WinnerSummary, tc.want) {
			t.Errorf("%s: status=%s summary=%q", tc.mode, m.Status, m.WinnerSummary)
		}
		if last := res.Events[len(res.Events)-1]; last.Type != engine.EvtGameOver {
			t.Errorf("%s: last event %s", tc.mode, last.Type)
		}
	}
}

func TestResign_DoesNotBlockCollectiveVictory(t *testing.T) {
	eng, m, p := setupThreePlayerMatch(t, engine.ModeAntiMonopolist, nil)
	p[0].Balance, p[1].Balance = 1000_00, 1000_00
	mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: p[2].ID})
	if m.Status != engine.StatusFinished || !strings.HasPrefix(m.WinnerSummary, "Vitória Coletiva") {
		t.Fatalf("status=%s summary=%q", m.Status, m.WinnerSummary)
	}
}

func TestRemoveUser_WaitingRoom(t *testing.T) {
	m := engine.NewMatch("Sala", engine.ModeMonopolist, nil)
	for _, s := range [][2]string{{"ada", "Ada"}, {"bob", "Bob"}, {"ada", "Convidado"}, {"caio", "Caio"}} {
		if _, _, err := m.AddPlayerForUser(s[0], s[1], ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.RemoveUser("eve"); !errors.Is(err, engine.ErrNotSeated) {
		t.Fatalf("outsider: %v", err)
	}
	res, err := m.RemoveUser("ada")
	if err != nil || len(res.Transactions) != 2 {
		t.Fatalf("leave: %v %d txs", err, len(res.Transactions))
	}
	if len(m.Players) != 2 || m.Players[0].TurnOrder != 1 || m.Players[1].TurnOrder != 2 {
		t.Fatalf("seats not renumbered: %+v", m.Players)
	}
	d, _, err := m.AddPlayerForUser("duda", "Duda", "")
	if err != nil || d.Color == m.Players[0].Color || d.Color == m.Players[1].Color {
		t.Fatalf("new seat reused a color: %v %+v", err, d)
	}
	for _, u := range []string{"bob", "caio", "duda"} {
		if _, err := m.RemoveUser(u); err != nil {
			t.Fatal(err)
		}
	}
	if m.Status != engine.StatusFinished {
		t.Fatalf("empty room should be closed, got %s", m.Status)
	}
}
