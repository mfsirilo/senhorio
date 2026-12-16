package repository

import (
	"context"
	"time"

	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

type UserAccount struct {
	ID           string    `json:"id"`
	Handle       string    `json:"handle"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	PawnColor    string    `json:"pawn_color"`
	CreatedAt    time.Time `json:"created_at"`
}

type MatchSummary struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	GameMode     engine.GameMode    `json:"game_mode"`
	Status       engine.MatchStatus `json:"status"`
	CurrentTurn  int                `json:"current_turn"`
	PlayersCount int                `json:"players_count"`
	MaxPlayers   int                `json:"max_players"`
	InviteCode   string             `json:"invite_code,omitempty"`
	IsPrivate    bool               `json:"is_private"`
	CreatedAt    time.Time          `json:"created_at"`
}

// MatchRepository defines transactional persistence for O Jogo do Senhorio.
type MatchRepository interface {
	// User Authentication & Profiles
	CreateUser(ctx context.Context, user *UserAccount) error
	GetUserByIdentifier(ctx context.Context, identifier string) (*UserAccount, error)
	GetUserByID(ctx context.Context, userID string) (*UserAccount, error)
	CountUsers(ctx context.Context) (int, error)

	// Match & Lobby Operations
	CreateMatch(ctx context.Context, match *engine.MatchState, initTxs []ledger.Transaction) error
	GetMatch(ctx context.Context, matchID string) (*engine.MatchState, error)
	GetMatchByInviteCode(ctx context.Context, inviteCode string) (*engine.MatchState, error)
	FindOpenMatchmakingRoom(ctx context.Context, mode engine.GameMode) (*engine.MatchState, error)
	ListMatches(ctx context.Context) ([]MatchSummary, error)
	UpdateMatchAtomic(
		ctx context.Context,
		matchID string,
		fn func(state *engine.MatchState) (engine.TransitionResult, error),
	) (*engine.MatchState, engine.TransitionResult, error)
	ListLedgerTransactions(ctx context.Context, matchID string, limit int) ([]ledger.Transaction, error)
	ListEvents(ctx context.Context, matchID string, limit int) ([]engine.GameEvent, error)
}
