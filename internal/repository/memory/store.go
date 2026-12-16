package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository"
)

type matchRecord struct {
	mu     sync.Mutex
	state  *engine.MatchState
	txs    []ledger.Transaction
	events []engine.GameEvent
	seq    int64
}

type Store struct {
	mu      sync.RWMutex
	matches map[string]*matchRecord
	users   map[string]*repository.UserAccount
}

func NewStore() *Store {
	return &Store{
		matches: make(map[string]*matchRecord),
		users:   make(map[string]*repository.UserAccount),
	}
}

func (s *Store) CreateUser(_ context.Context, user *repository.UserAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, u := range s.users {
		if strings.EqualFold(u.Handle, user.Handle) {
			return fmt.Errorf("este codinome já está em uso na rede")
		}
		if strings.EqualFold(u.Email, user.Email) {
			return fmt.Errorf("este e-mail já está cadastrado")
		}
	}
	cp := *user
	s.users[user.ID] = &cp
	return nil
}

func (s *Store) GetUserByIdentifier(_ context.Context, identifier string) (*repository.UserAccount, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	trimmed := strings.TrimSpace(identifier)
	for _, u := range s.users {
		if strings.EqualFold(u.Handle, trimmed) || strings.EqualFold(u.Email, trimmed) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("conta não encontrada")
}

func (s *Store) GetUserByID(_ context.Context, userID string) (*repository.UserAccount, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, fmt.Errorf("conta não encontrada")
	}
	cp := *u
	return &cp, nil
}

func (s *Store) CountUsers(_ context.Context) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users), nil
}

func cloneMatchState(m *engine.MatchState) (*engine.MatchState, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var copyState engine.MatchState
	if err := json.Unmarshal(raw, &copyState); err != nil {
		return nil, err
	}
	copyState.SyncDerivedFields()
	return &copyState, nil
}

func (s *Store) CreateMatch(_ context.Context, match *engine.MatchState, initTxs []ledger.Transaction) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cloned, err := cloneMatchState(match)
	if err != nil {
		return err
	}
	txCopy := make([]ledger.Transaction, len(initTxs))
	copy(txCopy, initTxs)
	cloned.RecentTransactions = txCopy

	s.matches[match.ID] = &matchRecord{
		state: cloned,
		txs:   txCopy,
	}
	return nil
}

func (s *Store) GetMatch(_ context.Context, matchID string) (*engine.MatchState, error) {
	s.mu.RLock()
	rec, ok := s.matches[matchID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("partida %s não encontrada", matchID)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return cloneMatchState(rec.state)
}

func (s *Store) GetMatchByInviteCode(_ context.Context, inviteCode string) (*engine.MatchState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	clean := strings.TrimSpace(strings.TrimPrefix(inviteCode, "#"))
	for _, rec := range s.matches {
		rec.mu.Lock()
		matched := strings.EqualFold(rec.state.InviteCode, clean) || strings.EqualFold(rec.state.ID, clean)
		var out *engine.MatchState
		var err error
		if matched {
			out, err = cloneMatchState(rec.state)
		}
		rec.mu.Unlock()
		if matched {
			return out, err
		}
	}
	return nil, fmt.Errorf("código de convite %s não encontrado", inviteCode)
}

func (s *Store) FindOpenMatchmakingRoom(_ context.Context, mode engine.GameMode) (*engine.MatchState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var candidates []*engine.MatchState
	for _, rec := range s.matches {
		rec.mu.Lock()
		st := rec.state
		maxP := st.MaxPlayers
		if maxP <= 0 {
			maxP = 4
		}
		if st.Status == engine.StatusWaiting && !st.IsPrivate && st.GameMode == mode && len(st.Players) < maxP {
			if cp, err := cloneMatchState(st); err == nil {
				candidates = append(candidates, cp)
			}
		}
		rec.mu.Unlock()
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].CreatedAt.Before(candidates[j].CreatedAt)
	})
	return candidates[0], nil
}

func (s *Store) ListMatches(_ context.Context) ([]repository.MatchSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]repository.MatchSummary, 0, len(s.matches))
	for _, rec := range s.matches {
		rec.mu.Lock()
		maxP := rec.state.MaxPlayers
		if maxP <= 0 {
			maxP = 4
		}
		out = append(out, repository.MatchSummary{
			ID:           rec.state.ID,
			Name:         rec.state.Name,
			GameMode:     rec.state.GameMode,
			Status:       rec.state.Status,
			CurrentTurn:  rec.state.CurrentTurn,
			PlayersCount: len(rec.state.Players),
			MaxPlayers:   maxP,
			InviteCode:   rec.state.InviteCode,
			IsPrivate:    rec.state.IsPrivate,
			CreatedAt:    rec.state.CreatedAt,
		})
		rec.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (s *Store) UpdateMatchAtomic(
	_ context.Context,
	matchID string,
	fn func(state *engine.MatchState) (engine.TransitionResult, error),
) (*engine.MatchState, engine.TransitionResult, error) {
	s.mu.RLock()
	rec, ok := s.matches[matchID]
	s.mu.RUnlock()
	if !ok {
		return nil, engine.TransitionResult{}, fmt.Errorf("partida %s não encontrada", matchID)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()

	working, err := cloneMatchState(rec.state)
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}

	res, err := fn(working)
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}

	for i := range res.Events {
		rec.seq++
		res.Events[i].SequenceID = rec.seq
	}
	rec.txs = append(rec.txs, res.Transactions...)
	rec.events = append(rec.events, res.Events...)

	if len(rec.txs) > 40 {
		working.RecentTransactions = rec.txs[len(rec.txs)-40:]
	} else {
		working.RecentTransactions = rec.txs
	}
	working.SyncDerivedFields()
	rec.state = working

	outState, err := cloneMatchState(rec.state)
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}
	return outState, res, nil
}

func (s *Store) ListLedgerTransactions(_ context.Context, matchID string, limit int) ([]ledger.Transaction, error) {
	s.mu.RLock()
	rec, ok := s.matches[matchID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("partida %s não encontrada", matchID)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()

	n := len(rec.txs)
	if limit <= 0 || limit > n {
		limit = n
	}
	start := n - limit
	out := make([]ledger.Transaction, limit)
	copy(out, rec.txs[start:])
	return out, nil
}

func (s *Store) ListEvents(_ context.Context, matchID string, limit int) ([]engine.GameEvent, error) {
	s.mu.RLock()
	rec, ok := s.matches[matchID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("partida %s não encontrada", matchID)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()

	n := len(rec.events)
	if limit <= 0 || limit > n {
		limit = n
	}
	start := n - limit
	out := make([]engine.GameEvent, limit)
	copy(out, rec.events[start:])
	return out, nil
}
