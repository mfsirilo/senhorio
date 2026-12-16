package engine_test

import (
	"testing"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

type queuedDice struct {
	rolls [][2]int
	idx   int
}

func (q *queuedDice) Roll2D6() (int, int) {
	if q.idx >= len(q.rolls) {
		return 2, 3
	}
	r := q.rolls[q.idx]
	q.idx++
	return r[0], r[1]
}

func setupTwoPlayerMatch(t *testing.T, mode engine.GameMode, dice [][2]int) (*engine.Engine, *engine.MatchState, *engine.Player, *engine.Player) {
	t.Helper()
	if err := board.ValidateCatalog(); err != nil {
		t.Fatalf("catalog validation failed: %v", err)
	}
	m := engine.NewMatch("Teste Magie 1906", mode, nil)
	p1, tx1, err := m.AddPlayer("Elizabeth Magie")
	if err != nil {
		t.Fatalf("add p1: %v", err)
	}
	p2, tx2, err := m.AddPlayer("Henry George")
	if err != nil {
		t.Fatalf("add p2: %v", err)
	}
	if err := ledger.VerifyAuditTrail([]ledger.Transaction{tx1, tx2}); err != nil {
		t.Fatalf("initial ledger audit failed: %v", err)
	}
	eng := engine.NewEngine(&queuedDice{rolls: dice})
	if _, err := eng.StartMatch(m); err != nil {
		t.Fatalf("start match: %v", err)
	}
	return eng, m, p1, p2
}

func TestDualModeRentSplit_AntiMonopolistVsMonopolist(t *testing.T) {
	// Scenario 1: ANTI_MONOPOLIST (Georgist)
	// P1 owns all of GROUP_1 (1, 3, 6, 7, 9) and builds 1 improvement on Node 6 (Estrada da Pedra: base $4, impCost $25).
	// When P2 lands on Node 6:
	// - LandRent = $4 (NEVER doubles even when owning full group!) -> goes to PublicTreasury
	// - ImprovementRent = $4 * 5x = $20 -> goes to P1!
	eng, m, p1, p2 := setupTwoPlayerMatch(t, engine.ModeAntiMonopolist, [][2]int{
		{1, 2}, // P1 moves 40 -> 3
		{2, 4}, // P2 moves 40 -> 6
	})

	p1.Balance = board.Dollars(500)
	for _, idx := range board.GroupNodes("GROUP_1") {
		a := m.FindAssetByNode(idx)
		id := p1.ID
		a.OwnerPlayerID = &id
	}

	// P1 rolls to get to management phase, then builds 1 improvement on Node 6
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID}); err != nil {
		t.Fatalf("p1 roll: %v", err)
	}
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdBuildImprovement, PlayerID: p1.ID, BoardIndex: 6}); err != nil {
		t.Fatalf("p1 build: %v", err)
	}
	p1Before := p1.Balance
	treasuryBefore := m.Treasury.FundBalance
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID}); err != nil {
		t.Fatalf("p1 end turn: %v", err)
	}

	// P2 rolls 6 -> lands on Node 6
	p2Before := p2.Balance
	res, err := eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p2.ID})
	if err != nil {
		t.Fatalf("p2 roll: %v", err)
	}
	if err := ledger.VerifyAuditTrail(res.Transactions); err != nil {
		t.Fatalf("audit: %v", err)
	}

	if got, want := p2Before-p2.Balance, board.Dollars(24); got != want {
		t.Fatalf("Georgist total rent paid by P2: got %s, want %s", got.FormatBRLStyle(), want.FormatBRLStyle())
	}
	if got, want := m.Treasury.FundBalance-treasuryBefore, board.Dollars(4); got != want {
		t.Fatalf("Georgist land rent to PublicTreasury: got %s, want %s", got.FormatBRLStyle(), want.FormatBRLStyle())
	}
	if got, want := p1.Balance-p1Before, board.Dollars(20); got != want {
		t.Fatalf("Georgist improvement rent to Owner: got %s, want %s", got.FormatBRLStyle(), want.FormatBRLStyle())
	}

	// Scenario 2: MONOPOLIST
	// Same group owned + 1 improvement on Node 6:
	// - LandRent DOUBLES ($4 * 2 = $8) + ImprovementRent ($20) = $28 total -> 100% to P1, $0 to Treasury!
	engM, mM, mp1, mp2 := setupTwoPlayerMatch(t, engine.ModeMonopolist, [][2]int{
		{1, 2}, // MP1 -> 3
		{2, 4}, // MP2 -> 6
	})
	mp1.Balance = board.Dollars(500)
	for _, idx := range board.GroupNodes("GROUP_1") {
		a := mM.FindAssetByNode(idx)
		id := mp1.ID
		a.OwnerPlayerID = &id
	}
	_, _ = engM.Execute(mM, engine.Command{Type: engine.CmdRollDice, PlayerID: mp1.ID})
	_, _ = engM.Execute(mM, engine.Command{Type: engine.CmdBuildImprovement, PlayerID: mp1.ID, BoardIndex: 6})
	mp1Before := mp1.Balance
	_, _ = engM.Execute(mM, engine.Command{Type: engine.CmdEndTurn, PlayerID: mp1.ID})

	mp2Before := mp2.Balance
	if _, err := engM.Execute(mM, engine.Command{Type: engine.CmdRollDice, PlayerID: mp2.ID}); err != nil {
		t.Fatalf("mp2 roll: %v", err)
	}
	if got, want := mp2Before-mp2.Balance, board.Dollars(28); got != want {
		t.Fatalf("Monopolist total rent paid: got %s, want %s", got.FormatBRLStyle(), want.FormatBRLStyle())
	}
	if got, want := mp1.Balance-mp1Before, board.Dollars(28); got != want {
		t.Fatalf("Monopolist owner rent received: got %s, want %s", got.FormatBRLStyle(), want.FormatBRLStyle())
	}
	if mM.Treasury.FundBalance != 0 {
		t.Fatalf("Monopolist treasury should remain $0, got %s", mM.Treasury.FundBalance.FormatBRLStyle())
	}
}

func TestLaborSectors_And_SequentialNationalizations_And_CollectiveVictory(t *testing.T) {
	eng, m, p1, p2 := setupTwoPlayerMatch(t, engine.ModeAntiMonopolist, [][2]int{
		{6, 5}, // P1 moves 40 -> 11 (Boomtown, adjacent to SECTOR_FARMLANDS: Wages $60, Rent $25)
		{1, 2}, // P2 moves 40 -> 3 (Lonely Lane, adjacent to SECTOR_TIMBERLAND: Wages $40, Rent $0)
		{4, 6}, // Round 2 P1 moves 11 -> 21 (Easy Street, adjacent to SECTOR_COAL_MINES: Wages $80, Rent $50)
		{2, 3}, // Round 2 P2 moves 3 -> 8 (Speculation)
		{4, 6}, // Round 3 P1 moves 21 -> 31 (Broadway, adjacent to SECTOR_OIL_FIELDS: Wages $100, Rent $75)
		{1, 2}, // Round 3 P2 moves 8 -> 11
	})

	// Turn 1 P1: lands on 11, declines purchase -> auction -> both pass -> works Farmlands
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p2.ID})

	p1BalBefore := p1.Balance
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdWorkSector, PlayerID: p1.ID}); err != nil {
		t.Fatalf("work farmlands: %v", err)
	}
	// Net income = $60 - $25 = +$35; PublicTreasury receives +$25
	if got := p1.Balance - p1BalBefore; got != board.Dollars(35) {
		t.Fatalf("expected +$35 net from Farmlands, got %s", got.FormatBRLStyle())
	}
	if m.Treasury.FundBalance != board.Dollars(25) {
		t.Fatalf("expected $25 in PublicTreasury, got %s", m.Treasury.FundBalance.FormatBRLStyle())
	}

	// Pre-fund Treasury to $200 before end of Round 1 to trigger Railroad Nationalization!
	m.Treasury.FundBalance = board.Dollars(210)
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})

	// P2 Turn 1: lands on 3, buys Lonely Lane ($25), works Timberland (+$40 free land!), ends round 1
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p2.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdBuyAsset, PlayerID: p2.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdWorkSector, PlayerID: p2.ID})
	_, err := eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p2.ID})
	if err != nil {
		t.Fatalf("end round 1: %v", err)
	}

	if !m.Treasury.RailroadsNationalized {
		t.Fatalf("expected Railroads to be nationalized at end of Round 1")
	}
	if a5 := m.FindAssetByNode(5); a5 == nil || !a5.IsPubliclyOwned {
		t.Fatalf("expected Royal Rusher R.R. (Casa 5) to become publicly owned")
	}

	// Pre-fund Treasury to $450 ($100 for Utilities + $300 for Labor Sectors) for end of Round 2!
	m.Treasury.FundBalance = board.Dollars(450)
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdBuyAsset, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})

	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p2.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdBuyAsset, PlayerID: p2.ID})
	_, err = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p2.ID})
	if err != nil {
		t.Fatalf("end round 2: %v", err)
	}

	if !m.Treasury.UtilitiesNationalized || !m.Treasury.SectorsNationalized {
		t.Fatalf("expected Utilities and Labor Sectors to be nationalized at end of Round 2")
	}
	if m.MotherEarthWage != board.Dollars(120) {
		t.Fatalf("expected Mother Earth wage to increase to $120, got %s", m.MotherEarthWage.FormatBRLStyle())
	}

	// Round 3: P1 lands on 31 (Oil Fields side), works FIRST to earn $100, then buys Broadway ($100)!
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	balBeforeOil := p1.Balance
	_, err = eng.Execute(m, engine.Command{Type: engine.CmdWorkSector, PlayerID: p1.ID})
	if err != nil {
		t.Fatalf("work oil fields post-nationalization: %v", err)
	}
	if got := p1.Balance - balBeforeOil; got != board.Dollars(100) {
		t.Fatalf("expected full $100 wage after sector nationalization, got %s", got.FormatBRLStyle())
	}
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdBuyAsset, PlayerID: p1.ID}); err != nil {
		t.Fatalf("buy broadway after working oil fields: %v", err)
	}

	// Test Collective Victory when lowest net worth reaches $1,000
	p1.Balance = board.Dollars(1050)
	p2.Balance = board.Dollars(1020)
	res, err := eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})
	if err != nil {
		t.Fatalf("trigger collective win: %v", err)
	}
	if m.Status != engine.StatusFinished || m.TurnPhase != engine.PhaseGameOver {
		t.Fatalf("expected match FINISHED on collective victory, got %s / %s", m.Status, m.TurnPhase)
	}
	foundGameOver := false
	for _, ev := range res.Events {
		if ev.Type == engine.EvtGameOver {
			foundGameOver = true
		}
	}
	if !foundGameOver {
		t.Fatalf("expected EVT_GAME_OVER event")
	}
}

func TestInsolvency_PoorhouseVsBankruptcy(t *testing.T) {
	// 1. ANTI_MONOPOLIST: Landing on Luxury Tax ($75, Casa 39) with $20 balance and no assets -> IN_POORHOUSE (Casa 20), NOT eliminated!
	engG, mG, p1G, _ := setupTwoPlayerMatch(t, engine.ModeAntiMonopolist, [][2]int{
		{3, 4}, // from 32 -> 39 (Luxury Tax $75)
	})
	p1G.Position = 32
	p1G.Balance = board.Dollars(20)

	if _, err := engG.Execute(mG, engine.Command{Type: engine.CmdRollDice, PlayerID: p1G.ID}); err != nil {
		t.Fatalf("georgist luxury tax roll: %v", err)
	}
	if p1G.Status != engine.PlayerInPoorhouse || p1G.Position != 20 {
		t.Fatalf("expected P1 in IN_POORHOUSE at Casa 20, got status=%s pos=%d", p1G.Status, p1G.Position)
	}
	if p1G.Balance != 0 {
		t.Fatalf("expected debt forgiven to $0 in Poorhouse, got %s", p1G.Balance.FormatBRLStyle())
	}
	if mG.Status != engine.StatusInProgress {
		t.Fatalf("match should continue in ANTI_MONOPOLIST mode")
	}

	// 2. MONOPOLIST: Same situation -> P1 goes BANKRUPT and P2 immediately wins!
	engM, mM, p1M, _ := setupTwoPlayerMatch(t, engine.ModeMonopolist, [][2]int{
		{3, 4}, // from 32 -> 39 (Luxury Tax $75)
	})
	p1M.Position = 32
	p1M.Balance = board.Dollars(20)

	if _, err := engM.Execute(mM, engine.Command{Type: engine.CmdRollDice, PlayerID: p1M.ID}); err != nil {
		t.Fatalf("monopolist luxury tax roll: %v", err)
	}
	if p1M.Status != engine.PlayerBankrupt {
		t.Fatalf("expected P1 BANKRUPT in Monopolist mode, got %s", p1M.Status)
	}
	if mM.Status != engine.StatusFinished {
		t.Fatalf("expected P2 to win immediately when only 1 solvent player remains, got %s", mM.Status)
	}
}

func TestAuction_Mortgage_And_Speculation(t *testing.T) {
	eng, m, p1, p2 := setupTwoPlayerMatch(t, engine.ModeAntiMonopolist, [][2]int{
		{3, 5}, // P1: 40 -> 8 (Bolsa de Especulação)
		{3, 4}, // Speculation bet roll: 3 + 4 = 7 -> WIN (+$20!)
	})

	// P1 lands on Casa 8 ($50), declines purchase -> P2 bids $30, P1 passes -> P2 wins Casa 8!
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	if m.TurnPhase != engine.PhaseAwaitingDecision {
		t.Fatalf("expected AWAITING_DECISION on Casa 8, got %s", m.TurnPhase)
	}
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: p1.ID})
	if m.TurnPhase != engine.PhaseAuctionInProgress {
		t.Fatalf("expected AUCTION_IN_PROGRESS, got %s", m.TurnPhase)
	}
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdPlaceBid, PlayerID: p2.ID, BidDollars: 30}); err != nil {
		t.Fatalf("p2 bid: %v", err)
	}
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdPassAuction, PlayerID: p1.ID}); err != nil {
		t.Fatalf("p1 pass auction: %v", err)
	}

	asset8 := m.FindAssetByNode(8)
	if asset8.OwnerPlayerID == nil || *asset8.OwnerPlayerID != p2.ID {
		t.Fatalf("expected P2 to win Casa 8 in auction")
	}
	if p2.Balance != board.Dollars(70) {
		t.Fatalf("expected P2 balance $70 after $30 bid, got %s", p2.Balance.FormatBRLStyle())
	}

	// Still on Casa 8 in MANAGEMENT_PHASE, P1 bets on Speculation and rolls 7 -> +$20!
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdSpeculateBet, PlayerID: p1.ID}); err != nil {
		t.Fatalf("speculate bet: %v", err)
	}
	if p1.Balance != board.Dollars(120) {
		t.Fatalf("expected P1 balance $120 after winning speculation, got %s", p1.Balance.FormatBRLStyle())
	}

	// End P1 turn -> P2 mortgages and unmortgages Casa 8 ($50 -> $25 loan -> $27.50 payoff)
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})
	// Move P2 to management phase
	m.TurnPhase = engine.PhaseManagement
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdMortgageAsset, PlayerID: p2.ID, BoardIndex: 8}); err != nil {
		t.Fatalf("mortgage: %v", err)
	}
	if p2.Balance != board.Dollars(95) || !asset8.IsMortgaged {
		t.Fatalf("expected $95 balance after $25 mortgage loan, got %s", p2.Balance.FormatBRLStyle())
	}
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdUnmortgageAsset, PlayerID: p2.ID, BoardIndex: 8}); err != nil {
		t.Fatalf("unmortgage: %v", err)
	}
	// $95 - $27.50 = $67.50 (6750 cents)
	if p2.Balance != 67_50 || asset8.IsMortgaged {
		t.Fatalf("expected $67.50 after $27.50 unmortgage payoff, got %s", p2.Balance.FormatBRLStyle())
	}
}

func TestActionCards_JailCard_And_ThreeDoublesToJail(t *testing.T) {
	eng, m, p1, _ := setupTwoPlayerMatch(t, engine.ModeAntiMonopolist, [][2]int{
		{1, 1}, // Doubles #1: 20 -> 22 (Sorte ou Revés -> C06 Habeas Corpus!)
		{2, 2}, // Doubles #2: 22 -> 26 (Fairhope Ave)
		{3, 3}, // Doubles #3: sent to Jail (Casa 10)!
	})
	p1.Position = 20
	m.DeckOrder = []string{"C06", "C07"}
	m.DeckCursor = 0

	// Roll 1: lands on 22, draws C06 (Habeas Corpus)
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID}); err != nil {
		t.Fatalf("roll 1: %v", err)
	}
	if len(p1.Inventory) != 1 || p1.Inventory[0].ItemType != board.ItemGetOutOfJailCard {
		t.Fatalf("expected GET_OUT_OF_JAIL_CARD in inventory, got %+v", p1.Inventory)
	}
	// End turn -> extra roll from doubles #1!
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})
	if m.CurrentPlayer().ID != p1.ID {
		t.Fatalf("expected extra turn after doubles #1")
	}

	// Roll 2: lands on 26, buys Fairhope Ave ($75)
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdBuyAsset, PlayerID: p1.ID})
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})

	// Roll 3: 3rd consecutive doubles -> straight to Jail (Casa 10)!
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdRollDice, PlayerID: p1.ID})
	if p1.Status != engine.PlayerInJail || p1.Position != 10 {
		t.Fatalf("expected P1 in Jail after 3 doubles, got status=%s pos=%d", p1.Status, p1.Position)
	}
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p1.ID})

	// Advance P2 quickly so P1 can use Habeas Corpus card!
	p2 := m.CurrentPlayer()
	m.TurnPhase = engine.PhaseManagement
	_, _ = eng.Execute(m, engine.Command{Type: engine.CmdEndTurn, PlayerID: p2.ID})

	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdUseJailCard, PlayerID: p1.ID}); err != nil {
		t.Fatalf("use jail card: %v", err)
	}
	if p1.Status != engine.PlayerActive || len(p1.Inventory) != 0 {
		t.Fatalf("expected P1 released via Habeas Corpus card, got status=%s inv=%d", p1.Status, len(p1.Inventory))
	}
}

