package engine

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

// AuctionResponseTime is how long players have to answer the opening of an auction or the latest bid.
const AuctionResponseTime = 13 * time.Second

// ErrAuctionNotExpired means there is no auction whose time is over.
var ErrAuctionNotExpired = errors.New("nenhum leilão com prazo esgotado")

func auctionDeadline() time.Time { return time.Now().UTC().Add(AuctionResponseTime) }

// OpenAuctionDeadline returns when the open auction stops waiting for an answer, or false without one.
func OpenAuctionDeadline(m *MatchState) (time.Time, bool) {
	if m.Status != StatusInProgress || m.TurnPhase != PhaseAuctionInProgress || m.ActiveAuction == nil {
		return time.Time{}, false
	}
	return m.ActiveAuction.ExpiresAt, true
}

// ExpireAuction passes for everyone who did not answer in time, which closes the auction.
func (e *Engine) ExpireAuction(m *MatchState, now time.Time) (TransitionResult, error) {
	deadline, open := OpenAuctionDeadline(m)
	if !open || now.Before(deadline) {
		return TransitionResult{}, ErrAuctionNotExpired
	}
	auc := m.ActiveAuction
	var events []GameEvent
	for _, p := range activePlayers(m) {
		leads := auc.HighestBidderID != nil && *auc.HighestBidderID == p.ID
		if leads || slices.Contains(auc.PassedPlayerIDs, p.ID) {
			continue
		}
		auc.PassedPlayerIDs = append(auc.PassedPlayerIDs, p.ID)
		events = append(events, NewGameEvent(m.ID, EvtAuctionTimedOut, map[string]any{
			"auction_id":  auc.ID,
			"board_index": auc.BoardIndex,
			"player_id":   p.ID,
			"player_name": p.UserName,
		}))
	}
	return finishAuctionStep(m, ledger.NewBookkeeper(m.ID, m.CurrentTurn), events)
}

// MarshalJSON adds the time left, so the countdown on screen does not depend on the clock of each device.
func (a AuctionState) MarshalJSON() ([]byte, error) {
	type plain AuctionState
	return json.Marshal(struct {
		plain
		ExpiresInMS int64 `json:"expires_in_ms"`
	}{plain(a), max(0, time.Until(a.ExpiresAt).Milliseconds())})
}
