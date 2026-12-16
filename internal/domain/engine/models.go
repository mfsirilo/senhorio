package engine

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

type GameMode string

const (
	ModeAntiMonopolist GameMode = "ANTI_MONOPOLIST"
	ModeMonopolist     GameMode = "MONOPOLIST"
)

type MatchStatus string

const (
	StatusWaiting    MatchStatus = "WAITING"
	StatusInProgress MatchStatus = "IN_PROGRESS"
	StatusFinished   MatchStatus = "FINISHED"
)

type TurnPhase string

const (
	PhaseAwaitingRoll      TurnPhase = "AWAITING_ROLL"
	PhaseResolvingMovement TurnPhase = "RESOLVING_MOVEMENT"
	PhaseAwaitingDecision  TurnPhase = "AWAITING_DECISION"
	PhaseAuctionInProgress TurnPhase = "AUCTION_IN_PROGRESS"
	PhaseDebtResolution    TurnPhase = "DEBT_RESOLUTION"
	PhaseManagement        TurnPhase = "MANAGEMENT_PHASE"
	PhaseEndOfRoundHooks   TurnPhase = "END_OF_ROUND_HOOKS"
	PhaseGameOver          TurnPhase = "GAME_OVER"
)

type PlayerStatus string

const (
	PlayerActive      PlayerStatus = "ACTIVE"
	PlayerInJail      PlayerStatus = "IN_JAIL"
	PlayerInPoorhouse PlayerStatus = "IN_POORHOUSE"
	PlayerBankrupt    PlayerStatus = "BANKRUPT"
	PlayerResigned    PlayerStatus = "RESIGNED" // Desistiu: pode assistir, mas não volta a jogar
)

type CommandType string

const (
	CmdRollDice          CommandType = "CMD_ROLL_DICE"
	CmdWorkSector        CommandType = "CMD_WORK_SECTOR"
	CmdSpeculateBet      CommandType = "CMD_SPECULATE_BET"
	CmdBuyAsset          CommandType = "CMD_BUY_ASSET"
	CmdBuySector         CommandType = "CMD_BUY_SECTOR"
	CmdDeclineAsset      CommandType = "CMD_DECLINE_ASSET"
	CmdPlaceBid          CommandType = "CMD_PLACE_BID"
	CmdPassAuction       CommandType = "CMD_PASS_AUCTION"
	CmdBuildImprovement  CommandType = "CMD_BUILD_IMPROVEMENT"
	CmdSellImprovement   CommandType = "CMD_SELL_IMPROVEMENT"
	CmdMortgageAsset     CommandType = "CMD_MORTGAGE_ASSET"
	CmdUnmortgageAsset   CommandType = "CMD_UNMORTGAGE_ASSET"
	CmdPayBail           CommandType = "CMD_PAY_BAIL"
	CmdUseJailCard       CommandType = "CMD_USE_JAIL_CARD"
	CmdResolveInsolvency CommandType = "CMD_RESOLVE_INSOLVENCY"
	CmdEndTurn           CommandType = "CMD_END_TURN"
	CmdResign            CommandType = "CMD_RESIGN"
)

type EventType string

const (
	EvtMatchStarted            EventType = "EVT_MATCH_STARTED"
	EvtDiceRolled              EventType = "EVT_DICE_ROLLED"
	EvtLaborCompleted          EventType = "EVT_LABOR_COMPLETED"
	EvtSpeculationResolved     EventType = "EVT_SPECULATION_RESOLVED"
	EvtAssetPurchased          EventType = "EVT_ASSET_PURCHASED"
	EvtAuctionStarted          EventType = "EVT_AUCTION_STARTED"
	EvtAuctionBidPlaced        EventType = "EVT_AUCTION_BID_PLACED"
	EvtAuctionTimedOut         EventType = "EVT_AUCTION_TIMED_OUT"
	EvtAuctionClosed           EventType = "EVT_AUCTION_CLOSED"
	EvtRentSplitPaid           EventType = "EVT_RENT_SPLIT_PAID"
	EvtImprovementChanged      EventType = "EVT_IMPROVEMENT_CHANGED"
	EvtMortgageChanged         EventType = "EVT_MORTGAGE_CHANGED"
	EvtSentToPoorhouse         EventType = "EVT_SENT_TO_POORHOUSE"
	EvtPlayerBankrupt          EventType = "EVT_PLAYER_BANKRUPT"
	EvtPlayerResigned          EventType = "EVT_PLAYER_RESIGNED"
	EvtSentToJail              EventType = "EVT_SENT_TO_JAIL"
	EvtReleasedFromJail        EventType = "EVT_RELEASED_FROM_JAIL"
	EvtTreasuryNationalization EventType = "EVT_TREASURY_NATIONALIZATION"
	EvtCardDrawn               EventType = "EVT_CARD_DRAWN"
	EvtTurnChanged             EventType = "EVT_TURN_CHANGED"
	EvtGameOver                EventType = "EVT_GAME_OVER"
)

type Command struct {
	Type       CommandType   `json:"type"`
	PlayerID   string        `json:"player_id"`
	BoardIndex int           `json:"board_index,omitempty"`
	SectorID   board.SectorID `json:"sector_id,omitempty"`
	BidAmount  board.Money   `json:"bid_amount,omitempty"` // In cents (or converted from bid_dollars)
	BidDollars float64       `json:"bid_dollars,omitempty"`
}

type GameEvent struct {
	SequenceID int64           `json:"sequence_id,omitempty"`
	MatchID    string          `json:"match_id"`
	Type       EventType       `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  time.Time       `json:"created_at"`
}

func NewGameEvent(matchID string, evType EventType, payload any) GameEvent {
	raw, _ := json.Marshal(payload)
	return GameEvent{
		MatchID:   matchID,
		Type:      evType,
		Payload:   raw,
		CreatedAt: time.Now().UTC(),
	}
}

type PublicTreasury struct {
	MatchID               string      `json:"match_id"`
	FundBalance           board.Money `json:"fund_balance"`
	FundBalanceDollars    float64     `json:"fund_balance_dollars"`
	RailroadsNationalized bool        `json:"railroads_nationalized"`
	UtilitiesNationalized bool        `json:"utilities_nationalized"`
	SectorsNationalized   bool        `json:"sectors_nationalized"`
	TotalDividendsPaid    board.Money `json:"total_dividends_paid"`
	TotalDividendsDollars float64     `json:"total_dividends_dollars"`
}

type InventoryItem struct {
	ID             string `json:"id"`
	PlayerID       string `json:"player_id"`
	ItemType       string `json:"item_type"`
	AcquiredAtTurn int    `json:"acquired_at_turn"`
}

type Player struct {
	ID                 string          `json:"id"`
	MatchID            string          `json:"match_id"`
	UserID             string          `json:"user_id,omitempty"` // Conta que controla este peão
	IsBot              bool            `json:"is_bot,omitempty"`  // Jogador virtual: sem conta, joga sozinho
	UserName           string          `json:"user_name"`
	Color              string          `json:"color"`
	TurnOrder          int             `json:"turn_order"`
	Balance            board.Money     `json:"balance"`
	BalanceDollars     float64         `json:"balance_dollars"`
	NetWorth           board.Money     `json:"net_worth"`
	NetWorthDollars    float64         `json:"net_worth_dollars"`
	Position           int             `json:"position"`
	Status             PlayerStatus    `json:"status"`
	JailTurns          int             `json:"jail_turns"`
	ConsecutiveDoubles int             `json:"consecutive_doubles"`
	SkipNextTurn       bool            `json:"skip_next_turn"`
	Inventory          []InventoryItem `json:"inventory"`
}

// IsOut reports whether the player is no longer disputing the match (bankrupt or resigned).
func (p *Player) IsOut() bool {
	return p.Status == PlayerBankrupt || p.Status == PlayerResigned
}

type AssetState struct {
	ID                string      `json:"id"`
	MatchID           string      `json:"match_id"`
	BoardIndex        int         `json:"board_index"`
	AssetType         string      `json:"asset_type"`
	OwnerPlayerID     *string     `json:"owner_player_id"`
	ImprovementsCount int         `json:"improvements_count"`
	IsMortgaged       bool        `json:"is_mortgaged"`
	IsPubliclyOwned   bool        `json:"is_publicly_owned"`
}

type LaborSectorState struct {
	ID                 string         `json:"id"`
	MatchID            string         `json:"match_id"`
	SectorID           board.SectorID `json:"sector_id"`
	OwnerPlayerID      *string        `json:"owner_player_id"`
	IsNationalized     bool           `json:"is_nationalized"`
	TotalWorkersServed int            `json:"total_workers_served"`
}

type AuctionState struct {
	ID                string      `json:"id"`
	MatchID           string      `json:"match_id"`
	AssetID           *string     `json:"asset_id,omitempty"`
	BoardIndex        int         `json:"board_index,omitempty"`
	SectorRef         string      `json:"sector_ref,omitempty"`
	HighestBid        board.Money `json:"highest_bid"`
	HighestBidDollars float64     `json:"highest_bid_dollars"`
	HighestBidderID   *string     `json:"highest_bidder_id"`
	PassedPlayerIDs   []string    `json:"passed_player_ids"`
	ExpiresAt         time.Time   `json:"expires_at"`
	Status            string      `json:"status"` // OPEN, CLOSED, CANCELLED
}

type MatchState struct {
	ID                   string             `json:"id"`
	Name                 string             `json:"name"`
	GameMode             GameMode           `json:"game_mode"`
	Status               MatchStatus        `json:"status"`
	TurnPhase            TurnPhase          `json:"turn_phase"`
	CurrentTurn          int                `json:"current_turn"`
	CurrentPlayerOrder   int                `json:"current_player_order"`
	MotherEarthWage      board.Money        `json:"mother_earth_wage"`
	MotherEarthDollars   float64            `json:"mother_earth_dollars"`
	PendingAssetIndex    int                `json:"pending_asset_index,omitempty"`
	WorkedThisTurn       bool               `json:"worked_this_turn"`
	SpeculatedThisTurn   bool               `json:"speculated_this_turn"`
	RolledDoublesExtra   bool               `json:"rolled_doubles_extra"`
	TurnIdle             bool               `json:"turn_idle"` // Derivado: só resta encerrar o turno
	DeckOrder            []string           `json:"deck_order"`
	DeckCursor           int                `json:"deck_cursor"`
	WinnerSummary        string             `json:"winner_summary,omitempty"`
	InviteCode           string             `json:"invite_code,omitempty"`
	IsPrivate            bool               `json:"is_private"`
	MaxPlayers           int                `json:"max_players"`
	Version              int64              `json:"version"`
	CreatedAt            time.Time          `json:"created_at"`
	UpdatedAt            time.Time          `json:"updated_at"`
	Treasury             PublicTreasury     `json:"treasury"`
	Players              []*Player          `json:"players"`
	Assets               []*AssetState      `json:"assets"`
	LaborSectors         []*LaborSectorState `json:"labor_sectors"`
	ActiveAuction        *AuctionState      `json:"active_auction,omitempty"`
	RecentTransactions   []ledger.Transaction `json:"recent_transactions,omitempty"`
}

// TransitionResult holds the mutations generated by applying a single command.
type TransitionResult struct {
	Transactions []ledger.Transaction `json:"transactions"`
	Events       []GameEvent          `json:"events"`
}

var defaultPlayerColors = []string{
	"#9B2F00", // Terracota (Light Primary)
	"#006A61", // Jade (Light Secondary)
	"#0051AF", // Cobalto (Light Tertiary)
	"#D97706", // Âmbar (Accent)
	"#7C3AED", // Violeta Rede
	"#31302F", // Grafite
}

func GenerateInviteCode(prefix string) string {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	if prefix == "" {
		prefix = "SENHORIO-AI"
	}
	return fmt.Sprintf("%s-%04d", prefix, r.Intn(9000)+1000)
}

// NewMatch initializes a fresh match state with all purchasable board assets, 4 labor sectors, and shuffled deck.
func NewMatch(name string, mode GameMode, rng *rand.Rand) *MatchState {
	if name == "" {
		name = "Mesa de O Jogo do Senhorio"
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	matchID := uuid.NewString()
	now := time.Now().UTC()

	// Initialize purchasable perimeter assets
	var assets []*AssetState
	for _, n := range board.AllNodes() {
		if n.Purchasable {
			assets = append(assets, &AssetState{
				ID:                uuid.NewString(),
				MatchID:           matchID,
				BoardIndex:        n.Index,
				AssetType:         string(n.Type),
				OwnerPlayerID:     nil,
				ImprovementsCount: 0,
				IsMortgaged:       false,
				IsPubliclyOwned:   false,
			})
		}
	}

	// Initialize 4 labor sectors
	var sectors []*LaborSectorState
	for _, s := range board.AllLaborSectors() {
		sectors = append(sectors, &LaborSectorState{
			ID:                 uuid.NewString(),
			MatchID:            matchID,
			SectorID:           s.ID,
			OwnerPlayerID:      nil,
			IsNationalized:     !s.Purchasable, // Timberland starts as Free Land
			TotalWorkersServed: 0,
		})
	}

	// Shuffle 12 Sorte ou Revés cards
	cards := board.AllActionCards()
	deck := make([]string, len(cards))
	for i, c := range cards {
		deck[i] = c.ID
	}
	rng.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})

	st := &MatchState{
		ID:                 matchID,
		Name:               name,
		GameMode:           mode,
		Status:             StatusWaiting,
		TurnPhase:          PhaseAwaitingRoll,
		CurrentTurn:        1,
		CurrentPlayerOrder: 1,
		MotherEarthWage:    board.MotherEarthCycleWage,
		DeckOrder:          deck,
		DeckCursor:         0,
		InviteCode:         GenerateInviteCode("SENHORIO-AI"),
		IsPrivate:          false,
		MaxPlayers:         4,
		Version:            1,
		CreatedAt:          now,
		UpdatedAt:          now,
		Treasury: PublicTreasury{
			MatchID:     matchID,
			FundBalance: 0,
		},
		Players:      []*Player{},
		Assets:       assets,
		LaborSectors: sectors,
	}
	st.SyncDerivedFields()
	return st
}

// AddPlayer registers a new participant before match start.
func (m *MatchState) AddPlayer(userName string) (*Player, ledger.Transaction, error) {
	return m.AddPlayerForUser("", userName, "")
}

// UserControls reports whether the account owns the given player seat.
func (m *MatchState) UserControls(userID, playerID string) bool {
	p := m.FindPlayer(playerID)
	return userID != "" && p != nil && p.UserID == userID
}

// UserIsSeated reports whether the account owns at least one seat in this match.
func (m *MatchState) UserIsSeated(userID string) bool {
	for _, p := range m.Players {
		if userID != "" && p.UserID == userID {
			return true
		}
	}
	return false
}

// AddPlayerForUser registers a participant controlled by the account userID, with an optional pawn color.
// One account may control several seats (local table). Re-adding a seat the account already controls is
// idempotent; a name held by another account is rejected. Seats created before ownership existed
// (empty UserID) are claimed by the first account that joins with that name.
func (m *MatchState) AddPlayerForUser(userID string, userName string, preferredColor string) (*Player, ledger.Transaction, error) {
	for _, existing := range m.Players {
		if strings.EqualFold(existing.UserName, userName) {
			if existing.IsBot {
				return nil, ledger.Transaction{}, ErrNameTaken
			}
			if existing.UserID == "" {
				existing.UserID = userID
			} else if existing.UserID != userID {
				return nil, ledger.Transaction{}, ErrNameTaken
			}
			return existing, ledger.Transaction{}, nil
		}
	}
	if m.Status != StatusWaiting {
		return nil, ledger.Transaction{}, ErrMatchAlreadyStarted
	}
	limit := 6
	if m.MaxPlayers >= 2 && m.MaxPlayers <= 6 {
		limit = m.MaxPlayers
	}
	if len(m.Players) >= limit {
		return nil, ledger.Transaction{}, ErrMatchFull
	}
	order := len(m.Players) + 1
	color := strings.TrimSpace(preferredColor)
	if color == "" {
		color = defaultPlayerColors[(order-1)%len(defaultPlayerColors)]
	}
	// If another player already took that exact color, pick the next available palette color
	for _, existing := range m.Players {
		if strings.EqualFold(existing.Color, color) {
			for _, candidate := range defaultPlayerColors {
				taken := false
				for _, ep := range m.Players {
					if strings.EqualFold(ep.Color, candidate) {
						taken = true
						break
					}
				}
				if !taken {
					color = candidate
					break
				}
			}
			break
		}
	}
	p := &Player{
		ID:        uuid.NewString(),
		MatchID:   m.ID,
		UserID:    userID,
		UserName:  userName,
		Color:     color,
		TurnOrder: order,
		Balance:   0,
		Position:  40, // Casa 40: Ponto de Partida (Comece Aqui)
		Status:    PlayerActive,
		Inventory: []InventoryItem{},
	}

	bk := ledger.NewBookkeeper(m.ID, 1)
	tx, err := bk.RecordTransfer(
		ledger.AccountBank, ledger.SystemBankID, nil,
		ledger.AccountPlayer, p.ID, &p.Balance,
		board.InitialPlayerBalance,
		ledger.TxInitialGrant,
		"Dotação inicial de partida ($100)",
	)
	if err != nil {
		return nil, ledger.Transaction{}, err
	}
	m.Players = append(m.Players, p)
	m.SyncDerivedFields()
	return p, tx, nil
}

// FindPlayer returns player by ID.
func (m *MatchState) FindPlayer(playerID string) *Player {
	for _, p := range m.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

// CurrentPlayer returns the player whose turn_order == CurrentPlayerOrder.
func (m *MatchState) CurrentPlayer() *Player {
	for _, p := range m.Players {
		if p.TurnOrder == m.CurrentPlayerOrder {
			return p
		}
	}
	return nil
}

// FindAssetByNode returns the perimeter asset for a board index (1..40).
func (m *MatchState) FindAssetByNode(boardIndex int) *AssetState {
	for _, a := range m.Assets {
		if a.BoardIndex == boardIndex {
			return a
		}
	}
	return nil
}

// FindAssetByID returns an asset by UUID.
func (m *MatchState) FindAssetByID(assetID string) *AssetState {
	for _, a := range m.Assets {
		if a.ID == assetID {
			return a
		}
	}
	return nil
}

// FindSector returns the match state of an interior labor sector.
func (m *MatchState) FindSector(id board.SectorID) *LaborSectorState {
	for _, s := range m.LaborSectors {
		if s.SectorID == id {
			return s
		}
	}
	return nil
}

// CalculateNetWorth computes exact player net worth:
// Cash + Full Purchase Price of Unmortgaged Assets/Sectors + 50% of Mortgaged Assets + Cost of Built Improvements.
func (m *MatchState) CalculateNetWorth(playerID string) board.Money {
	p := m.FindPlayer(playerID)
	if p == nil {
		return 0
	}
	total := p.Balance
	for _, a := range m.Assets {
		if a.OwnerPlayerID != nil && *a.OwnerPlayerID == playerID && !a.IsPubliclyOwned {
			spec, err := board.GetNode(a.BoardIndex)
			if err != nil {
				continue
			}
			if a.IsMortgaged {
				total += (spec.PurchasePrice * board.MortgageRatePercent) / 100
			} else {
				total += spec.PurchasePrice
			}
			if a.ImprovementsCount > 0 {
				total += board.Money(a.ImprovementsCount) * spec.ImprovementCost
			}
		}
	}
	for _, s := range m.LaborSectors {
		if s.OwnerPlayerID != nil && *s.OwnerPlayerID == playerID && !s.IsNationalized {
			spec, ok := board.GetLaborSector(s.SectorID)
			if ok {
				total += spec.PurchasePrice
			}
		}
	}
	return total
}

// SyncDerivedFields updates float dollar mirrors and net worths for JSON transport.
func (m *MatchState) SyncDerivedFields() {
	m.TurnIdle = turnIsIdle(m)
	m.MotherEarthDollars = m.MotherEarthWage.ToDollarsFloat()
	m.Treasury.FundBalanceDollars = m.Treasury.FundBalance.ToDollarsFloat()
	m.Treasury.TotalDividendsDollars = m.Treasury.TotalDividendsPaid.ToDollarsFloat()
	for _, p := range m.Players {
		p.BalanceDollars = p.Balance.ToDollarsFloat()
		p.NetWorth = m.CalculateNetWorth(p.ID)
		p.NetWorthDollars = p.NetWorth.ToDollarsFloat()
	}
	if m.ActiveAuction != nil {
		m.ActiveAuction.HighestBidDollars = m.ActiveAuction.HighestBid.ToDollarsFloat()
		if m.ActiveAuction.AssetID != nil && m.ActiveAuction.BoardIndex == 0 {
			if a := m.FindAssetByID(*m.ActiveAuction.AssetID); a != nil {
				m.ActiveAuction.BoardIndex = a.BoardIndex
			}
		}
	}
}
