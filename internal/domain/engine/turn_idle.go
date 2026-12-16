package engine

import (
	"errors"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
)

// IdleTurnTime is how long a turn with nothing left to do may stay open. The screen normally ends it sooner;
// this limit covers a player who asked to wait, left the page in the background or lost the connection.
const IdleTurnTime = 20 * time.Second

// ErrTurnNotIdle means the turn is not waiting only to be ended.
var ErrTurnNotIdle = errors.New("o turno ainda tem ações possíveis")

// WaitsForIdlePerson tells whether the match is stopped only because a person has not ended the turn.
func WaitsForIdlePerson(m *MatchState) bool {
	return turnIsIdle(m) && !m.CurrentPlayer().IsBot
}

// EndIdleTurn ends the turn of a person who has nothing left to do.
func (e *Engine) EndIdleTurn(m *MatchState) (TransitionResult, error) {
	if !WaitsForIdlePerson(m) {
		return TransitionResult{}, ErrTurnNotIdle
	}
	return e.Execute(m, Command{Type: CmdEndTurn, PlayerID: m.CurrentPlayer().ID})
}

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
