package actor

import (
	"context"
	"errors"
	"log"
	"math/rand"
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
	matchID  string
	repo     repository.MatchRepository
	eng      *engine.Engine
	botDelay func(engine.TransitionResult) time.Duration
	idleTime time.Duration
	inbox    chan actorRequest
	stopCh   chan struct{}

	subMu       sync.RWMutex
	subscribers map[chan BroadcastEnvelope]struct{}
}

func newMatchActor(matchID string, repo repository.MatchRepository, eng *engine.Engine, botDelay func(engine.TransitionResult) time.Duration, idleTime time.Duration) *MatchActor {
	a := &MatchActor{
		matchID:     matchID,
		repo:        repo,
		eng:         eng,
		botDelay:    botDelay,
		idleTime:    idleTime,
		inbox:       make(chan actorRequest, 64),
		stopCh:      make(chan struct{}),
		subscribers: make(map[chan BroadcastEnvelope]struct{}),
	}
	go a.loop()
	return a
}

const maxBotFailures = 5

// auctionGrace lets a bid sent in the last instant arrive before the auction closes.
const auctionGrace = 500 * time.Millisecond

var errNoBotTurn = errors.New("nenhum jogador virtual para agir")

func (a *MatchActor) loop() {
	// botWake fires when a virtual player must act; nil while the match waits for a person
	var botWake <-chan time.Time
	botFailures := 0
	// auctionWake fires when the time to answer the open auction is over
	var auctionWake <-chan time.Time
	// idleWake fires when a person did not end a turn with nothing left to do
	var idleWake <-chan time.Time
	schedule := func(state *engine.MatchState, res engine.TransitionResult) {
		botWake = nil
		botFailures = 0
		auctionWake = nil
		idleWake = nil
		if engine.WaitsForIdlePerson(state) {
			idleWake = time.After(a.idleTime)
		}
		if deadline, open := engine.OpenAuctionDeadline(state); open {
			auctionWake = time.After(time.Until(deadline) + auctionGrace)
		}
		if engine.BotToAct(state) != nil {
			botWake = time.After(a.botDelay(res))
		}
	}

	// timeout applies what the server does when people take too long
	timeout := func(fn func(*engine.MatchState) (engine.TransitionResult, error)) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		state, res, err := a.repo.UpdateMatchAtomic(ctx, a.matchID, fn)
		if err != nil {
			return err
		}
		schedule(state, res)
		a.Broadcast(BroadcastEnvelope{Kind: "STATE_UPDATE", Match: state, Events: res.Events, Transactions: res.Transactions})
		return nil
	}

	// The server may have restarted in the middle of a bot's turn
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if state, err := a.repo.GetMatch(ctx, a.matchID); err == nil && state != nil {
		schedule(state, engine.TransitionResult{})
	}
	cancel()

	for {
		select {
		case <-a.stopCh:
			return
		case <-botWake:
			state, res, err := a.playBot(botFailures > 0)
			if err == nil {
				schedule(state, res)
				a.Broadcast(BroadcastEnvelope{Kind: "STATE_UPDATE", Match: state, Events: res.Events, Transactions: res.Transactions})
				continue
			}
			botWake = nil
			if errors.Is(err, errNoBotTurn) {
				continue
			}
			botFailures++
			log.Printf("partida %s: jogador virtual falhou (%d/%d): %v", a.matchID, botFailures, maxBotFailures, err)
			if botFailures < maxBotFailures {
				botWake = time.After(time.Duration(botFailures) * 2 * time.Second)
			}
		case <-auctionWake:
			auctionWake = nil
			err := timeout(func(m *engine.MatchState) (engine.TransitionResult, error) { return a.eng.ExpireAuction(m, time.Now()) })
			if err != nil && !errors.Is(err, engine.ErrAuctionNotExpired) {
				log.Printf("partida %s: falha ao encerrar o leilão: %v", a.matchID, err)
				auctionWake = time.After(5 * time.Second)
			}
		case <-idleWake:
			idleWake = nil
			if err := timeout(a.eng.EndIdleTurn); err != nil && !errors.Is(err, engine.ErrTurnNotIdle) {
				log.Printf("partida %s: falha ao encerrar o turno parado: %v", a.matchID, err)
				idleWake = time.After(5 * time.Second)
			}
		case req := <-a.inbox:
			ctx, cancel := context.WithTimeout(req.ctx, 10*time.Second)
			state, res, err := a.repo.UpdateMatchAtomic(ctx, a.matchID, req.fn)
			cancel()

			req.resp <- actorResponse{state: state, res: res, err: err}
			if err == nil && state != nil {
				schedule(state, res)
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

// playBot runs one command of the virtual player the match is waiting for.
func (a *MatchActor) playBot(fallback bool) (*engine.MatchState, engine.TransitionResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.repo.UpdateMatchAtomic(ctx, a.matchID, func(m *engine.MatchState) (engine.TransitionResult, error) {
		bot := engine.BotToAct(m)
		if bot == nil {
			return engine.TransitionResult{}, errNoBotTurn
		}
		if fallback {
			return a.eng.Execute(m, engine.BotFallback(m, bot))
		}
		return a.eng.Execute(m, a.eng.BotCommand(m, bot))
	})
}

// defaultBotDelay gives people time to follow: 1 to 2 seconds, or longer while the dice and the pawn are moving.
func defaultBotDelay(last engine.TransitionResult) time.Duration {
	delay := time.Second + time.Duration(rand.Intn(1000))*time.Millisecond
	for _, ev := range last.Events {
		if ev.Type == engine.EvtDiceRolled {
			delay += 2500 * time.Millisecond
		}
	}
	return delay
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

	// BotDelay is the pause before each action of a virtual player. Change it only before the first match is used.
	BotDelay func(last engine.TransitionResult) time.Duration
	// IdleTurnTime is the limit for a person to end a turn with nothing left to do. Same restriction as BotDelay.
	IdleTurnTime time.Duration
}

func NewManager(repo repository.MatchRepository, eng *engine.Engine) *Manager {
	return &Manager{
		repo:   repo,
		eng:    eng,
		actors: make(map[string]*MatchActor),

		BotDelay:     defaultBotDelay,
		IdleTurnTime: engine.IdleTurnTime,
	}
}

func (m *Manager) GetActor(matchID string) *MatchActor {
	m.mu.Lock()
	defer m.mu.Unlock()
	act, ok := m.actors[matchID]
	if !ok {
		act = newMatchActor(matchID, m.repo, m.eng, m.BotDelay, m.IdleTurnTime)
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

// AddBot seats a virtual player at the request of an account that holds a seat in the match.
func (m *Manager) AddBot(ctx context.Context, matchID string, userID string) (*engine.MatchState, error) {
	st, _, err := m.GetActor(matchID).Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		if !state.UserIsSeated(userID) {
			return engine.TransitionResult{}, engine.ErrNotSeated
		}
		_, tx, err := state.AddBot()
		if err != nil {
			return engine.TransitionResult{}, err
		}
		state.Version++
		return engine.TransitionResult{Transactions: []ledger.Transaction{tx}}, nil
	})
	return st, err
}

// RemoveBot frees the seat of a virtual player before the match starts.
func (m *Manager) RemoveBot(ctx context.Context, matchID string, userID string, playerID string) (*engine.MatchState, error) {
	st, _, err := m.GetActor(matchID).Submit(ctx, func(state *engine.MatchState) (engine.TransitionResult, error) {
		if !state.UserIsSeated(userID) {
			return engine.TransitionResult{}, engine.ErrNotSeated
		}
		return state.RemoveBot(playerID)
	})
	return st, err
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
