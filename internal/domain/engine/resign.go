package engine

import (
	"fmt"
	"slices"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

// activePlayers returns the players still disputing the match, in table order.
func activePlayers(m *MatchState) []*Player {
	var out []*Player
	for _, p := range m.Players {
		if !p.IsOut() {
			out = append(out, p)
		}
	}
	return out
}

// returnHoldingsToBank frees everything the player owned, without improvements or mortgages, for new purchase.
func returnHoldingsToBank(m *MatchState, playerID string) {
	for _, a := range m.Assets {
		if a.OwnerPlayerID != nil && *a.OwnerPlayerID == playerID {
			a.OwnerPlayerID = nil
			a.ImprovementsCount = 0
			a.IsMortgaged = false
		}
	}
	for _, s := range m.LaborSectors {
		if s.OwnerPlayerID != nil && *s.OwnerPlayerID == playerID {
			s.OwnerPlayerID = nil
		}
	}
}

// skipTurnIfCurrentIsOut advances the turn when its player left the match. While an auction is open the turn
// waits for it to close.
func skipTurnIfCurrentIsOut(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy) ([]GameEvent, error) {
	curr := m.CurrentPlayer()
	if curr == nil || !curr.IsOut() || m.TurnPhase == PhaseAuctionInProgress || len(activePlayers(m)) == 0 {
		return nil, nil
	}
	return advanceTurn(m, bk, strat)
}

// handleResign takes the player out of the match for good: money goes to the Treasury (or the Bank in
// Monopolist mode), holdings go back to the Bank and the others play on while at least two remain.
func (e *Engine) handleResign(m *MatchState, player *Player) (TransitionResult, error) {
	bk := ledger.NewBookkeeper(m.ID, m.CurrentTurn)
	strat := StrategyForMode(m.GameMode)

	var err error
	if player.Balance > 0 {
		destType, destID, destBalance := necessityRecipient(m)
		_, err = bk.RecordTransfer(
			ledger.AccountPlayer, player.ID, &player.Balance,
			destType, destID, destBalance,
			player.Balance,
			ledger.TxResignation,
			fmt.Sprintf("Saldo entregue por %s ao desistir da partida", player.UserName),
		)
	} else if player.Balance < 0 {
		_, err = bk.RecordTransfer(
			ledger.AccountBank, ledger.SystemBankID, nil,
			ledger.AccountPlayer, player.ID, &player.Balance,
			-player.Balance,
			ledger.TxResignation,
			fmt.Sprintf("Dívida de %s assumida pelo Banco na desistência", player.UserName),
		)
	}
	if err != nil {
		return TransitionResult{}, err
	}

	returnHoldingsToBank(m, player.ID)
	player.Status = PlayerResigned
	player.Inventory = []InventoryItem{}
	player.JailTurns = 0
	player.ConsecutiveDoubles = 0
	player.SkipNextTurn = false

	events := []GameEvent{NewGameEvent(m.ID, EvtPlayerResigned, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
	})}

	remaining := activePlayers(m)
	if len(remaining) <= 1 {
		// Monopolista: quem sobrou vence (CheckVictory). Georgista: a vitória é coletiva, então não há vencedor.
		if m.GameMode == ModeAntiMonopolist || len(remaining) == 0 {
			summary := "Mesa encerrada sem vencedor: não restaram jogadores suficientes para a prosperidade coletiva."
			events = append(events, finishMatch(m, summary, map[string]any{
				"mode":         m.GameMode,
				"victory_type": "ABANDONED",
				"summary":      summary,
			}))
		}
		return finishTransition(m, bk, strat, events), nil
	}

	if auc := m.ActiveAuction; m.TurnPhase == PhaseAuctionInProgress && auc != nil {
		if auc.HighestBidderID != nil && *auc.HighestBidderID == player.ID {
			// O maior lance cai: quem já tinha passado pode disputar de novo
			auc.HighestBid = 0
			auc.HighestBidderID = nil
			auc.PassedPlayerIDs = []string{}
			auc.ExpiresAt = auctionDeadline()
		} else {
			auc.PassedPlayerIDs = slices.DeleteFunc(auc.PassedPlayerIDs, func(id string) bool { return id == player.ID })
		}
		evs, err := settleAuctionIfDone(m, bk)
		if err != nil {
			return TransitionResult{}, err
		}
		events = append(events, evs...)
	}

	evs, err := skipTurnIfCurrentIsOut(m, bk, strat)
	if err != nil {
		return TransitionResult{}, err
	}
	return finishTransition(m, bk, strat, append(events, evs...)), nil
}

// RemoveUser frees all seats of the account in a room that has not started.
func (m *MatchState) RemoveUser(userID string) (TransitionResult, error) {
	if m.Status != StatusWaiting {
		return TransitionResult{}, ErrLeaveOnlyWaiting
	}
	if !m.UserIsSeated(userID) {
		return TransitionResult{}, ErrNotSeated
	}
	return m.removeSeats(func(p *Player) bool { return p.UserID == userID })
}

// RemoveBot frees the seat of a virtual player in a room that has not started.
func (m *MatchState) RemoveBot(playerID string) (TransitionResult, error) {
	if m.Status != StatusWaiting {
		return TransitionResult{}, ErrMatchAlreadyStarted
	}
	if p := m.FindPlayer(playerID); p == nil || !p.IsBot {
		return TransitionResult{}, ErrNotABot
	}
	return m.removeSeats(func(p *Player) bool { return p.ID == playerID })
}

// removeSeats renumbers who stays. A room without people is emptied and closed, so that matchmaking does not
// hand it out again.
func (m *MatchState) removeSeats(leaves func(*Player) bool) (TransitionResult, error) {
	peopleStay := slices.ContainsFunc(m.Players, func(p *Player) bool { return !p.IsBot && !leaves(p) })
	bk := ledger.NewBookkeeper(m.ID, m.CurrentTurn)
	staying := []*Player{}
	for _, p := range m.Players {
		if peopleStay && !leaves(p) {
			staying = append(staying, p)
			p.TurnOrder = len(staying)
			continue
		}
		if _, err := bk.RecordTransfer(
			ledger.AccountPlayer, p.ID, &p.Balance,
			ledger.AccountBank, ledger.SystemBankID, nil,
			p.Balance,
			ledger.TxResignation,
			fmt.Sprintf("Dotação inicial devolvida por %s ao sair da mesa", p.UserName),
		); err != nil {
			return TransitionResult{}, err
		}
	}
	m.Players = staying
	if !peopleStay {
		m.Status = StatusFinished
		m.TurnPhase = PhaseGameOver
		m.WinnerSummary = "Sala fechada: todos saíram antes do início."
	}
	m.Version++
	m.UpdatedAt = time.Now().UTC()
	m.SyncDerivedFields()
	return TransitionResult{Transactions: bk.Entries}, nil
}
