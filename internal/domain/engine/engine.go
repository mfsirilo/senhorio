package engine

import (
	"fmt"
	"math/rand"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

// DiceRoller abstracts two 6-sided dice so unit tests can inject deterministic rolls.
type DiceRoller interface {
	Roll2D6() (int, int)
}

type RandomDiceRoller struct {
	rng *rand.Rand
}

func NewRandomDiceRoller() *RandomDiceRoller {
	return &RandomDiceRoller{
		rng: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (r *RandomDiceRoller) Roll2D6() (int, int) {
	return r.rng.Intn(6) + 1, r.rng.Intn(6) + 1
}

// Engine executes authoritative state transitions on MatchState.
type Engine struct {
	Dice DiceRoller
}

func NewEngine(dice DiceRoller) *Engine {
	if dice == nil {
		dice = NewRandomDiceRoller()
	}
	return &Engine{Dice: dice}
}

// StartMatch transitions a WAITING match with >= 2 players to IN_PROGRESS.
func (e *Engine) StartMatch(m *MatchState) (TransitionResult, error) {
	if m.Status != StatusWaiting {
		return TransitionResult{}, ErrMatchAlreadyStarted
	}
	if len(m.Players) < 2 {
		return TransitionResult{}, ErrNeedMinPlayers
	}
	m.Status = StatusInProgress
	m.TurnPhase = PhaseAwaitingRoll
	m.CurrentTurn = 1
	m.CurrentPlayerOrder = 1
	m.Version++
	m.UpdatedAt = time.Now().UTC()
	m.SyncDerivedFields()

	ev := NewGameEvent(m.ID, EvtMatchStarted, map[string]any{
		"game_mode":            m.GameMode,
		"current_player_order": m.CurrentPlayerOrder,
		"players_count":        len(m.Players),
	})
	return TransitionResult{Events: []GameEvent{ev}}, nil
}

// Execute processes a single player command against MatchState atomically.
func (e *Engine) Execute(m *MatchState, cmd Command) (TransitionResult, error) {
	if m.Status != StatusInProgress {
		return TransitionResult{}, ErrMatchNotStarted
	}
	if cmd.BidAmount == 0 && cmd.BidDollars > 0 {
		cmd.BidAmount = board.Money(cmd.BidDollars * 100)
	}

	player := m.FindPlayer(cmd.PlayerID)
	if player == nil {
		return TransitionResult{}, fmt.Errorf("jogador %s não encontrado na partida", cmd.PlayerID)
	}
	if player.IsOut() {
		return TransitionResult{}, ErrPlayerOut
	}

	// Resigning is allowed at any moment, even out of turn or during an auction
	if cmd.Type == CmdResign {
		return e.handleResign(m, player)
	}

	// Auction commands can be sent by ANY active non-bankrupt player while an auction is OPEN!
	if m.TurnPhase == PhaseAuctionInProgress && (cmd.Type == CmdPlaceBid || cmd.Type == CmdPassAuction) {
		return e.handleAuctionCommand(m, player, cmd)
	}

	// All other commands require it to be this player's turn
	curr := m.CurrentPlayer()
	if curr == nil || curr.ID != player.ID {
		return TransitionResult{}, ErrNotYourTurn
	}

	bk := ledger.NewBookkeeper(m.ID, m.CurrentTurn)
	strat := StrategyForMode(m.GameMode)
	var events []GameEvent
	var err error

	switch cmd.Type {
	case CmdRollDice:
		events, err = e.handleRollDice(m, bk, strat, player)
	case CmdPayBail:
		events, err = e.handlePayBail(m, bk, player)
	case CmdUseJailCard:
		events, err = e.handleUseJailCard(m, player)
	case CmdWorkSector:
		events, err = e.handleWorkSector(m, bk, strat, player, cmd.SectorID)
	case CmdSpeculateBet:
		events, err = e.handleSpeculateBet(m, bk, player)
	case CmdBuyAsset:
		events, err = e.handleBuyAsset(m, bk, player)
	case CmdBuySector:
		events, err = e.handleBuySector(m, bk, player, cmd.SectorID)
	case CmdDeclineAsset:
		events, err = e.handleDeclineAsset(m, player)
	case CmdBuildImprovement:
		events, err = e.handleBuildImprovement(m, bk, player, cmd.BoardIndex)
	case CmdSellImprovement:
		events, err = e.handleSellImprovement(m, bk, player, cmd.BoardIndex)
	case CmdMortgageAsset:
		events, err = e.handleMortgageAsset(m, bk, player, cmd.BoardIndex)
	case CmdUnmortgageAsset:
		events, err = e.handleUnmortgageAsset(m, bk, player, cmd.BoardIndex)
	case CmdResolveInsolvency:
		events, err = e.handleResolveInsolvency(m, bk, strat, player)
	case CmdEndTurn:
		events, err = e.handleEndTurn(m, bk, strat, player)
	default:
		return TransitionResult{}, fmt.Errorf("comando desconhecido: %s", cmd.Type)
	}

	if err != nil {
		return TransitionResult{}, err
	}

	// Check if player fell into debt after any action
	if player.Balance < 0 && !player.IsOut() && player.Status != PlayerInPoorhouse {
		if !e.canPlayerLiquidateAnything(m, player.ID) {
			insEvs, insErr := strat.HandleInsolvency(m, bk, player)
			if insErr != nil {
				return TransitionResult{}, insErr
			}
			events = append(events, insEvs...)
			m.PendingAssetIndex = 0
			m.RolledDoublesExtra = false
			m.TurnPhase = PhaseManagement
		} else {
			m.TurnPhase = PhaseDebtResolution
		}
	} else if m.TurnPhase == PhaseDebtResolution && player.Balance >= 0 {
		m.TurnPhase = PhaseManagement
	}

	return finishTransition(m, bk, strat, events), nil
}

// finishTransition closes every accepted command: victory check, version bump and derived fields.
func finishTransition(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, events []GameEvent) TransitionResult {
	if active := activePlayers(m); m.Status == StatusInProgress && len(active) > 1 && !slices.ContainsFunc(active, func(p *Player) bool { return !p.IsBot }) {
		summary := "Mesa encerrada: só restaram jogadores virtuais."
		events = append(events, finishMatch(m, summary, map[string]any{
			"mode":         m.GameMode,
			"victory_type": "ABANDONED",
			"summary":      summary,
		}))
	}
	if m.Status == StatusInProgress {
		if won, summary, payload := strat.CheckVictory(m); won {
			events = append(events, finishMatch(m, summary, payload))
		}
	}

	m.Version++
	m.UpdatedAt = time.Now().UTC()
	if len(bk.Entries) > 0 {
		m.RecentTransactions = append(m.RecentTransactions, bk.Entries...)
		if len(m.RecentTransactions) > 40 {
			m.RecentTransactions = m.RecentTransactions[len(m.RecentTransactions)-40:]
		}
	}
	m.SyncDerivedFields()

	return TransitionResult{Transactions: bk.Entries, Events: events}
}

func finishMatch(m *MatchState, summary string, payload map[string]any) GameEvent {
	m.Status = StatusFinished
	m.TurnPhase = PhaseGameOver
	m.WinnerSummary = summary
	m.ActiveAuction = nil
	m.PendingAssetIndex = 0
	return NewGameEvent(m.ID, EvtGameOver, payload)
}

// ----------------------------------------------------------------------------
// Command Handlers
// ----------------------------------------------------------------------------

func (e *Engine) handleRollDice(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player) ([]GameEvent, error) {
	if m.TurnPhase != PhaseAwaitingRoll {
		return nil, ErrInvalidPhase
	}

	// Check skip_next_turn (e.g. Card C04 railroad strike)
	if player.SkipNextTurn {
		player.SkipNextTurn = false
		m.TurnPhase = PhaseManagement
		ev := NewGameEvent(m.ID, EvtDiceRolled, map[string]any{
			"player_id":   player.ID,
			"player_name": player.UserName,
			"skipped":     true,
			"reason":      "Turno pulado devido à greve nos transportes (Carta C04)",
		})
		return []GameEvent{ev}, nil
	}

	// If in Poorhouse and still below exit balance, player rests and collects aid at end of round
	if player.Status == PlayerInPoorhouse && player.Balance < board.PoorhouseExitBalance {
		m.TurnPhase = PhaseManagement
		ev := NewGameEvent(m.ID, EvtDiceRolled, map[string]any{
			"player_id":   player.ID,
			"player_name": player.UserName,
			"skipped":     true,
			"reason":      "Acolhido no Apoio Social aguardando auxílio social de reabilitação",
		})
		return []GameEvent{ev}, nil
	}
	if player.Status == PlayerInPoorhouse && player.Balance >= board.PoorhouseExitBalance {
		player.Status = PlayerActive
	}

	d1, d2 := e.Dice.Roll2D6()
	sum := d1 + d2
	isDoubles := d1 == d2
	var events []GameEvent

	// Jail handling
	if player.Status == PlayerInJail {
		if isDoubles {
			player.Status = PlayerActive
			player.JailTurns = 0
			player.ConsecutiveDoubles = 0
			events = append(events, NewGameEvent(m.ID, EvtReleasedFromJail, map[string]any{
				"player_id": player.ID,
				"reason":    "Dados duplos obtidos!",
			}))
		} else {
			player.JailTurns++
			if player.JailTurns >= 3 {
				// Compulsory $50 bail on 3rd turn
				_, _ = bk.RecordTransfer(
					ledger.AccountPlayer, player.ID, &player.Balance,
					ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
					board.JailBailFee,
					ledger.TxJailBail,
					"Fiança compulsória após 3 turnos na Prisão ($50)",
				)
				player.Status = PlayerActive
				player.JailTurns = 0
				events = append(events, NewGameEvent(m.ID, EvtReleasedFromJail, map[string]any{
					"player_id": player.ID,
					"reason":    "Fiança compulsória após 3 turnos na Prisão",
				}))
			} else {
				m.TurnPhase = PhaseManagement
				events = append(events, NewGameEvent(m.ID, EvtDiceRolled, map[string]any{
					"player_id":   player.ID,
					"player_name": player.UserName,
					"die1":        d1,
					"die2":        d2,
					"sum":         sum,
					"is_doubles":  false,
					"in_jail":     true,
					"jail_turns":  player.JailTurns,
				}))
				return events, nil
			}
		}
	} else {
		// Track consecutive doubles for normal movement
		if isDoubles {
			player.ConsecutiveDoubles++
			if player.ConsecutiveDoubles >= 3 {
				sendPlayerToJail(player)
				m.RolledDoublesExtra = false
				m.TurnPhase = PhaseManagement
				events = append(events,
					NewGameEvent(m.ID, EvtDiceRolled, map[string]any{
						"player_id":   player.ID,
						"player_name": player.UserName,
						"die1":        d1,
						"die2":        d2,
						"sum":         sum,
						"is_doubles":  true,
					}),
					NewGameEvent(m.ID, EvtSentToJail, map[string]any{
						"player_id":   player.ID,
						"player_name": player.UserName,
						"reason":      "Três duplas consecutivas!",
					}),
				)
				return events, nil
			}
			m.RolledDoublesExtra = true
		} else {
			player.ConsecutiveDoubles = 0
			m.RolledDoublesExtra = false
		}
	}

	// Move player around 1..40 perimeter
	m.TurnPhase = PhaseResolvingMovement
	oldPos := player.Position
	rawNext := oldPos + sum
	passedMotherEarth := false
	newPos := rawNext
	if rawNext > 40 {
		newPos = rawNext - 40
		passedMotherEarth = true // Either passed 40 (oldPos < 40 && rawNext > 40) or started at 40 (40 + sum > 40 -> only if full lap, wait!)
	}
	// Careful: starting at 40 and rolling 5 means rawNext = 45 -> newPos = 5. Did they COMPLETE a lap? NO! They just left Casa 40!
	// Let's handle wrap-around accurately:
	// Track positions 1..40 where 40 is the END/START of the lap:
	// If oldPos == 40, moving `sum` lands on `sum` (1..12) WITHOUT completing a lap!
	// If oldPos < 40 and oldPos + sum >= 40, they reach or pass Casa 40 and DO complete a productive lap!
	if oldPos == 40 {
		newPos = sum
		passedMotherEarth = false
	} else if oldPos+sum >= 40 {
		passedMotherEarth = true
		if oldPos+sum == 40 {
			newPos = 40
		} else {
			newPos = (oldPos + sum) - 40
		}
	} else {
		newPos = oldPos + sum
		passedMotherEarth = false
	}

	player.Position = newPos

	if passedMotherEarth {
		_, _ = bk.RecordTransfer(
			ledger.AccountBank, ledger.SystemBankID, nil,
			ledger.AccountPlayer, player.ID, &player.Balance,
			m.MotherEarthWage,
			ledger.TxMotherEarthWage,
			fmt.Sprintf("Salário produtivo ao completar a volta (%s)", m.MotherEarthWage.FormatBRLStyle()),
		)
	}

	events = append(events, NewGameEvent(m.ID, EvtDiceRolled, map[string]any{
		"player_id":           player.ID,
		"player_name":         player.UserName,
		"die1":                d1,
		"die2":                d2,
		"sum":                 sum,
		"is_doubles":          isDoubles,
		"from_position":       oldPos,
		"to_position":         newPos,
		"passed_mother_earth": passedMotherEarth,
	}))

	landEvs, err := e.resolveLanding(m, bk, strat, player, newPos)
	if err != nil {
		return nil, err
	}
	events = append(events, landEvs...)
	return events, nil
}

func (e *Engine) resolveLanding(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player, pos int) ([]GameEvent, error) {
	nodeSpec, err := board.GetNode(pos)
	if err != nil {
		return nil, err
	}

	var events []GameEvent
	m.PendingAssetIndex = 0

	switch nodeSpec.Type {
	case board.NodeStart, board.NodeParkAndPoorhouse:
		m.TurnPhase = PhaseManagement

	case board.NodeGoToJail:
		sendPlayerToJail(player)
		m.RolledDoublesExtra = false
		m.TurnPhase = PhaseManagement
		events = append(events, NewGameEvent(m.ID, EvtSentToJail, map[string]any{
			"player_id":   player.ID,
			"player_name": player.UserName,
			"from_node":   pos,
			"node_name":   nodeSpec.NamePT,
			"reason":      fmt.Sprintf("Invasão de %s — enviado diretamente para a Prisão!", nodeSpec.NamePT),
		}))

	case board.NodeJailAndNecessity:
		// Landing on Casa 10 by normal movement pays $10 Shelter Absolute Necessity!
		destType, destID, destBal := necessityRecipient(m)
		_, _ = bk.RecordTransfer(
			ledger.AccountPlayer, player.ID, &player.Balance,
			destType, destID, destBal,
			nodeSpec.BaseRentOrFee,
			ledger.TxAbsoluteNecessity,
			"Pagamento de Necessidade Absoluta: Abrigo e Moradia ($10)",
		)
		m.TurnPhase = PhaseManagement

	case board.NodeAbsoluteNec:
		destType, destID, destBal := necessityRecipient(m)
		_, _ = bk.RecordTransfer(
			ledger.AccountPlayer, player.ID, &player.Balance,
			destType, destID, destBal,
			nodeSpec.BaseRentOrFee,
			ledger.TxAbsoluteNecessity,
			fmt.Sprintf("Pagamento de Necessidade Absoluta: %s (%s)", nodeSpec.NamePT, nodeSpec.BaseRentOrFee.FormatBRLStyle()),
		)
		m.TurnPhase = PhaseManagement

	case board.NodeTaxOrFee:
		// Casa 39: Imposto sobre Artigos de Luxo ($75)
		destType, destID, destBal := necessityRecipient(m)
		_, _ = bk.RecordTransfer(
			ledger.AccountPlayer, player.ID, &player.Balance,
			destType, destID, destBal,
			nodeSpec.BaseRentOrFee,
			ledger.TxLuxuryTax,
			fmt.Sprintf("Pagamento de %s (%s)", nodeSpec.NamePT, nodeSpec.BaseRentOrFee.FormatBRLStyle()),
		)
		m.TurnPhase = PhaseManagement

	case board.NodeActionCard:
		cardEvs, err := e.drawAndApplyActionCard(m, bk, strat, player)
		if err != nil {
			return nil, err
		}
		events = append(events, cardEvs...)

	case board.NodeSpeculation:
		asset := m.FindAssetByNode(pos)
		if asset != nil && asset.OwnerPlayerID == nil && !asset.IsPubliclyOwned {
			m.PendingAssetIndex = pos
			m.TurnPhase = PhaseAwaitingDecision
		} else {
			m.TurnPhase = PhaseManagement
		}

	case board.NodeLandLot, board.NodeRailroad, board.NodeUtility:
		asset := m.FindAssetByNode(pos)
		if asset == nil {
			m.TurnPhase = PhaseManagement
			return events, nil
		}
		if asset.OwnerPlayerID == nil && !asset.IsPubliclyOwned {
			m.PendingAssetIndex = pos
			m.TurnPhase = PhaseAwaitingDecision
			return events, nil
		}

		// Owned by another player (or in Georgist mode, even if owned by self? Note: self-owned land lot has no tenant rent;
		// if owned by another player, calculate and split rent!)
		if asset.OwnerPlayerID != nil && *asset.OwnerPlayerID != player.ID && !asset.IsMortgaged && !asset.IsPubliclyOwned {
			breakdown := strat.CalculateNodeRent(m, nodeSpec, asset)
			if breakdown.TotalCharge > 0 {
				if breakdown.ToPublicTreasury > 0 {
					_, _ = bk.RecordTransfer(
						ledger.AccountPlayer, player.ID, &player.Balance,
						ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
						breakdown.ToPublicTreasury,
						ledger.TxLandRent,
						fmt.Sprintf("Aluguel da terra de %s recolhido ao Tesouro Público", nodeSpec.NamePT),
					)
				}
				if breakdown.ToOwner > 0 && breakdown.OwnerPlayerID != nil {
					owner := m.FindPlayer(*breakdown.OwnerPlayerID)
					if owner != nil && !owner.IsOut() {
						txKind := ledger.TxImprovementRent
						if nodeSpec.Type != board.NodeLandLot || m.GameMode == ModeMonopolist {
							txKind = ledger.TxServiceTariff
							if nodeSpec.Type == board.NodeLandLot {
								txKind = ledger.TxLandRent
							}
						}
						_, _ = bk.RecordTransfer(
							ledger.AccountPlayer, player.ID, &player.Balance,
							ledger.AccountPlayer, owner.ID, &owner.Balance,
							breakdown.ToOwner,
							txKind,
							fmt.Sprintf("Pagamento a %s pelo uso de %s", owner.UserName, nodeSpec.NamePT),
						)
					}
				}
				events = append(events, NewGameEvent(m.ID, EvtRentSplitPaid, map[string]any{
					"tenant_player_id":   player.ID,
					"tenant_name":        player.UserName,
					"owner_player_id":    breakdown.OwnerPlayerID,
					"board_index":        pos,
					"node_name":          nodeSpec.NamePT,
					"total_paid":         breakdown.TotalCharge.ToDollarsFloat(),
					"to_owner":           breakdown.ToOwner.ToDollarsFloat(),
					"to_public_treasury": breakdown.ToPublicTreasury.ToDollarsFloat(),
					"land_rent":          breakdown.LandRent.ToDollarsFloat(),
					"improvement_rent":   breakdown.ImprovementRent.ToDollarsFloat(),
				}))
			}
		}
		m.TurnPhase = PhaseManagement
	}

	return events, nil
}

// necessityRecipient sends public taxes/necessities to PublicTreasury in ANTI_MONOPOLIST or Bank in MONOPOLIST.
func necessityRecipient(m *MatchState) (ledger.AccountType, string, *board.Money) {
	if m.GameMode == ModeAntiMonopolist {
		return ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance
	}
	return ledger.AccountBank, ledger.SystemBankID, nil
}

func sendPlayerToJail(player *Player) {
	player.Position = 10
	player.Status = PlayerInJail
	player.JailTurns = 0
	player.ConsecutiveDoubles = 0
}

func (e *Engine) drawAndApplyActionCard(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player) ([]GameEvent, error) {
	if len(m.DeckOrder) == 0 {
		m.TurnPhase = PhaseManagement
		return nil, nil
	}
	cardID := m.DeckOrder[m.DeckCursor%len(m.DeckOrder)]
	m.DeckCursor = (m.DeckCursor + 1) % len(m.DeckOrder)

	card, ok := board.GetActionCard(cardID)
	if !ok {
		m.TurnPhase = PhaseManagement
		return nil, nil
	}

	var events []GameEvent
	events = append(events, NewGameEvent(m.ID, EvtCardDrawn, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"card_id":     card.ID,
		"card_text":   card.Text,
		"action_type": card.ActionType,
	}))

	switch card.ActionType {
	case board.CardCreditPlayer:
		_, _ = bk.RecordTransfer(
			ledger.AccountBank, ledger.SystemBankID, nil,
			ledger.AccountPlayer, player.ID, &player.Balance,
			card.Amount,
			ledger.TxActionCardEffect,
			fmt.Sprintf("Carta %s: %s", card.ID, card.Text),
		)
		m.TurnPhase = PhaseManagement

	case board.CardDebitPlayer:
		destType, destID, destBal := necessityRecipient(m)
		_, _ = bk.RecordTransfer(
			ledger.AccountPlayer, player.ID, &player.Balance,
			destType, destID, destBal,
			card.Amount,
			ledger.TxActionCardEffect,
			fmt.Sprintf("Carta %s: %s", card.ID, card.Text),
		)
		m.TurnPhase = PhaseManagement

	case board.CardPaySectorOwnerOrBank:
		sec := m.FindSector(card.TargetSector)
		if sec != nil && sec.OwnerPlayerID != nil && *sec.OwnerPlayerID != player.ID && !sec.IsNationalized {
			owner := m.FindPlayer(*sec.OwnerPlayerID)
			if owner != nil && !owner.IsOut() {
				_, _ = bk.RecordTransfer(
					ledger.AccountPlayer, player.ID, &player.Balance,
					ledger.AccountPlayer, owner.ID, &owner.Balance,
					card.Amount,
					ledger.TxActionCardEffect,
					fmt.Sprintf("Carta %s paga ao concessionário %s", card.ID, owner.UserName),
				)
				m.TurnPhase = PhaseManagement
				return events, nil
			}
		}
		if sec == nil || sec.OwnerPlayerID == nil || *sec.OwnerPlayerID != player.ID {
			_, _ = bk.RecordTransfer(
				ledger.AccountPlayer, player.ID, &player.Balance,
				ledger.AccountBank, ledger.SystemBankID, nil,
				card.Amount,
				ledger.TxActionCardEffect,
				fmt.Sprintf("Carta %s paga ao Banco", card.ID),
			)
		}
		m.TurnPhase = PhaseManagement

	case board.CardSendToJail:
		sendPlayerToJail(player)
		m.RolledDoublesExtra = false
		m.TurnPhase = PhaseManagement
		events = append(events, NewGameEvent(m.ID, EvtSentToJail, map[string]any{
			"player_id":   player.ID,
			"player_name": player.UserName,
			"reason":      card.Text,
		}))

	case board.CardSkipNextTurn:
		player.SkipNextTurn = true
		m.TurnPhase = PhaseManagement

	case board.CardPayPerLandLotToTreasury:
		lotCount := 0
		for _, a := range m.Assets {
			if a.AssetType == string(board.NodeLandLot) && a.OwnerPlayerID != nil && *a.OwnerPlayerID == player.ID && !a.IsPubliclyOwned {
				lotCount++
			}
		}
		totalTax := card.Amount * board.Money(lotCount)
		if totalTax > 0 {
			_, _ = bk.RecordTransfer(
				ledger.AccountPlayer, player.ID, &player.Balance,
				ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
				totalTax,
				ledger.TxActionCardEffect,
				fmt.Sprintf("Carta %s: Imposto Único sobre %d terrenos (%s)", card.ID, lotCount, totalTax.FormatBRLStyle()),
			)
		}
		m.TurnPhase = PhaseManagement

	case board.CardGrantItem:
		player.Inventory = append(player.Inventory, InventoryItem{
			ID:             uuid.NewString(),
			PlayerID:       player.ID,
			ItemType:       card.ItemGranted,
			AcquiredAtTurn: m.CurrentTurn,
		})
		m.TurnPhase = PhaseManagement

	case board.CardMoveToNode:
		player.Position = card.TargetNode
		if card.CollectPassGo {
			_, _ = bk.RecordTransfer(
				ledger.AccountBank, ledger.SystemBankID, nil,
				ledger.AccountPlayer, player.ID, &player.Balance,
				m.MotherEarthWage,
				ledger.TxMotherEarthWage,
				fmt.Sprintf("Carta %s: Salário da volta (%s)", card.ID, m.MotherEarthWage.FormatBRLStyle()),
			)
			m.TurnPhase = PhaseManagement
		} else {
			landEvs, err := e.resolveLanding(m, bk, strat, player, card.TargetNode)
			if err != nil {
				return nil, err
			}
			events = append(events, landEvs...)
		}

	case board.CardPayNodeOwnerOrTreasury:
		asset := m.FindAssetByNode(card.TargetNode)
		if asset != nil && asset.OwnerPlayerID != nil && *asset.OwnerPlayerID != player.ID && !asset.IsMortgaged && !asset.IsPubliclyOwned {
			owner := m.FindPlayer(*asset.OwnerPlayerID)
			if owner != nil && !owner.IsOut() {
				_, _ = bk.RecordTransfer(
					ledger.AccountPlayer, player.ID, &player.Balance,
					ledger.AccountPlayer, owner.ID, &owner.Balance,
					card.Amount,
					ledger.TxActionCardEffect,
					fmt.Sprintf("Carta %s paga ao dono da Bolsa (%s)", card.ID, owner.UserName),
				)
				m.TurnPhase = PhaseManagement
				return events, nil
			}
		}
		if asset == nil || asset.OwnerPlayerID == nil || *asset.OwnerPlayerID != player.ID {
			_, _ = bk.RecordTransfer(
				ledger.AccountPlayer, player.ID, &player.Balance,
				ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
				card.Amount,
				ledger.TxActionCardEffect,
				fmt.Sprintf("Carta %s recolhida ao Tesouro Público", card.ID),
			)
		}
		m.TurnPhase = PhaseManagement

	case board.CardCreditFromTreasuryOrBank:
		if m.Treasury.FundBalance >= card.Amount {
			_, _ = bk.RecordTransfer(
				ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
				ledger.AccountPlayer, player.ID, &player.Balance,
				card.Amount,
				ledger.TxActionCardEffect,
				fmt.Sprintf("Carta %s paga pelo Tesouro Público", card.ID),
			)
			m.Treasury.TotalDividendsPaid += card.Amount
		} else {
			_, _ = bk.RecordTransfer(
				ledger.AccountBank, ledger.SystemBankID, nil,
				ledger.AccountPlayer, player.ID, &player.Balance,
				card.Amount,
				ledger.TxActionCardEffect,
				fmt.Sprintf("Carta %s paga pelo Banco", card.ID),
			)
		}
		m.TurnPhase = PhaseManagement
	}

	return events, nil
}

func (e *Engine) handlePayBail(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error) {
	if player.Status != PlayerInJail || m.TurnPhase != PhaseAwaitingRoll {
		return nil, ErrInvalidPhase
	}
	if player.Balance < board.JailBailFee {
		return nil, ErrInsufficientFunds
	}
	destType, destID, destBal := necessityRecipient(m)
	_, err := bk.RecordTransfer(
		ledger.AccountPlayer, player.ID, &player.Balance,
		destType, destID, destBal,
		board.JailBailFee,
		ledger.TxJailBail,
		"Pagamento voluntário de fiança para sair da Prisão ($50)",
	)
	if err != nil {
		return nil, err
	}
	player.Status = PlayerActive
	player.JailTurns = 0

	ev := NewGameEvent(m.ID, EvtReleasedFromJail, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"reason":      "Fiança de $50 paga!",
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleUseJailCard(m *MatchState, player *Player) ([]GameEvent, error) {
	if player.Status != PlayerInJail || m.TurnPhase != PhaseAwaitingRoll {
		return nil, ErrInvalidPhase
	}
	idx := -1
	for i, item := range player.Inventory {
		if item.ItemType == board.ItemGetOutOfJailCard {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("jogador não possui carta de Habeas Corpus")
	}
	player.Inventory = slices.Delete(player.Inventory, idx, idx+1)
	player.Status = PlayerActive
	player.JailTurns = 0

	ev := NewGameEvent(m.ID, EvtReleasedFromJail, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"reason":      "Habeas Corpus (Carta C06) utilizado!",
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleWorkSector(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player, requestedSector board.SectorID) ([]GameEvent, error) {
	if m.TurnPhase != PhaseAwaitingDecision && m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseAwaitingRoll {
		return nil, ErrInvalidPhase
	}
	if player.Status == PlayerInJail || player.Status == PlayerInPoorhouse {
		return nil, fmt.Errorf("jogador detido ou no Apoio Social não pode trabalhar em setor externo")
	}
	if m.WorkedThisTurn {
		return nil, fmt.Errorf("você já trabalhou em um Setor Produtivo neste turno")
	}

	adjSpec, ok := board.AdjacentSectorForPosition(player.Position)
	if !ok {
		return nil, fmt.Errorf("sua posição atual (Casa %d) não é adjacente a um dos 4 Setores Produtivos", player.Position)
	}
	if requestedSector != "" && requestedSector != adjSpec.ID {
		return nil, fmt.Errorf("na Casa %d você só está adjacente ao setor %s", player.Position, adjSpec.NamePT)
	}

	secState := m.FindSector(adjSpec.ID)
	if secState == nil {
		return nil, fmt.Errorf("estado do setor %s não encontrado", adjSpec.ID)
	}

	evs, err := strat.PayLaborSector(m, bk, player, adjSpec, secState)
	if err != nil {
		return nil, err
	}
	m.WorkedThisTurn = true
	return evs, nil
}

func (e *Engine) handleSpeculateBet(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error) {
	if player.Position != 8 {
		return nil, fmt.Errorf("apenas jogadores na Casa 8 (Bolsa Cripto) podem especular")
	}
	if m.TurnPhase != PhaseAwaitingDecision && m.TurnPhase != PhaseManagement {
		return nil, ErrInvalidPhase
	}
	if m.SpeculatedThisTurn {
		return nil, fmt.Errorf("apenas uma aposta na Bolsa Cripto é permitida por turno")
	}
	if player.Balance < board.SpeculationAnte {
		return nil, ErrInsufficientFunds
	}

	d1, d2 := e.Dice.Roll2D6()
	sum := d1 + d2
	m.SpeculatedThisTurn = true

	outcome := "PUSH"
	var netDelta board.Money = 0

	if sum == 7 || sum == 11 {
		// Wins double (+$20 net profit)
		outcome = "WIN"
		netDelta = board.SpeculationAnte * 2
		_, _ = bk.RecordTransfer(
			ledger.AccountBank, ledger.SystemBankID, nil,
			ledger.AccountPlayer, player.ID, &player.Balance,
			netDelta,
			ledger.TxSpeculationPayout,
			fmt.Sprintf("Ganho na Bolsa Cripto (soma %d -> +%s)", sum, netDelta.FormatBRLStyle()),
		)
	} else if sum == 2 || sum == 3 || sum == 12 {
		// Loses ante ($10) to owner of Casa 8 or PublicTreasury
		outcome = "LOSS"
		netDelta = -board.SpeculationAnte
		asset8 := m.FindAssetByNode(8)
		paidOwner := false
		if asset8 != nil && asset8.OwnerPlayerID != nil && *asset8.OwnerPlayerID != player.ID && !asset8.IsMortgaged && !asset8.IsPubliclyOwned {
			owner := m.FindPlayer(*asset8.OwnerPlayerID)
			if owner != nil && !owner.IsOut() {
				_, _ = bk.RecordTransfer(
					ledger.AccountPlayer, player.ID, &player.Balance,
					ledger.AccountPlayer, owner.ID, &owner.Balance,
					board.SpeculationAnte,
					ledger.TxSpeculationAnte,
					fmt.Sprintf("Perda na Bolsa Cripto (soma %d) paga a %s", sum, owner.UserName),
				)
				paidOwner = true
			}
		}
		if !paidOwner {
			destType, destID, destBal := necessityRecipient(m)
			_, _ = bk.RecordTransfer(
				ledger.AccountPlayer, player.ID, &player.Balance,
				destType, destID, destBal,
				board.SpeculationAnte,
				ledger.TxSpeculationAnte,
				fmt.Sprintf("Perda na Bolsa Cripto (soma %d) recolhida ao fundo", sum),
			)
		}
	}

	ev := NewGameEvent(m.ID, EvtSpeculationResolved, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"die1":        d1,
		"die2":        d2,
		"sum":         sum,
		"outcome":     outcome,
		"net_dollars": netDelta.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleBuyAsset(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error) {
	if m.TurnPhase != PhaseAwaitingDecision || m.PendingAssetIndex == 0 {
		return nil, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(m.PendingAssetIndex)
	if asset == nil || asset.OwnerPlayerID != nil || asset.IsPubliclyOwned {
		return nil, ErrAssetNotAvailable
	}
	spec, err := board.GetNode(asset.BoardIndex)
	if err != nil {
		return nil, err
	}
	if player.Balance < spec.PurchasePrice {
		return nil, ErrInsufficientFunds
	}

	_, err = bk.RecordTransfer(
		ledger.AccountPlayer, player.ID, &player.Balance,
		ledger.AccountBank, ledger.SystemBankID, nil,
		spec.PurchasePrice,
		ledger.TxAssetPurchase,
		fmt.Sprintf("Aquisição de %s (%s)", spec.NamePT, spec.PurchasePrice.FormatBRLStyle()),
	)
	if err != nil {
		return nil, err
	}

	ownerID := player.ID
	asset.OwnerPlayerID = &ownerID
	m.PendingAssetIndex = 0
	m.TurnPhase = PhaseManagement

	ev := NewGameEvent(m.ID, EvtAssetPurchased, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"board_index": spec.Index,
		"asset_name":  spec.NamePT,
		"price":       spec.PurchasePrice.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

// checkBuySector tells whether the player can buy the adjacent sector now.
func checkBuySector(m *MatchState, player *Player, sectorID board.SectorID) (*LaborSectorState, board.LaborSectorSpec, error) {
	if m.TurnPhase != PhaseAwaitingDecision && m.TurnPhase != PhaseManagement {
		return nil, board.LaborSectorSpec{}, ErrInvalidPhase
	}
	adjSpec, ok := board.AdjacentSectorForPosition(player.Position)
	if !ok {
		return nil, adjSpec, fmt.Errorf("você precisa estar em uma casa adjacente ao setor para adquirir sua concessão")
	}
	if sectorID != "" && sectorID != adjSpec.ID {
		return nil, adjSpec, fmt.Errorf("você só pode adquirir o setor adjacente (%s)", adjSpec.NamePT)
	}
	if !adjSpec.Purchasable {
		return nil, adjSpec, fmt.Errorf("%s é Terra Livre e não pode ser privatizada", adjSpec.NamePT)
	}
	secState := m.FindSector(adjSpec.ID)
	if secState == nil || secState.OwnerPlayerID != nil || secState.IsNationalized || m.Treasury.SectorsNationalized {
		return nil, adjSpec, ErrAssetNotAvailable
	}
	if player.Balance < adjSpec.PurchasePrice {
		return nil, adjSpec, ErrInsufficientFunds
	}
	return secState, adjSpec, nil
}

func (e *Engine) handleBuySector(m *MatchState, bk *ledger.Bookkeeper, player *Player, sectorID board.SectorID) ([]GameEvent, error) {
	secState, adjSpec, err := checkBuySector(m, player, sectorID)
	if err != nil {
		return nil, err
	}

	_, err = bk.RecordTransfer(
		ledger.AccountPlayer, player.ID, &player.Balance,
		ledger.AccountBank, ledger.SystemBankID, nil,
		adjSpec.PurchasePrice,
		ledger.TxAssetPurchase,
		fmt.Sprintf("Aquisição de concessão do setor %s (%s)", adjSpec.NamePT, adjSpec.PurchasePrice.FormatBRLStyle()),
	)
	if err != nil {
		return nil, err
	}
	ownerID := player.ID
	secState.OwnerPlayerID = &ownerID

	ev := NewGameEvent(m.ID, EvtAssetPurchased, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"sector_id":   adjSpec.ID,
		"asset_name":  adjSpec.NamePT,
		"price":       adjSpec.PurchasePrice.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleDeclineAsset(m *MatchState, player *Player) ([]GameEvent, error) {
	if m.TurnPhase != PhaseAwaitingDecision || m.PendingAssetIndex == 0 {
		return nil, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(m.PendingAssetIndex)
	if asset == nil {
		m.PendingAssetIndex = 0
		m.TurnPhase = PhaseManagement
		return nil, nil
	}
	spec, _ := board.GetNode(asset.BoardIndex)

	assetID := asset.ID
	m.ActiveAuction = &AuctionState{
		ID:              uuid.NewString(),
		MatchID:         m.ID,
		AssetID:         &assetID,
		BoardIndex:      asset.BoardIndex,
		HighestBid:      0,
		HighestBidderID: nil,
		PassedPlayerIDs: []string{},
		ExpiresAt:       auctionDeadline(),
		Status:          "OPEN",
	}
	m.TurnPhase = PhaseAuctionInProgress

	ev := NewGameEvent(m.ID, EvtAuctionStarted, map[string]any{
		"auction_id":      m.ActiveAuction.ID,
		"declined_by":     player.ID,
		"board_index":     asset.BoardIndex,
		"asset_name":      spec.NamePT,
		"reference_price": spec.PurchasePrice.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleAuctionCommand(m *MatchState, player *Player, cmd Command) (TransitionResult, error) {
	auc := m.ActiveAuction
	if auc == nil || auc.Status != "OPEN" {
		return TransitionResult{}, ErrInvalidPhase
	}
	bk := ledger.NewBookkeeper(m.ID, m.CurrentTurn)
	var events []GameEvent

	if cmd.Type == CmdPlaceBid {
		if cmd.BidAmount <= auc.HighestBid {
			return TransitionResult{}, fmt.Errorf("o lance deve ser maior que o lance atual (%s)", auc.HighestBid.FormatBRLStyle())
		}
		if player.Balance < cmd.BidAmount {
			return TransitionResult{}, ErrInsufficientFunds
		}
		bidderID := player.ID
		auc.HighestBid = cmd.BidAmount
		auc.HighestBidderID = &bidderID
		auc.ExpiresAt = auctionDeadline()
		// Remove from passed list if they previously had not locked out
		auc.PassedPlayerIDs = slices.DeleteFunc(auc.PassedPlayerIDs, func(id string) bool { return id == player.ID })

		events = append(events, NewGameEvent(m.ID, EvtAuctionBidPlaced, map[string]any{
			"auction_id":  auc.ID,
			"board_index": auc.BoardIndex,
			"player_id":   player.ID,
			"player_name": player.UserName,
			"bid_amount":  auc.HighestBid.ToDollarsFloat(),
		}))
	} else if cmd.Type == CmdPassAuction {
		if !slices.Contains(auc.PassedPlayerIDs, player.ID) {
			auc.PassedPlayerIDs = append(auc.PassedPlayerIDs, player.ID)
		}
	}

	return finishAuctionStep(m, bk, events)
}

// finishAuctionStep closes the auction if nobody is left to bid and runs the common end of a transition.
func finishAuctionStep(m *MatchState, bk *ledger.Bookkeeper, events []GameEvent) (TransitionResult, error) {
	closeEvs, err := settleAuctionIfDone(m, bk)
	if err != nil {
		return TransitionResult{}, err
	}
	events = append(events, closeEvs...)

	strat := StrategyForMode(m.GameMode)
	turnEvs, err := skipTurnIfCurrentIsOut(m, bk, strat)
	if err != nil {
		return TransitionResult{}, err
	}
	events = append(events, turnEvs...)
	return finishTransition(m, bk, strat, events), nil
}

// settleAuctionIfDone closes the open auction when nobody is left to bid:
//   - everyone passed with no bids -> CANCELLED
//   - there is a highest bidder and all other players still in the match passed -> CLOSED & SOLD
func settleAuctionIfDone(m *MatchState, bk *ledger.Bookkeeper) ([]GameEvent, error) {
	auc := m.ActiveAuction
	for _, p := range activePlayers(m) {
		isLeader := auc.HighestBidderID != nil && p.ID == *auc.HighestBidderID
		if !isLeader && !slices.Contains(auc.PassedPlayerIDs, p.ID) {
			return nil, nil
		}
	}

	var events []GameEvent
	if auc.HighestBidderID != nil && auc.AssetID != nil {
		winner := m.FindPlayer(*auc.HighestBidderID)
		asset := m.FindAssetByID(*auc.AssetID)
		if winner != nil && asset != nil {
			spec, _ := board.GetNode(asset.BoardIndex)
			_, err := bk.RecordTransfer(
				ledger.AccountPlayer, winner.ID, &winner.Balance,
				ledger.AccountBank, ledger.SystemBankID, nil,
				auc.HighestBid,
				ledger.TxAuctionPurchase,
				fmt.Sprintf("Arremate em leilão de %s por %s", spec.NamePT, auc.HighestBid.FormatBRLStyle()),
			)
			if err != nil {
				return nil, err
			}
			wID := winner.ID
			asset.OwnerPlayerID = &wID
			auc.Status = "CLOSED"
			events = append(events, NewGameEvent(m.ID, EvtAuctionClosed, map[string]any{
				"auction_id":       auc.ID,
				"board_index":      asset.BoardIndex,
				"asset_name":       spec.NamePT,
				"winner_player_id": winner.ID,
				"winner_name":      winner.UserName,
				"winning_bid":      auc.HighestBid.ToDollarsFloat(),
			}))
		}
	} else {
		auc.Status = "CANCELLED"
		events = append(events, NewGameEvent(m.ID, EvtAuctionClosed, map[string]any{
			"auction_id":       auc.ID,
			"board_index":      auc.BoardIndex,
			"winner_player_id": nil,
			"winning_bid":      0,
		}))
	}
	m.ActiveAuction = nil
	m.PendingAssetIndex = 0
	m.TurnPhase = PhaseManagement
	return events, nil
}

// checkBuild tells whether the player can build on the lot now.
func checkBuild(m *MatchState, player *Player, boardIndex int) (*AssetState, board.BoardNodeSpec, error) {
	spec, err := board.GetNode(boardIndex)
	if m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseAwaitingDecision {
		return nil, spec, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(boardIndex)
	if asset == nil || asset.OwnerPlayerID == nil || *asset.OwnerPlayerID != player.ID || asset.IsMortgaged || asset.IsPubliclyOwned {
		return nil, spec, fmt.Errorf("você não possui este lote livre de hipoteca")
	}
	if err != nil || spec.Type != board.NodeLandLot {
		return nil, spec, fmt.Errorf("apenas lotes de terra (LAND_LOT) permitem construir benfeitorias")
	}
	if asset.ImprovementsCount >= 5 {
		return nil, spec, fmt.Errorf("limite máximo de 5 benfeitorias atingido neste lote")
	}
	if player.Balance < spec.ImprovementCost {
		return nil, spec, ErrInsufficientFunds
	}

	// In MONOPOLIST mode, must own all lots in the group to build;
	// In ANTI_MONOPOLIST mode, any landowner is encouraged to build improvements on their land,
	// and if they own multiple lots in the same group, improvements must be built uniformly!
	if m.GameMode == ModeMonopolist && !ownsEntireGroup(m, player.ID, spec.Group) {
		return nil, spec, fmt.Errorf("no modo Monopolista é necessário possuir todos os lotes do %s para construir", spec.Group)
	}

	// Uniform build rule across owned lots of the same group
	minImp := asset.ImprovementsCount
	for _, idx := range board.GroupNodes(spec.Group) {
		other := m.FindAssetByNode(idx)
		if other != nil && other.OwnerPlayerID != nil && *other.OwnerPlayerID == player.ID && !other.IsMortgaged {
			if other.ImprovementsCount < minImp {
				minImp = other.ImprovementsCount
			}
		}
	}
	if asset.ImprovementsCount > minImp {
		return nil, spec, ErrUniformBuildRule
	}
	return asset, spec, nil
}

func (e *Engine) handleBuildImprovement(m *MatchState, bk *ledger.Bookkeeper, player *Player, boardIndex int) ([]GameEvent, error) {
	asset, spec, err := checkBuild(m, player, boardIndex)
	if err != nil {
		return nil, err
	}

	_, err = bk.RecordTransfer(
		ledger.AccountPlayer, player.ID, &player.Balance,
		ledger.AccountBank, ledger.SystemBankID, nil,
		spec.ImprovementCost,
		ledger.TxBuildImprovement,
		fmt.Sprintf("Construção de benfeitoria (nível %d) em %s", asset.ImprovementsCount+1, spec.NamePT),
	)
	if err != nil {
		return nil, err
	}
	asset.ImprovementsCount++

	ev := NewGameEvent(m.ID, EvtImprovementChanged, map[string]any{
		"player_id":          player.ID,
		"board_index":        boardIndex,
		"node_name":          spec.NamePT,
		"improvements_count": asset.ImprovementsCount,
		"action":             "BUILT",
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleSellImprovement(m *MatchState, bk *ledger.Bookkeeper, player *Player, boardIndex int) ([]GameEvent, error) {
	if m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseDebtResolution && m.TurnPhase != PhaseAwaitingDecision {
		return nil, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(boardIndex)
	if asset == nil || asset.OwnerPlayerID == nil || *asset.OwnerPlayerID != player.ID || asset.ImprovementsCount <= 0 {
		return nil, fmt.Errorf("nenhuma benfeitoria disponível para venda neste lote")
	}
	spec, err := board.GetNode(boardIndex)
	if err != nil {
		return nil, err
	}

	// Uniform sell rule across owned lots in group
	maxImp := asset.ImprovementsCount
	for _, idx := range board.GroupNodes(spec.Group) {
		other := m.FindAssetByNode(idx)
		if other != nil && other.OwnerPlayerID != nil && *other.OwnerPlayerID == player.ID {
			if other.ImprovementsCount > maxImp {
				maxImp = other.ImprovementsCount
			}
		}
	}
	if asset.ImprovementsCount < maxImp {
		return nil, ErrUniformBuildRule
	}

	refund := spec.ImprovementCost / 2
	_, err = bk.RecordTransfer(
		ledger.AccountBank, ledger.SystemBankID, nil,
		ledger.AccountPlayer, player.ID, &player.Balance,
		refund,
		ledger.TxSellImprovement,
		fmt.Sprintf("Venda de benfeitoria em %s por 50%% do custo (%s)", spec.NamePT, refund.FormatBRLStyle()),
	)
	if err != nil {
		return nil, err
	}
	asset.ImprovementsCount--

	ev := NewGameEvent(m.ID, EvtImprovementChanged, map[string]any{
		"player_id":          player.ID,
		"board_index":        boardIndex,
		"node_name":          spec.NamePT,
		"improvements_count": asset.ImprovementsCount,
		"action":             "SOLD",
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleMortgageAsset(m *MatchState, bk *ledger.Bookkeeper, player *Player, boardIndex int) ([]GameEvent, error) {
	if m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseDebtResolution && m.TurnPhase != PhaseAwaitingDecision {
		return nil, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(boardIndex)
	if asset == nil || asset.OwnerPlayerID == nil || *asset.OwnerPlayerID != player.ID || asset.IsMortgaged || asset.IsPubliclyOwned {
		return nil, fmt.Errorf("este ativo não pode ser hipotecado")
	}
	if asset.ImprovementsCount > 0 {
		return nil, fmt.Errorf("venda as benfeitorias do lote antes de hipotecá-lo")
	}
	spec, err := board.GetNode(boardIndex)
	if err != nil {
		return nil, err
	}

	loan := (spec.PurchasePrice * board.MortgageRatePercent) / 100
	_, err = bk.RecordTransfer(
		ledger.AccountBank, ledger.SystemBankID, nil,
		ledger.AccountPlayer, player.ID, &player.Balance,
		loan,
		ledger.TxMortgageLoan,
		fmt.Sprintf("Hipoteca de %s (+%s)", spec.NamePT, loan.FormatBRLStyle()),
	)
	if err != nil {
		return nil, err
	}
	asset.IsMortgaged = true

	ev := NewGameEvent(m.ID, EvtMortgageChanged, map[string]any{
		"player_id":    player.ID,
		"board_index":  boardIndex,
		"node_name":    spec.NamePT,
		"is_mortgaged": true,
		"amount":       loan.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) handleUnmortgageAsset(m *MatchState, bk *ledger.Bookkeeper, player *Player, boardIndex int) ([]GameEvent, error) {
	if m.TurnPhase != PhaseManagement && m.TurnPhase != PhaseAwaitingDecision {
		return nil, ErrInvalidPhase
	}
	asset := m.FindAssetByNode(boardIndex)
	if asset == nil || asset.OwnerPlayerID == nil || *asset.OwnerPlayerID != player.ID || !asset.IsMortgaged {
		return nil, fmt.Errorf("este ativo não está hipotecado")
	}
	spec, err := board.GetNode(boardIndex)
	if err != nil {
		return nil, err
	}

	payoff := mortgagePayoff(spec)
	if player.Balance < payoff {
		return nil, ErrInsufficientFunds
	}

	_, err = bk.RecordTransfer(
		ledger.AccountPlayer, player.ID, &player.Balance,
		ledger.AccountBank, ledger.SystemBankID, nil,
		payoff,
		ledger.TxUnmortgagePayoff,
		fmt.Sprintf("Resgate de hipoteca de %s com 10%% de juros (%s)", spec.NamePT, payoff.FormatBRLStyle()),
	)
	if err != nil {
		return nil, err
	}
	asset.IsMortgaged = false

	ev := NewGameEvent(m.ID, EvtMortgageChanged, map[string]any{
		"player_id":    player.ID,
		"board_index":  boardIndex,
		"node_name":    spec.NamePT,
		"is_mortgaged": false,
		"amount":       payoff.ToDollarsFloat(),
	})
	return []GameEvent{ev}, nil
}

func (e *Engine) canPlayerLiquidateAnything(m *MatchState, playerID string) bool {
	for _, a := range m.Assets {
		if a.OwnerPlayerID != nil && *a.OwnerPlayerID == playerID && !a.IsPubliclyOwned {
			if a.ImprovementsCount > 0 || !a.IsMortgaged {
				return true
			}
		}
	}
	return false
}

func (e *Engine) handleResolveInsolvency(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player) ([]GameEvent, error) {
	if m.TurnPhase != PhaseDebtResolution || player.Balance >= 0 {
		return nil, ErrInvalidPhase
	}
	evs, err := strat.HandleInsolvency(m, bk, player)
	if err != nil {
		return nil, err
	}
	m.TurnPhase = PhaseManagement
	return evs, nil
}

func (e *Engine) handleEndTurn(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy, player *Player) ([]GameEvent, error) {
	if m.TurnPhase == PhaseAwaitingRoll || m.TurnPhase == PhaseAuctionInProgress || m.TurnPhase == PhaseDebtResolution {
		return nil, ErrInvalidPhase
	}
	if m.TurnPhase == PhaseAwaitingDecision && m.PendingAssetIndex != 0 {
		return nil, fmt.Errorf("decida comprar ou recusar o ativo (leilão) antes de encerrar o turno")
	}

	var events []GameEvent

	// Reset per-turn flags
	m.PendingAssetIndex = 0
	m.WorkedThisTurn = false
	m.SpeculatedThisTurn = false

	// Extra turn if rolled doubles and still ACTIVE
	if m.RolledDoublesExtra && player.Status == PlayerActive {
		m.RolledDoublesExtra = false
		m.TurnPhase = PhaseAwaitingRoll
		events = append(events, NewGameEvent(m.ID, EvtTurnChanged, map[string]any{
			"current_turn":         m.CurrentTurn,
			"current_player_order": m.CurrentPlayerOrder,
			"current_player_id":    player.ID,
			"extra_turn_doubles":   true,
		}))
		return events, nil
	}

	turnEvs, err := advanceTurn(m, bk, strat)
	if err != nil {
		return nil, err
	}
	return append(events, turnEvs...), nil
}

// advanceTurn hands the turn to the next player still in the match, running the round hooks when it wraps.
func advanceTurn(m *MatchState, bk *ledger.Bookkeeper, strat RuleStrategy) ([]GameEvent, error) {
	var events []GameEvent
	m.PendingAssetIndex = 0
	m.WorkedThisTurn = false
	m.SpeculatedThisTurn = false
	m.RolledDoublesExtra = false

	nextOrder, completedRound := nextActivePlayerOrder(m)
	if completedRound {
		m.TurnPhase = PhaseEndOfRoundHooks
		hookEvs, err := strat.RunEndOfRoundHooks(m, bk)
		if err != nil {
			return nil, err
		}
		events = append(events, hookEvs...)
		m.CurrentTurn++
	}

	m.CurrentPlayerOrder = nextOrder
	m.TurnPhase = PhaseAwaitingRoll
	nextP := m.CurrentPlayer()
	nextPID := ""
	nextPName := ""
	if nextP != nil {
		nextPID = nextP.ID
		nextPName = nextP.UserName
	}

	events = append(events, NewGameEvent(m.ID, EvtTurnChanged, map[string]any{
		"current_turn":         m.CurrentTurn,
		"current_player_order": m.CurrentPlayerOrder,
		"current_player_id":    nextPID,
		"current_player_name":  nextPName,
		"round_completed":      completedRound,
	}))
	return events, nil
}

func nextActivePlayerOrder(m *MatchState) (nextOrder int, wrappedAround bool) {
	n := len(m.Players)
	if n == 0 {
		return 1, false
	}
	curr := m.CurrentPlayerOrder
	for step := 1; step <= n; step++ {
		candidate := ((curr - 1 + step) % n) + 1
		wrapped := (curr - 1 + step) >= n
		for _, p := range m.Players {
			if p.TurnOrder == candidate && !p.IsOut() {
				return candidate, wrapped
			}
		}
	}
	return curr, false
}
