package engine

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

// Virtual players follow fixed rules. They send the same commands as everybody else, so no game rule lives here:
// this file only decides what a bot wants to do, and Execute decides whether it can.

var botNames = []string{"Robô Lizzie", "Robô George", "Robô Ada", "Robô Turing", "Robô Grace"}

const (
	botMinReserve board.Money = 30_00  // Dinheiro que o bot não gasta por vontade própria
	botMaxReserve board.Money = 200_00 // Teto da reserva, mesmo com aluguéis altos na mesa
	botTightFloor board.Money = 10_00  // Reserva aceita para avançar em um grupo
)

// AddBot seats a virtual player in a room that has not started.
func (m *MatchState) AddBot() (*Player, ledger.Transaction, error) {
	taken := func(name string) bool {
		return slices.ContainsFunc(m.Players, func(p *Player) bool { return strings.EqualFold(p.UserName, name) })
	}
	name := ""
	for _, n := range botNames {
		if !taken(n) {
			name = n
			break
		}
	}
	for i := 1; name == ""; i++ {
		if n := fmt.Sprintf("Robô %d", i); !taken(n) {
			name = n
		}
	}
	p, tx, err := m.AddPlayerForUser("", name, "")
	if err != nil {
		return nil, tx, err
	}
	p.IsBot = true
	return p, tx, nil
}

// BotToAct returns the virtual player the match is waiting for, or nil when it waits for a person.
func BotToAct(m *MatchState) *Player {
	if m.Status != StatusInProgress {
		return nil
	}
	if m.TurnPhase == PhaseAuctionInProgress {
		auc := m.ActiveAuction
		if auc == nil {
			return nil
		}
		for _, p := range activePlayers(m) {
			leads := auc.HighestBidderID != nil && *auc.HighestBidderID == p.ID
			if p.IsBot && !leads && !slices.Contains(auc.PassedPlayerIDs, p.ID) {
				return p
			}
		}
		return nil
	}
	if p := m.CurrentPlayer(); p != nil && p.IsBot && !p.IsOut() {
		return p
	}
	return nil
}

// BotCommand decides the next command of the virtual player p, which must come from BotToAct.
func (e *Engine) BotCommand(m *MatchState, p *Player) Command {
	cmd := func(t CommandType) Command { return Command{Type: t, PlayerID: p.ID} }
	reserve := botReserve(m, p.ID)

	switch m.TurnPhase {
	case PhaseAuctionInProgress:
		return botBid(m, p, reserve)

	case PhaseAwaitingRoll:
		if work := cmd(CmdWorkSector); !m.WorkedThisTurn && e.accepts(m, work) {
			return work
		}
		if card := cmd(CmdUseJailCard); p.Status == PlayerInJail && e.accepts(m, card) {
			return card
		}
		if p.Balance >= board.JailBailFee+reserve && e.accepts(m, cmd(CmdPayBail)) {
			return cmd(CmdPayBail)
		}
		return cmd(CmdRollDice)

	case PhaseDebtResolution:
		if c, ok := e.botRaiseCash(m, p); ok {
			return c
		}
		return cmd(CmdResolveInsolvency)

	case PhaseAwaitingDecision:
		if m.PendingAssetIndex != 0 {
			spec, err := board.GetNode(m.PendingAssetIndex)
			if err == nil && p.Balance-spec.PurchasePrice >= botFloorFor(m, p.ID, spec, reserve) {
				return cmd(CmdBuyAsset)
			}
			return cmd(CmdDeclineAsset)
		}
	}

	if work := cmd(CmdWorkSector); !m.WorkedThisTurn && e.accepts(m, work) {
		return work
	}
	if p.Balance >= board.SpeculationAnte+reserve && p.Position == 8 && !m.SpeculatedThisTurn {
		return cmd(CmdSpeculateBet)
	}
	if c, ok := botInvest(m, p, reserve); ok {
		return c
	}
	return cmd(CmdEndTurn)
}

// BotFallback is the plainest way out of the current phase, used if the chosen command is ever rejected.
func BotFallback(m *MatchState, p *Player) Command {
	t := CmdEndTurn
	switch {
	case m.TurnPhase == PhaseAuctionInProgress:
		t = CmdPassAuction
	case m.TurnPhase == PhaseAwaitingRoll:
		t = CmdRollDice
	case m.TurnPhase == PhaseDebtResolution:
		t = CmdResolveInsolvency
	case m.TurnPhase == PhaseAwaitingDecision && m.PendingAssetIndex != 0:
		t = CmdDeclineAsset
	}
	return Command{Type: t, PlayerID: p.ID}
}

// accepts tries a command that rolls no dice on a copy of the match.
func (e *Engine) accepts(m *MatchState, cmd Command) bool {
	raw, err := json.Marshal(m)
	if err != nil {
		return false
	}
	var trial MatchState
	if err := json.Unmarshal(raw, &trial); err != nil {
		return false
	}
	_, err = e.Execute(&trial, cmd)
	return err == nil
}

// botReserve is the highest rent an opponent can charge today, within fixed limits.
func botReserve(m *MatchState, playerID string) board.Money {
	strat := StrategyForMode(m.GameMode)
	reserve := botMinReserve
	for _, a := range m.Assets {
		if a.OwnerPlayerID == nil || *a.OwnerPlayerID == playerID {
			continue
		}
		if spec, err := board.GetNode(a.BoardIndex); err == nil {
			reserve = max(reserve, strat.CalculateNodeRent(m, spec, a).TotalCharge)
		}
	}
	return min(reserve, botMaxReserve)
}

// botFloorFor is the balance the bot wants to keep after buying spec: less when it advances a set already started.
func botFloorFor(m *MatchState, playerID string, spec board.BoardNodeSpec, reserve board.Money) board.Money {
	if botAdvancesSet(m, playerID, spec) {
		return botTightFloor
	}
	return reserve
}

func botAdvancesSet(m *MatchState, playerID string, spec board.BoardNodeSpec) bool {
	if spec.Type != board.NodeLandLot {
		return countOwnedConcessions(m, playerID, spec.Type) > 0
	}
	for _, idx := range board.GroupNodes(spec.Group) {
		if a := m.FindAssetByNode(idx); a != nil && a.OwnerPlayerID != nil && *a.OwnerPlayerID == playerID {
			return true
		}
	}
	return false
}

func botBid(m *MatchState, p *Player, reserve board.Money) Command {
	pass := Command{Type: CmdPassAuction, PlayerID: p.ID}
	spec, err := board.GetNode(m.ActiveAuction.BoardIndex)
	if err != nil {
		return pass
	}
	limit := spec.PurchasePrice
	if botAdvancesSet(m, p.ID, spec) {
		limit = limit * 130 / 100
	}
	limit = min(limit, p.Balance-botFloorFor(m, p.ID, spec, reserve))

	step := max(board.Money(5_00), spec.PurchasePrice/10/5_00*5_00) // múltiplos de $5
	bid := m.ActiveAuction.HighestBid + step
	if bid > limit {
		return pass
	}
	return Command{Type: CmdPlaceBid, PlayerID: p.ID, BidAmount: bid}
}

// botInvest spends what exceeds the reserve: redeems mortgages, builds and, when it pays off, buys the sector.
func botInvest(m *MatchState, p *Player, reserve board.Money) (Command, bool) {
	spare := p.Balance - reserve
	type option struct {
		cmd  Command
		rank board.Money
	}
	var redeem, build []option
	for _, a := range m.Assets {
		if a.OwnerPlayerID == nil || *a.OwnerPlayerID != p.ID {
			continue
		}
		spec, err := board.GetNode(a.BoardIndex)
		if err != nil {
			continue
		}
		switch {
		case a.IsMortgaged:
			if spare >= mortgagePayoff(spec) {
				redeem = append(redeem, option{Command{Type: CmdUnmortgageAsset, PlayerID: p.ID, BoardIndex: a.BoardIndex}, spec.PurchasePrice})
			}
		case spec.Type == board.NodeLandLot && spare >= spec.ImprovementCost:
			if _, _, err := checkBuild(m, p, a.BoardIndex); err != nil {
				continue
			}
			build = append(build, option{Command{Type: CmdBuildImprovement, PlayerID: p.ID, BoardIndex: a.BoardIndex}, spec.ImprovementBaseUnit})
		}
	}
	for _, list := range [][]option{redeem, build} {
		sort.SliceStable(list, func(i, j int) bool { return list[i].rank > list[j].rank })
		if len(list) > 0 {
			return list[0].cmd, true
		}
	}
	// No modo georgista a taxa do setor vai para o Tesouro: comprá-lo não dá renda
	if sector, ok := board.AdjacentSectorForPosition(p.Position); ok && m.GameMode == ModeMonopolist && spare >= sector.PurchasePrice {
		_, _, err := checkBuySector(m, p, "")
		return Command{Type: CmdBuySector, PlayerID: p.ID}, err == nil
	}
	return Command{}, false
}

// botRaiseCash mortgages the cheapest idle asset and, when there is none, sells the cheapest improvement.
func (e *Engine) botRaiseCash(m *MatchState, p *Player) (Command, bool) {
	var owned []*AssetState
	for _, a := range m.Assets {
		if a.OwnerPlayerID != nil && *a.OwnerPlayerID == p.ID {
			owned = append(owned, a)
		}
	}
	price := func(a *AssetState) board.Money {
		spec, _ := board.GetNode(a.BoardIndex)
		return spec.PurchasePrice
	}
	sort.SliceStable(owned, func(i, j int) bool { return price(owned[i]) < price(owned[j]) })
	for _, t := range []CommandType{CmdMortgageAsset, CmdSellImprovement} {
		for _, a := range owned {
			if c := (Command{Type: t, PlayerID: p.ID, BoardIndex: a.BoardIndex}); e.accepts(m, c) {
				return c, true
			}
		}
	}
	return Command{}, false
}
