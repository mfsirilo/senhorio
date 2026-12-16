package engine

import "github.com/marcos/ojogodosenhorio/internal/domain/board"

// turnIsIdle reports whether ending the turn is all that is left to the current player. Mortgaging and selling
// improvements do not count: they are almost always possible and only matter to someone who needs the money.
func turnIsIdle(m *MatchState) bool {
	if m.Status != StatusInProgress || m.PendingAssetIndex != 0 || (m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseAwaitingDecision) {
		return false
	}
	p := m.CurrentPlayer()
	if p == nil || p.IsOut() {
		return false
	}
	if _, adjacent := board.AdjacentSectorForPosition(p.Position); adjacent && !m.WorkedThisTurn && p.Status == PlayerActive {
		return false
	}
	if p.Position == 8 && !m.SpeculatedThisTurn && p.Balance >= board.SpeculationAnte {
		return false
	}
	if _, _, err := checkBuySector(m, p, ""); err == nil {
		return false
	}
	for _, a := range m.Assets {
		if a.OwnerPlayerID == nil || *a.OwnerPlayerID != p.ID {
			continue
		}
		if _, _, err := checkBuild(m, p, a.BoardIndex); err == nil {
			return false
		}
		if a.IsMortgaged {
			if spec, err := board.GetNode(a.BoardIndex); err == nil && p.Balance >= mortgagePayoff(spec) {
				return false
			}
		}
	}
	return true
}

func mortgagePayoff(spec board.BoardNodeSpec) board.Money {
	loan := spec.PurchasePrice * board.MortgageRatePercent / 100
	return loan + loan*board.UnmortgageInterestPercent/100
}
