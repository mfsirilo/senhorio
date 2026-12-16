package actor

import (
	"context"
	"sync"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository"
)

// BroadcastEnvelope is pushed to all connected WebSocket subscribers of a match.
type BroadcastEnvelope struct {
	Kind         string               `json:"kind"` // "STATE_UPDATE"
	Match        *engine.MatchState   `json:"match"`
	Events       []engine.GameEvent   `json:"events,omitempty"`
	Transactions []ledger.Transaction `json:"transactions,omitempty"`
}

type actorRequest struct {
	ctx  context.Context
	fn   func(m *engine.MatchState) (engine.TransitionResult, error)
	resp chan actorResponse
}

type actorResponse struct {
	state *engine.MatchState
	res   engine.TransitionResult
	err   error
}

// MatchActor serializes every state mutation for a single match_id via Go channels
// and fans out resulting events + snapshots to WebSocket subscribers.
type MatchActor struct {
	matchID string
	repo    repository.MatchRepository
	inbox   chan actorRequest
	stopCh  chan struct{}

	subMu       sync.RWMutex
	subscribers map[chan BroadcastEnvelope]struct{}
}

func newMatchActor(matchID string, repo repository.MatchRepository) *MatchActor {
	a := &MatchActor{
		matchID:     matchID,
		repo:        repo,
		inbox:       make(chan actorRequest, 64),
		stopCh:      make(chan struct{}),
		subscribers: make(map[chan BroadcastEnvelope]struct{}),
	}
	go a.loop()
	return a
}

func (a *MatchActor) loop() {
	for {
		select {
		case <-a.stopCh:
			return
		case req := <-a.inbox:
			ctx, cancel := context.WithTimeout(req.ctx, 10*time.Second)
			state, res, err := a.repo.UpdateMatchAtomic(ctx, a.matchID, req.fn)
			cancel()

			req.resp <- actorResponse{state: state, res: res, err: err}
			if err == nil && state != nil {
				a.Broadcast(BroadcastEnvelope{
					Kind:         "STATE_UPDATE",
					Match:        state,
					Events:       res.Events,
					Transactions: res.Transactions,
				})
			}
		}
	}
}

func (a *MatchActor) Submit(
	ctx context.Context,
	fn func(m *engine.MatchState) (engine.TransitionResult, error),
) (*engine.MatchState, engine.TransitionResult, error) {
	respCh := make(chan actorResponse, 1)
	req := actorRequest{
		ctx:  ctx,
		fn:   fn,
		resp: respCh,
	}
	select {
	case a.inbox <- req:
	case <-ctx.Done():
		return nil, engine.TransitionResult{}, ctx.Err()
	}

	select {
	case out := <-respCh:
		return out.state, out.res, out.err
	case <-ctx.Done():
		return nil, engine.TransitionResult{}, ctx.Err()
	}
}

func (a *MatchActor) Subscribe() chan BroadcastEnvelope {
	ch := make(chan BroadcastEnvelope, 32)
	a.subMu.Lock()
	a.subscribers[ch] = struct{}{}
	a.subMu.Unlock()
	return ch
}

func (a *MatchActor) Unsubscribe(ch chan BroadcastEnvelope) {
	a.subMu.Lock()
	delete(a.subscribers, ch)
	close(ch)
	a.subMu.Unlock()
}

func (a *MatchActor) Broadcast(env BroadcastEnvelope) {
	a.subMu.RLock()
	defer a.subMu.RUnlock()
	for ch := range a.subscribers {
		select {
		case ch <- env:
		default:
			// Drop oldest if slow client buffer is full
		}
	}
}

// Manager coordinates lazy-spawned MatchActors per match_id.
type Manager struct {
	mu     sync.Mutex
	repo   repository.MatchRepository
	eng    *engine.Engine
	actors map[string]*MatchActor
}

func NewManager(repo repository.MatchRepository, eng *engine.Engine) *Manager {
	return &Manager{
		repo:   repo,
		eng:    eng,
		actors: make(map[string]*MatchActor),
	}
}

func (m *Manager) GetActor(matchID string) *MatchActor {
	m.mu.Lock()
	defer m.mu.Unlock()
	act, ok := m.actors[matchID]
	if !ok {
		act = newMatchActor(matchID, m.repo)
		m.actors[matchID] = act
	}
	return act
}

// JoinMatch seats a player controlled by the account userID.
func (m *Manager) JoinMatch(ctx context.Context, matchID string, userID string, userName string, color string) (*engine.MatchState, *engine.Player, error) {
	var createdPlayer *engine.Player
	act := m.GetActor(matchID)
	st, _, err := act.Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		p, tx, err := state.AddPlayerForUser(userID, userName, color)
		if err != nil {
			return engine.TransitionResult{}, err
		}
		createdPlayer = p
		var txs []ledger.Transaction
		if tx.ID != "" {
			state.Version++
			txs = append(txs, tx)
		}
		return engine.TransitionResult{
			Transactions: txs,
		}, nil
	})
	return st, createdPlayer, err
}

func (m *Manager) ActiveConnectionsCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, a := range m.actors {
		a.subMu.RLock()
		total += len(a.subscribers)
		a.subMu.RUnlock()
	}
	return total
}

// StartMatch starts the match on behalf of an account that must hold a seat in it.
func (m *Manager) StartMatch(ctx context.Context, matchID string, userID string) (*engine.MatchState, engine.TransitionResult, error) {
	act := m.GetActor(matchID)
	return act.Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		if !state.UserIsSeated(userID) {
			return engine.TransitionResult{}, engine.ErrNotSeated
		}
		return m.eng.StartMatch(state)
	})
}

// LeaveMatch frees every seat held by the account in a match that has not started yet.
func (m *Manager) LeaveMatch(ctx context.Context, matchID string, userID string) (*engine.MatchState, error) {
	act := m.GetActor(matchID)
	st, _, err := act.Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		return state.RemoveUser(userID)
	})
	return st, err
}

// DispatchCommand executes a command only if the account userID controls cmd.PlayerID.
func (m *Manager) DispatchCommand(ctx context.Context, matchID string, userID string, cmd engine.Command) (*engine.MatchState, engine.TransitionResult, error) {
	act := m.GetActor(matchID)
	return act.Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		if !state.UserControls(userID, cmd.PlayerID) {
			return engine.TransitionResult{}, engine.ErrNotYourPlayer
		}
		return m.eng.Execute(state, cmd)
	})
}
