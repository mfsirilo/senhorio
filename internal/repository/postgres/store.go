package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) RunMigrationSQL(ctx context.Context, sqlContent string) error {
	_, err := s.pool.Exec(ctx, sqlContent)
	return err
}

func (s *Store) CreateUser(ctx context.Context, user *repository.UserAccount) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, handle, email, password_hash, pawn_color, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, user.ID, user.Handle, user.Email, user.PasswordHash, user.PawnColor, user.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "idx_users_handle_lower") {
			return fmt.Errorf("este codinome já está em uso na rede")
		}
		if strings.Contains(err.Error(), "idx_users_email_lower") {
			return fmt.Errorf("este e-mail já está cadastrado")
		}
		return err
	}
	return nil
}

func (s *Store) GetUserByIdentifier(ctx context.Context, identifier string) (*repository.UserAccount, error) {
	trimmed := strings.TrimSpace(identifier)
	var u repository.UserAccount
	err := s.pool.QueryRow(ctx, `
		SELECT id, handle, email, password_hash, pawn_color, created_at
		FROM users
		WHERE LOWER(handle) = LOWER($1) OR LOWER(email) = LOWER($1)
		LIMIT 1
	`, trimmed).Scan(&u.ID, &u.Handle, &u.Email, &u.PasswordHash, &u.PawnColor, &u.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("conta não encontrada")
	}
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, userID string) (*repository.UserAccount, error) {
	var u repository.UserAccount
	err := s.pool.QueryRow(ctx, `
		SELECT id, handle, email, password_hash, pawn_color, created_at
		FROM users
		WHERE id = $1
	`, userID).Scan(&u.ID, &u.Handle, &u.Email, &u.PasswordHash, &u.PawnColor, &u.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("conta não encontrada")
	}
	return &u, nil
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var c int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&c)
	return c, err
}

func moneyToNumericString(m board.Money) string {
	sign := ""
	if m < 0 {
		sign = "-"
		m = -m
	}
	return fmt.Sprintf("%s%d.%02d", sign, m/100, m%100)
}

func numericStringToMoney(val string) board.Money {
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0
	}
	return board.Money(math.Round(f * 100))
}

func (s *Store) CreateMatch(ctx context.Context, m *engine.MatchState, initTxs []ledger.Transaction) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	deckJSON, _ := json.Marshal(m.DeckOrder)
	var pendingTarget *string
	if m.PendingAssetIndex > 0 {
		str := strconv.Itoa(m.PendingAssetIndex)
		pendingTarget = &str
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO matches (
			id, name, game_mode, status, turn_phase, current_turn, current_player_order,
			mother_earth_wage, pending_asset_target, worked_this_turn, speculated_this_turn,
			rolled_doubles_extra, deck_order, deck_cursor, winner_summary, invite_code, is_private, max_players,
			version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
	`,
		m.ID, m.Name, string(m.GameMode), string(m.Status), string(m.TurnPhase),
		m.CurrentTurn, m.CurrentPlayerOrder, moneyToNumericString(m.MotherEarthWage),
		pendingTarget, m.WorkedThisTurn, m.SpeculatedThisTurn, m.RolledDoublesExtra,
		deckJSON, m.DeckCursor, nullIfEmpty(m.WinnerSummary), nullIfEmpty(m.InviteCode), m.IsPrivate,
		maxInt(m.MaxPlayers, 4), m.Version, m.CreatedAt, m.UpdatedAt,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO public_treasuries (
			match_id, fund_balance, railroads_nationalized, utilities_nationalized,
			sectors_nationalized, total_dividends_paid
		) VALUES ($1, $2::numeric, $3, $4, $5, $6::numeric)
	`,
		m.ID, moneyToNumericString(m.Treasury.FundBalance),
		m.Treasury.RailroadsNationalized, m.Treasury.UtilitiesNationalized,
		m.Treasury.SectorsNationalized, moneyToNumericString(m.Treasury.TotalDividendsPaid),
	)
	if err != nil {
		return err
	}

	for _, p := range m.Players {
		if err := insertPlayerTx(ctx, tx, p); err != nil {
			return err
		}
	}

	for _, a := range m.Assets {
		_, err = tx.Exec(ctx, `
			INSERT INTO match_assets (
				id, match_id, board_index, asset_type, owner_player_id,
				improvements_count, is_mortgaged, is_publicly_owned
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`,
			a.ID, m.ID, a.BoardIndex, a.AssetType, a.OwnerPlayerID,
			a.ImprovementsCount, a.IsMortgaged, a.IsPubliclyOwned,
		)
		if err != nil {
			return err
		}
	}

	for _, sec := range m.LaborSectors {
		_, err = tx.Exec(ctx, `
			INSERT INTO match_labor_sectors (
				id, match_id, sector_id, owner_player_id, is_nationalized, total_workers_served
			) VALUES ($1,$2,$3,$4,$5,$6)
		`,
			sec.ID, m.ID, string(sec.SectorID), sec.OwnerPlayerID, sec.IsNationalized, sec.TotalWorkersServed,
		)
		if err != nil {
			return err
		}
	}

	for _, ltx := range initTxs {
		if err := insertLedgerTx(ctx, tx, ltx); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func insertPlayerTx(ctx context.Context, tx pgx.Tx, p *engine.Player) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO match_players (
			id, match_id, user_name, color, turn_order, balance, position,
			status, jail_turns, consecutive_doubles, skip_next_turn, user_id, is_bot
		) VALUES ($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (id) DO UPDATE SET
			user_id = EXCLUDED.user_id,
			turn_order = EXCLUDED.turn_order,
			balance = EXCLUDED.balance,
			position = EXCLUDED.position,
			status = EXCLUDED.status,
			jail_turns = EXCLUDED.jail_turns,
			consecutive_doubles = EXCLUDED.consecutive_doubles,
			skip_next_turn = EXCLUDED.skip_next_turn
	`,
		p.ID, p.MatchID, p.UserName, p.Color, p.TurnOrder, moneyToNumericString(p.Balance),
		p.Position, string(p.Status), p.JailTurns, p.ConsecutiveDoubles, p.SkipNextTurn, nullIfEmpty(p.UserID), p.IsBot,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM player_inventory WHERE player_id = $1`, p.ID)
	if err != nil {
		return err
	}
	for _, inv := range p.Inventory {
		_, err = tx.Exec(ctx, `
			INSERT INTO player_inventory (id, player_id, item_type, acquired_at_turn)
			VALUES ($1,$2,$3,$4)
		`, inv.ID, p.ID, inv.ItemType, inv.AcquiredAtTurn)
		if err != nil {
			return err
		}
	}
	return nil
}

func insertLedgerTx(ctx context.Context, tx pgx.Tx, ltx ledger.Transaction) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO ledger_transactions (
			id, match_id, turn_number, source_type, source_id, dest_type, dest_id,
			amount, tx_type, description, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9,$10,$11)
	`,
		ltx.ID, ltx.MatchID, ltx.TurnNumber, string(ltx.SourceType), ltx.SourceID,
		string(ltx.DestType), ltx.DestID, moneyToNumericString(ltx.Amount),
		string(ltx.TxType), ltx.Description, ltx.CreatedAt,
	)
	return err
}

func (s *Store) GetMatch(ctx context.Context, matchID string) (*engine.MatchState, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, err := loadMatchTx(ctx, tx, matchID, false)
	if err != nil {
		return nil, err
	}
	return st, tx.Commit(ctx)
}

func (s *Store) GetMatchByInviteCode(ctx context.Context, inviteCode string) (*engine.MatchState, error) {
	clean := strings.TrimSpace(strings.TrimPrefix(inviteCode, "#"))
	var matchID string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text FROM matches
		WHERE UPPER(invite_code) = UPPER($1) OR id::text = LOWER($1)
		LIMIT 1
	`, clean).Scan(&matchID)
	if err != nil {
		return nil, fmt.Errorf("código de convite %s não encontrado", inviteCode)
	}
	return s.GetMatch(ctx, matchID)
}

func (s *Store) FindOpenMatchmakingRoom(ctx context.Context, mode engine.GameMode) (*engine.MatchState, error) {
	var matchID string
	err := s.pool.QueryRow(ctx, `
		SELECT m.id::text
		FROM matches m
		LEFT JOIN match_players p ON p.match_id = m.id
		WHERE m.status = 'WAITING'
		  AND m.is_private = FALSE
		  AND m.game_mode = $1
		GROUP BY m.id, m.max_players, m.created_at
		HAVING COUNT(p.id) < COALESCE(NULLIF(m.max_players, 0), 4)
		ORDER BY m.created_at ASC
		LIMIT 1
	`, string(mode)).Scan(&matchID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return s.GetMatch(ctx, matchID)
}

func (s *Store) ListMatches(ctx context.Context) ([]repository.MatchSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.name, m.game_mode, m.status, m.current_turn, m.max_players,
		       COALESCE(m.invite_code, ''), m.is_private, m.created_at,
		       COUNT(p.id) AS players_count
		FROM matches m
		LEFT JOIN match_players p ON p.match_id = m.id
		GROUP BY m.id
		ORDER BY m.created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []repository.MatchSummary
	for rows.Next() {
		var item repository.MatchSummary
		var modeStr, statusStr string
		if err := rows.Scan(
			&item.ID, &item.Name, &modeStr, &statusStr, &item.CurrentTurn,
			&item.MaxPlayers, &item.InviteCode, &item.IsPrivate, &item.CreatedAt, &item.PlayersCount,
		); err != nil {
			return nil, err
		}
		item.GameMode = engine.GameMode(modeStr)
		item.Status = engine.MatchStatus(statusStr)
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *Store) UpdateMatchAtomic(
	ctx context.Context,
	matchID string,
	fn func(state *engine.MatchState) (engine.TransitionResult, error),
) (*engine.MatchState, engine.TransitionResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	state, err := loadMatchTx(ctx, tx, matchID, true)
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}

	res, err := fn(state)
	if err != nil {
		return nil, engine.TransitionResult{}, err
	}

	if err := saveMatchTx(ctx, tx, state, res.Transactions, &res.Events); err != nil {
		return nil, engine.TransitionResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, engine.TransitionResult{}, err
	}

	state.SyncDerivedFields()
	return state, res, nil
}

func loadMatchTx(ctx context.Context, tx pgx.Tx, matchID string, forUpdate bool) (*engine.MatchState, error) {
	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE"
	}

	var m engine.MatchState
	var modeStr, statusStr, phaseStr, wageStr string
	var pendingTarget, winnerSummary, inviteCode *string
	var deckRaw []byte

	err := tx.QueryRow(ctx, `
		SELECT id, name, game_mode, status, turn_phase, current_turn, current_player_order,
		       mother_earth_wage::text, pending_asset_target, worked_this_turn, speculated_this_turn,
		       rolled_doubles_extra, deck_order, deck_cursor, winner_summary, invite_code, is_private, max_players,
		       version, created_at, updated_at
		FROM matches
		WHERE id = $1`+lockClause, matchID,
	).Scan(
		&m.ID, &m.Name, &modeStr, &statusStr, &phaseStr, &m.CurrentTurn, &m.CurrentPlayerOrder,
		&wageStr, &pendingTarget, &m.WorkedThisTurn, &m.SpeculatedThisTurn,
		&m.RolledDoublesExtra, &deckRaw, &m.DeckCursor, &winnerSummary, &inviteCode, &m.IsPrivate, &m.MaxPlayers,
		&m.Version, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("partida %s não encontrada: %w", matchID, err)
	}

	m.GameMode = engine.GameMode(modeStr)
	m.Status = engine.MatchStatus(statusStr)
	m.TurnPhase = engine.TurnPhase(phaseStr)
	m.MotherEarthWage = numericStringToMoney(wageStr)
	if pendingTarget != nil {
		m.PendingAssetIndex, _ = strconv.Atoi(*pendingTarget)
	}
	if winnerSummary != nil {
		m.WinnerSummary = *winnerSummary
	}
	if inviteCode != nil {
		m.InviteCode = *inviteCode
	}
	_ = json.Unmarshal(deckRaw, &m.DeckOrder)

	// Load Public Treasury
	var fundStr, divStr string
	err = tx.QueryRow(ctx, `
		SELECT match_id, fund_balance::text, railroads_nationalized, utilities_nationalized,
		       sectors_nationalized, total_dividends_paid::text
		FROM public_treasuries WHERE match_id = $1
	`, matchID).Scan(
		&m.Treasury.MatchID, &fundStr, &m.Treasury.RailroadsNationalized,
		&m.Treasury.UtilitiesNationalized, &m.Treasury.SectorsNationalized, &divStr,
	)
	if err != nil {
		return nil, err
	}
	m.Treasury.FundBalance = numericStringToMoney(fundStr)
	m.Treasury.TotalDividendsPaid = numericStringToMoney(divStr)

	// Load Players
	pRows, err := tx.Query(ctx, `
		SELECT id, match_id, user_name, color, turn_order, balance::text, position,
		       status, jail_turns, consecutive_doubles, skip_next_turn, COALESCE(user_id::text, ''), is_bot
		FROM match_players WHERE match_id = $1 ORDER BY turn_order ASC
	`, matchID)
	if err != nil {
		return nil, err
	}
	playerMap := make(map[string]*engine.Player)
	for pRows.Next() {
		p := &engine.Player{Inventory: []engine.InventoryItem{}}
		var balStr, pStatus string
		if err := pRows.Scan(
			&p.ID, &p.MatchID, &p.UserName, &p.Color, &p.TurnOrder, &balStr,
			&p.Position, &pStatus, &p.JailTurns, &p.ConsecutiveDoubles, &p.SkipNextTurn, &p.UserID, &p.IsBot,
		); err != nil {
			pRows.Close()
			return nil, err
		}
		p.Balance = numericStringToMoney(balStr)
		p.Status = engine.PlayerStatus(pStatus)
		m.Players = append(m.Players, p)
		playerMap[p.ID] = p
	}
	pRows.Close()

	// Load Player Inventory
	invRows, err := tx.Query(ctx, `
		SELECT inv.id, inv.player_id, inv.item_type, inv.acquired_at_turn
		FROM player_inventory inv
		JOIN match_players p ON p.id = inv.player_id
		WHERE p.match_id = $1
	`, matchID)
	if err != nil {
		return nil, err
	}
	for invRows.Next() {
		var item engine.InventoryItem
		if err := invRows.Scan(&item.ID, &item.PlayerID, &item.ItemType, &item.AcquiredAtTurn); err != nil {
			invRows.Close()
			return nil, err
		}
		if p, ok := playerMap[item.PlayerID]; ok {
			p.Inventory = append(p.Inventory, item)
		}
	}
	invRows.Close()

	// Load Assets
	aRows, err := tx.Query(ctx, `
		SELECT id, match_id, board_index, asset_type, owner_player_id,
		       improvements_count, is_mortgaged, is_publicly_owned
		FROM match_assets WHERE match_id = $1 ORDER BY board_index ASC
	`, matchID)
	if err != nil {
		return nil, err
	}
	for aRows.Next() {
		a := &engine.AssetState{}
		if err := aRows.Scan(
			&a.ID, &a.MatchID, &a.BoardIndex, &a.AssetType, &a.OwnerPlayerID,
			&a.ImprovementsCount, &a.IsMortgaged, &a.IsPubliclyOwned,
		); err != nil {
			aRows.Close()
			return nil, err
		}
		m.Assets = append(m.Assets, a)
	}
	aRows.Close()

	// Load Labor Sectors
	sRows, err := tx.Query(ctx, `
		SELECT id, match_id, sector_id, owner_player_id, is_nationalized, total_workers_served
		FROM match_labor_sectors WHERE match_id = $1
	`, matchID)
	if err != nil {
		return nil, err
	}
	for sRows.Next() {
		sec := &engine.LaborSectorState{}
		var secIDStr string
		if err := sRows.Scan(
			&sec.ID, &sec.MatchID, &secIDStr, &sec.OwnerPlayerID, &sec.IsNationalized, &sec.TotalWorkersServed,
		); err != nil {
			sRows.Close()
			return nil, err
		}
		sec.SectorID = board.SectorID(secIDStr)
		m.LaborSectors = append(m.LaborSectors, sec)
	}
	sRows.Close()

	// Load Active Open Auction (if any)
	var auc engine.AuctionState
	var bidStr string
	var passedRaw []byte
	var sectorRef *string
	aucErr := tx.QueryRow(ctx, `
		SELECT id, match_id, asset_id, sector_ref, highest_bid::text, highest_bidder_id,
		       passed_player_ids, expires_at, status
		FROM active_auctions
		WHERE match_id = $1 AND status = 'OPEN'
		ORDER BY expires_at DESC LIMIT 1
	`, matchID).Scan(
		&auc.ID, &auc.MatchID, &auc.AssetID, &sectorRef, &bidStr,
		&auc.HighestBidderID, &passedRaw, &auc.ExpiresAt, &auc.Status,
	)
	if aucErr == nil {
		auc.HighestBid = numericStringToMoney(bidStr)
		if sectorRef != nil {
			auc.SectorRef = *sectorRef
		}
		_ = json.Unmarshal(passedRaw, &auc.PassedPlayerIDs)
		m.ActiveAuction = &auc
	}

	// Load Recent Ledger Transactions (last 30)
	txRows, err := tx.Query(ctx, `
		SELECT id, match_id, turn_number, source_type, source_id, dest_type, dest_id,
		       amount::text, tx_type, description, created_at
		FROM ledger_transactions
		WHERE match_id = $1
		ORDER BY created_at DESC LIMIT 30
	`, matchID)
	if err == nil {
		var recent []ledger.Transaction
		for txRows.Next() {
			var lt ledger.Transaction
			var srcT, dstT, amtS, txT string
			if err := txRows.Scan(
				&lt.ID, &lt.MatchID, &lt.TurnNumber, &srcT, &lt.SourceID,
				&dstT, &lt.DestID, &amtS, &txT, &lt.Description, &lt.CreatedAt,
			); err == nil {
				lt.SourceType = ledger.AccountType(srcT)
				lt.DestType = ledger.AccountType(dstT)
				lt.Amount = numericStringToMoney(amtS)
				lt.AmountFloat = lt.Amount.ToDollarsFloat()
				lt.TxType = ledger.TxType(txT)
				recent = append(recent, lt)
			}
		}
		txRows.Close()
		// Reverse so chronological ascending
		for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
			recent[i], recent[j] = recent[j], recent[i]
		}
		m.RecentTransactions = recent
	}

	m.SyncDerivedFields()
	return &m, nil
}

func saveMatchTx(
	ctx context.Context,
	tx pgx.Tx,
	m *engine.MatchState,
	newTxs []ledger.Transaction,
	events *[]engine.GameEvent,
) error {
	deckJSON, _ := json.Marshal(m.DeckOrder)
	var pendingTarget *string
	if m.PendingAssetIndex > 0 {
		s := strconv.Itoa(m.PendingAssetIndex)
		pendingTarget = &s
	}

	_, err := tx.Exec(ctx, `
		UPDATE matches SET
			status = $2,
			turn_phase = $3,
			current_turn = $4,
			current_player_order = $5,
			mother_earth_wage = $6::numeric,
			pending_asset_target = $7,
			worked_this_turn = $8,
			speculated_this_turn = $9,
			rolled_doubles_extra = $10,
			deck_order = $11,
			deck_cursor = $12,
			winner_summary = $13,
			version = $14,
			updated_at = $15
		WHERE id = $1
	`,
		m.ID, string(m.Status), string(m.TurnPhase), m.CurrentTurn, m.CurrentPlayerOrder,
		moneyToNumericString(m.MotherEarthWage), pendingTarget, m.WorkedThisTurn,
		m.SpeculatedThisTurn, m.RolledDoublesExtra, deckJSON, m.DeckCursor,
		nullIfEmpty(m.WinnerSummary), m.Version, time.Now().UTC(),
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE public_treasuries SET
			fund_balance = $2::numeric,
			railroads_nationalized = $3,
			utilities_nationalized = $4,
			sectors_nationalized = $5,
			total_dividends_paid = $6::numeric
		WHERE match_id = $1
	`,
		m.ID, moneyToNumericString(m.Treasury.FundBalance),
		m.Treasury.RailroadsNationalized, m.Treasury.UtilitiesNationalized,
		m.Treasury.SectorsNationalized, moneyToNumericString(m.Treasury.TotalDividendsPaid),
	)
	if err != nil {
		return err
	}

	// Quem saiu da sala de espera é removido antes, para liberar o turn_order dos demais
	seated := make([]string, 0, len(m.Players))
	for _, p := range m.Players {
		seated = append(seated, p.ID)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM match_players WHERE match_id = $1 AND NOT (id = ANY($2::uuid[]))`, m.ID, seated); err != nil {
		return err
	}
	for _, p := range m.Players {
		if err := insertPlayerTx(ctx, tx, p); err != nil {
			return err
		}
	}

	for _, a := range m.Assets {
		_, err = tx.Exec(ctx, `
			UPDATE match_assets SET
				owner_player_id = $2,
				improvements_count = $3,
				is_mortgaged = $4,
				is_publicly_owned = $5
			WHERE id = $1
		`, a.ID, a.OwnerPlayerID, a.ImprovementsCount, a.IsMortgaged, a.IsPubliclyOwned)
		if err != nil {
			return err
		}
	}

	for _, sec := range m.LaborSectors {
		_, err = tx.Exec(ctx, `
			UPDATE match_labor_sectors SET
				owner_player_id = $2,
				is_nationalized = $3,
				total_workers_served = $4
			WHERE id = $1
		`, sec.ID, sec.OwnerPlayerID, sec.IsNationalized, sec.TotalWorkersServed)
		if err != nil {
			return err
		}
	}

	// Sync Auction State
	if m.ActiveAuction == nil {
		_, err = tx.Exec(ctx, `UPDATE active_auctions SET status = 'CLOSED' WHERE match_id = $1 AND status = 'OPEN'`, m.ID)
		if err != nil {
			return err
		}
	} else {
		passedJSON, _ := json.Marshal(m.ActiveAuction.PassedPlayerIDs)
		_, err = tx.Exec(ctx, `
			INSERT INTO active_auctions (
				id, match_id, asset_id, sector_ref, highest_bid, highest_bidder_id,
				passed_player_ids, expires_at, status
			) VALUES ($1,$2,$3,$4,$5::numeric,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET
				highest_bid = EXCLUDED.highest_bid,
				highest_bidder_id = EXCLUDED.highest_bidder_id,
				passed_player_ids = EXCLUDED.passed_player_ids,
				expires_at = EXCLUDED.expires_at,
				status = EXCLUDED.status
		`,
			m.ActiveAuction.ID, m.ID, m.ActiveAuction.AssetID, nullIfEmpty(m.ActiveAuction.SectorRef),
			moneyToNumericString(m.ActiveAuction.HighestBid), m.ActiveAuction.HighestBidderID,
			passedJSON, m.ActiveAuction.ExpiresAt, m.ActiveAuction.Status,
		)
		if err != nil {
			return err
		}
	}

	for _, ltx := range newTxs {
		if err := insertLedgerTx(ctx, tx, ltx); err != nil {
			return err
		}
	}

	if events != nil {
		for i := range *events {
			ev := &(*events)[i]
			var seq int64
			err := tx.QueryRow(ctx, `
				INSERT INTO match_events_log (match_id, event_type, payload, created_at)
				VALUES ($1, $2, $3::jsonb, $4)
				RETURNING sequence_id
			`, m.ID, string(ev.Type), ev.Payload, ev.CreatedAt).Scan(&seq)
			if err != nil {
				return err
			}
			ev.SequenceID = seq
		}
	}

	return nil
}

func (s *Store) ListLedgerTransactions(ctx context.Context, matchID string, limit int) ([]ledger.Transaction, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, match_id, turn_number, source_type, source_id, dest_type, dest_id,
		       amount::text, tx_type, description, created_at
		FROM ledger_transactions
		WHERE match_id = $1
		ORDER BY created_at ASC
		LIMIT $2
	`, matchID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ledger.Transaction
	for rows.Next() {
		var lt ledger.Transaction
		var srcT, dstT, amtS, txT string
		if err := rows.Scan(
			&lt.ID, &lt.MatchID, &lt.TurnNumber, &srcT, &lt.SourceID,
			&dstT, &lt.DestID, &amtS, &txT, &lt.Description, &lt.CreatedAt,
		); err != nil {
			return nil, err
		}
		lt.SourceType = ledger.AccountType(srcT)
		lt.DestType = ledger.AccountType(dstT)
		lt.Amount = numericStringToMoney(amtS)
		lt.AmountFloat = lt.Amount.ToDollarsFloat()
		lt.TxType = ledger.TxType(txT)
		list = append(list, lt)
	}
	return list, rows.Err()
}

func (s *Store) ListEvents(ctx context.Context, matchID string, limit int) ([]engine.GameEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT sequence_id, match_id, event_type, payload, created_at
		FROM match_events_log
		WHERE match_id = $1
		ORDER BY sequence_id ASC
		LIMIT $2
	`, matchID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []engine.GameEvent
	for rows.Next() {
		var ev engine.GameEvent
		var evType string
		if err := rows.Scan(&ev.SequenceID, &ev.MatchID, &evType, &ev.Payload, &ev.CreatedAt); err != nil {
			return nil, err
		}
		ev.Type = engine.EventType(evType)
		list = append(list, ev)
	}
	return list, rows.Err()
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func maxInt(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}
