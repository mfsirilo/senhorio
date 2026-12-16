package engine_test

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
)

type seededDice struct{ r *rand.Rand }

func (d seededDice) Roll2D6() (int, int) { return d.r.Intn(6) + 1, d.r.Intn(6) + 1 }

// A person who plays by the bot rules meets three bots: no command may ever be rejected.
func TestBots_PlayWholeMatches(t *testing.T) {
	for _, mode := range []engine.GameMode{engine.ModeAntiMonopolist, engine.ModeMonopolist} {
		finished, used := 0, map[engine.CommandType]int{}
		for seed := int64(1); seed <= 4; seed++ {
			m := engine.NewMatch("Bots", mode, rand.New(rand.NewSource(seed)))
			human, _, _ := m.AddPlayerForUser("ada", "Ada", "")
			for range 3 {
				if _, _, err := m.AddBot(); err != nil {
					t.Fatal(err)
				}
			}
			eng := engine.NewEngine(seededDice{rand.New(rand.NewSource(seed))})
			if _, err := eng.StartMatch(m); err != nil {
				t.Fatal(err)
			}
			turnSteps, lastTurn, lastOrder := 0, 0, 0
			for step := 0; step < 2000 && m.Status == engine.StatusInProgress; step++ {
				p := engine.BotToAct(m)
				if p == nil {
					p = human
				}
				cmd := eng.BotCommand(m, p)
				used[cmd.Type]++
				if _, err := eng.Execute(m, cmd); err != nil {
					t.Fatalf("%s seed %d step %d: %s in %s: %v", mode, seed, step, cmd.Type, m.TurnPhase, err)
				}
				if m.CurrentTurn != lastTurn || m.CurrentPlayerOrder != lastOrder {
					turnSteps, lastTurn, lastOrder = 0, m.CurrentTurn, m.CurrentPlayerOrder
				}
				if turnSteps++; turnSteps > 200 {
					t.Fatalf("%s seed %d: turn never ends in %s", mode, seed, m.TurnPhase)
				}
			}
			if m.Status == engine.StatusFinished {
				finished++
			}
		}
		t.Logf("%s: %d/4 partidas terminaram; comandos: %v", mode, finished, used)
		// Monopolist matches may last forever: without trades, groups stay split and nobody builds
		if mode == engine.ModeAntiMonopolist && (finished == 0 || used[engine.CmdBuildImprovement] == 0 || used[engine.CmdMortgageAsset] == 0) {
			t.Errorf("bots are not really playing: finished=%d used=%v", finished, used)
		}
	}
}

func TestBots_BuildOnFullGroupAndRaiseCashInDebt(t *testing.T) {
	eng, m := setupBotMatch(t, engine.ModeMonopolist, 1)
	bot := m.Players[1]
	m.CurrentPlayerOrder, m.TurnPhase, m.WorkedThisTurn = bot.TurnOrder, engine.PhaseManagement, true
	spec, _ := board.GetNode(1)
	for _, idx := range board.GroupNodes(spec.Group) {
		give(m, bot, idx)
	}
	bot.Balance = 500_00
	if c := eng.BotCommand(m, bot); c.Type != engine.CmdBuildImprovement {
		t.Fatalf("expected to build, got %s", c.Type)
	}
	mustExec(t, eng, m, eng.BotCommand(m, bot))

	bot.Balance, m.TurnPhase = -20_00, engine.PhaseDebtResolution
	for i := 0; m.TurnPhase == engine.PhaseDebtResolution; i++ {
		c := eng.BotCommand(m, bot)
		if i > 10 || (c.Type != engine.CmdMortgageAsset && c.Type != engine.CmdSellImprovement) {
			t.Fatalf("step %d: %s", i, c.Type)
		}
		mustExec(t, eng, m, c)
	}
	if bot.Balance < 0 || bot.Status != engine.PlayerActive {
		t.Fatalf("bot should have survived: %+v", bot)
	}
}

func setupBotMatch(t *testing.T, mode engine.GameMode, bots int) (*engine.Engine, *engine.MatchState) {
	t.Helper()
	m := engine.NewMatch("Bots", mode, nil)
	if _, _, err := m.AddPlayerForUser("ada", "Ada", ""); err != nil {
		t.Fatal(err)
	}
	for range bots {
		if _, _, err := m.AddBot(); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.NewEngine(&queuedDice{rolls: [][2]int{{3, 5}}})
	if _, err := eng.StartMatch(m); err != nil {
		t.Fatal(err)
	}
	return eng, m
}

func TestBots_OnlyBotsLeftEndsMatch(t *testing.T) {
	for _, tc := range []struct {
		mode engine.GameMode
		bots int
		want string
	}{
		{engine.ModeMonopolist, 2, "Mesa encerrada: só restaram jogadores virtuais."},
		{engine.ModeAntiMonopolist, 2, "Mesa encerrada: só restaram jogadores virtuais."},
		{engine.ModeMonopolist, 1, "Vitória Monopolista de Robô Lizzie!"},
	} {
		eng, m := setupBotMatch(t, tc.mode, tc.bots)
		mustExec(t, eng, m, engine.Command{Type: engine.CmdResign, PlayerID: m.Players[0].ID})
		if m.Status != engine.StatusFinished || !strings.HasPrefix(m.WinnerSummary, tc.want) || engine.BotToAct(m) != nil {
			t.Errorf("%s with %d bots: %s %q", tc.mode, tc.bots, m.Status, m.WinnerSummary)
		}
	}
}

func TestBots_AuctionRespectsMoneyAndPrice(t *testing.T) {
	eng, m := setupBotMatch(t, engine.ModeMonopolist, 1)
	ada, bot := m.Players[0], m.Players[1]
	if engine.BotToAct(m) != nil {
		t.Fatal("it is Ada's turn")
	}
	mustExec(t, eng, m, engine.Command{Type: engine.CmdRollDice, PlayerID: ada.ID})
	mustExec(t, eng, m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: ada.ID})
	if engine.BotToAct(m) != bot {
		t.Fatal("the bot should bid out of turn")
	}
	price := board.Money(50_00)
	mustExec(t, eng, m, eng.BotCommand(m, bot))
	if *m.ActiveAuction.HighestBidderID != bot.ID || m.ActiveAuction.HighestBid >= price || engine.BotToAct(m) != nil {
		t.Fatalf("bot should lead cheaply and wait: %+v", m.ActiveAuction)
	}
	mustExec(t, eng, m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: ada.ID, BidAmount: price})
	if c := eng.BotCommand(m, bot); c.Type != engine.CmdPassAuction {
		t.Fatalf("bot should not pay above the price: %+v", c)
	}
}

func TestBots_SeatsInWaitingRoom(t *testing.T) {
	m := engine.NewMatch("Sala", engine.ModeMonopolist, nil)
	ada, _, _ := m.AddPlayerForUser("ada", "Ada", "")
	bot, _, _ := m.AddBot()
	if _, _, err := m.AddPlayerForUser("eve", bot.UserName, ""); err != engine.ErrNameTaken {
		t.Fatalf("a person took over the bot's seat: %v", err)
	}
	if _, err := m.RemoveBot(ada.ID); err != engine.ErrNotABot {
		t.Fatalf("removing a person as a bot: %v", err)
	}
	second, _, _ := m.AddBot()
	if _, err := m.RemoveBot(bot.ID); err != nil || len(m.Players) != 2 || second.TurnOrder != 2 {
		t.Fatalf("remove bot: %v", err)
	}
	if _, _, err := m.AddBot(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		_, _, err := m.AddBot()
		if (err == nil) != want {
			t.Fatalf("room limit: %v", err)
		}
	}
	if _, err := m.RemoveUser("ada"); err != nil || m.Status != engine.StatusFinished || len(m.Players) != 0 {
		t.Fatalf("room with bots only should close: %v %s", err, m.Status)
	}
}

func TestTurnIdle(t *testing.T) {
	eng, m := setupBotMatch(t, engine.ModeAntiMonopolist, 1)
	ada := m.Players[0]
	check := func(what string, want bool) {
		t.Helper()
		m.SyncDerivedFields()
		if m.TurnIdle != want {
			t.Errorf("%s: idle=%v, want %v", what, m.TurnIdle, want)
		}
	}
	check("antes dos dados", false)
	m.TurnPhase, m.WorkedThisTurn, ada.Position = engine.PhaseManagement, true, 40
	check("nada a fazer", true)
	m.WorkedThisTurn, ada.Position = false, 5
	check("pode trabalhar", false)
	ada.Status = engine.PlayerInJail
	m.WorkedThisTurn = true
	ada.Position = 8
	check("pode apostar", false)
	ada.Status, m.SpeculatedThisTurn = engine.PlayerActive, true
	check("já apostou", true)
	lot := give(m, ada, 1)
	check("pode construir", false)
	ada.Balance = 5_00
	check("sem dinheiro para construir", true)
	lot.IsMortgaged = true
	ada.Balance = 100_00
	check("pode resgatar a hipoteca", false)
	lot.IsMortgaged, lot.ImprovementsCount = false, 5
	check("lote completo", true)
	m.PendingAssetIndex, m.TurnPhase = 14, engine.PhaseAwaitingDecision
	check("falta decidir a compra", false)
	m.PendingAssetIndex = 0
	mustExec(t, eng, m, engine.Command{Type: engine.CmdEndTurn, PlayerID: ada.ID})
	check("vez do outro lançar", false)
}
