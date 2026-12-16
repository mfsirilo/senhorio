package engine

import (
	"errors"
	"fmt"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
)

var (
	ErrMatchAlreadyStarted = errors.New("a partida já foi iniciada")
	ErrMatchNotStarted     = errors.New("a partida não está em andamento")
	ErrMatchFull           = errors.New("a partida atingiu o limite de 6 jogadores")
	ErrNeedMinPlayers      = errors.New("são necessários pelo menos 2 jogadores para iniciar")
	ErrNameTaken           = errors.New("este codinome já está em uso nesta mesa")
	ErrNotYourPlayer       = errors.New("este jogador não pertence à sua conta")
	ErrNotSeated           = errors.New("você não participa desta mesa")
	ErrNotYourTurn         = errors.New("não é o turno deste jogador")
	ErrInvalidPhase        = errors.New("ação inválida para a fase atual do turno")
	ErrInsufficientFunds   = errors.New("saldo insuficiente para concluir a operação")
	ErrAssetNotAvailable   = errors.New("este ativo não está disponível para compra")
	ErrPlayerOut           = errors.New("quem faliu ou desistiu não pode mais jogar nesta partida")
	ErrNotABot             = errors.New("este jogador não é virtual")
	ErrLeaveOnlyWaiting    = errors.New("a partida já começou: use a opção de desistir")
	ErrUniformBuildRule    = errors.New("as benfeitorias devem ser construídas ou vendidas uniformemente no grupo")
)

// RentBreakdown captures the Georgist vs Monopolist split of rent on a board node.
type RentBreakdown struct {
	TotalCharge       board.Money `json:"total_charge"`
	LandRent          board.Money `json:"land_rent"`
	ImprovementRent   board.Money `json:"improvement_rent"`
	ToOwner           board.Money `json:"to_owner"`
	ToPublicTreasury  board.Money `json:"to_public_treasury"`
	OwnerPlayerID     *string     `json:"owner_player_id,omitempty"`
	IsFreePublicAsset bool        `json:"is_free_public_asset"`
}

// RuleStrategy encapsulates the divergent rules between ANTI_MONOPOLIST and MONOPOLIST modes.
type RuleStrategy interface {
	Mode() GameMode
	CalculateNodeRent(m *MatchState, nodeSpec board.BoardNodeSpec, asset *AssetState) RentBreakdown
	PayLaborSector(m *MatchState, bk *ledger.Bookkeeper, worker *Player, sectorSpec board.LaborSectorSpec, sectorState *LaborSectorState) ([]GameEvent, error)
	HandleInsolvency(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error)
	RunEndOfRoundHooks(m *MatchState, bk *ledger.Bookkeeper) ([]GameEvent, error)
	CheckVictory(m *MatchState) (won bool, summary string, payload map[string]any)
}

func StrategyForMode(mode GameMode) RuleStrategy {
	if mode == ModeMonopolist {
		return &MonopolistStrategy{}
	}
	return &AntiMonopolistStrategy{}
}

// countOwnedConcessions counts unmortgaged assets of a given NodeType owned by ownerID.
func countOwnedConcessions(m *MatchState, ownerID string, nodeType board.NodeType) int {
	count := 0
	for _, a := range m.Assets {
		if a.OwnerPlayerID != nil && *a.OwnerPlayerID == ownerID && !a.IsMortgaged && !a.IsPubliclyOwned && a.AssetType == string(nodeType) {
			count++
		}
	}
	return count
}

// ownsEntireGroup checks whether ownerID owns all LAND_LOTs in a group (none mortgaged).
func ownsEntireGroup(m *MatchState, ownerID string, group string) bool {
	if group == "" {
		return false
	}
	indices := board.GroupNodes(group)
	if len(indices) == 0 {
		return false
	}
	for _, idx := range indices {
		a := m.FindAssetByNode(idx)
		if a == nil || a.OwnerPlayerID == nil || *a.OwnerPlayerID != ownerID || a.IsMortgaged || a.IsPubliclyOwned {
			return false
		}
	}
	return true
}

// concessionTariff computes $5, $10, $20, $40 for 1, 2, 3, 4+ concessions.
func concessionTariff(count int) board.Money {
	switch {
	case count <= 0:
		return 0
	case count == 1:
		return 5_00
	case count == 2:
		return 10_00
	case count == 3:
		return 20_00
	default:
		return 40_00
	}
}

// ============================================================================
// 1. ANTI-MONOPOLIST / GEORGIST STRATEGY (Single Tax)
// ============================================================================

type AntiMonopolistStrategy struct{}

func (s *AntiMonopolistStrategy) Mode() GameMode { return ModeAntiMonopolist }

func (s *AntiMonopolistStrategy) CalculateNodeRent(m *MatchState, nodeSpec board.BoardNodeSpec, asset *AssetState) RentBreakdown {
	if asset == nil || asset.IsMortgaged {
		return RentBreakdown{}
	}
	if asset.IsPubliclyOwned {
		return RentBreakdown{IsFreePublicAsset: true}
	}
	if asset.OwnerPlayerID == nil {
		return RentBreakdown{}
	}

	ownerID := *asset.OwnerPlayerID
	switch nodeSpec.Type {
	case board.NodeLandLot:
		// In Georgist mode, LandRent NEVER doubles and ALWAYS goes to PublicTreasury;
		// Owner retains 100% of ImprovementRent (fruits of labor/capital).
		landRent := nodeSpec.BaseRentOrFee
		mult := board.ImprovementMultipliers[asset.ImprovementsCount]
		impRent := nodeSpec.ImprovementBaseUnit * board.Money(mult)
		total := landRent + impRent
		return RentBreakdown{
			TotalCharge:      total,
			LandRent:         landRent,
			ImprovementRent:  impRent,
			ToOwner:          impRent,
			ToPublicTreasury: landRent,
			OwnerPlayerID:    &ownerID,
		}

	case board.NodeRailroad:
		if m.Treasury.RailroadsNationalized {
			return RentBreakdown{IsFreePublicAsset: true}
		}
		tariff := concessionTariff(countOwnedConcessions(m, ownerID, board.NodeRailroad))
		return RentBreakdown{
			TotalCharge:   tariff,
			ToOwner:       tariff,
			OwnerPlayerID: &ownerID,
		}

	case board.NodeUtility:
		if m.Treasury.UtilitiesNationalized {
			return RentBreakdown{IsFreePublicAsset: true}
		}
		tariff := concessionTariff(countOwnedConcessions(m, ownerID, board.NodeUtility))
		return RentBreakdown{
			TotalCharge:   tariff,
			ToOwner:       tariff,
			OwnerPlayerID: &ownerID,
		}
	}
	return RentBreakdown{}
}

func (s *AntiMonopolistStrategy) PayLaborSector(
	m *MatchState,
	bk *ledger.Bookkeeper,
	worker *Player,
	sectorSpec board.LaborSectorSpec,
	sectorState *LaborSectorState,
) ([]GameEvent, error) {
	// 1. Bank pays gross wages to worker
	if _, err := bk.RecordTransfer(
		ledger.AccountBank, ledger.SystemBankID, nil,
		ledger.AccountPlayer, worker.ID, &worker.Balance,
		sectorSpec.Wages,
		ledger.TxLaborWage,
		fmt.Sprintf("Salário do trabalho em %s (%s)", sectorSpec.NamePT, sectorSpec.Wages.FormatBRLStyle()),
	); err != nil {
		return nil, err
	}

	// 2. Deduct Land Rent to Public Treasury ONLY if not free land and not yet nationalized
	var rentPaid board.Money
	rentDest := "NONE"
	if sectorSpec.LandRent > 0 && !sectorState.IsNationalized && !m.Treasury.SectorsNationalized {
		rentPaid = sectorSpec.LandRent
		rentDest = ledger.SystemTreasuryID
		if _, err := bk.RecordTransfer(
			ledger.AccountPlayer, worker.ID, &worker.Balance,
			ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
			rentPaid,
			ledger.TxLaborLandRent,
			fmt.Sprintf("Imposto Único sobre renda fundiária de %s ao Tesouro Público", sectorSpec.NamePT),
		); err != nil {
			return nil, err
		}
	}

	sectorState.TotalWorkersServed++
	ev := NewGameEvent(m.ID, EvtLaborCompleted, map[string]any{
		"player_id":        worker.ID,
		"player_name":      worker.UserName,
		"sector_id":        sectorSpec.ID,
		"sector_name":      sectorSpec.NamePT,
		"gross_wages":      sectorSpec.Wages.ToDollarsFloat(),
		"land_rent_paid":   rentPaid.ToDollarsFloat(),
		"net_income":       (sectorSpec.Wages - rentPaid).ToDollarsFloat(),
		"rent_destination": rentDest,
	})
	return []GameEvent{ev}, nil
}

func (s *AntiMonopolistStrategy) HandleInsolvency(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error) {
	// In Georgist mode, no citizen is eliminated: they are sheltered in the Poorhouse (Casa 20).
	if player.Balance < 0 {
		deficit := -player.Balance
		// PublicTreasury covers deficit if possible, otherwise Bank absorbs social relief
		if m.Treasury.FundBalance >= deficit {
			_, _ = bk.RecordTransfer(
				ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
				ledger.AccountPlayer, player.ID, &player.Balance,
				deficit,
				ledger.TxPoorhouseDebtRelief,
				"Cobertura social de insolvência pelo Tesouro Público (Apoio Social)",
			)
			m.Treasury.TotalDividendsPaid += deficit
		} else {
			_, _ = bk.RecordTransfer(
				ledger.AccountBank, ledger.SystemBankID, nil,
				ledger.AccountPlayer, player.ID, &player.Balance,
				deficit,
				ledger.TxPoorhouseDebtRelief,
				"Absorção social de insolvência para acolhimento no Apoio Social",
			)
		}
	}

	player.Position = 20
	player.Status = PlayerInPoorhouse
	player.ConsecutiveDoubles = 0

	ev := NewGameEvent(m.ID, EvtSentToPoorhouse, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"position":    20,
		"reason":      "Insolvência acolhida no Apoio Social (isenção de taxas e auxílio de reabilitação)",
	})
	return []GameEvent{ev}, nil
}

func (s *AntiMonopolistStrategy) RunEndOfRoundHooks(m *MatchState, bk *ledger.Bookkeeper) ([]GameEvent, error) {
	var events []GameEvent

	// 1. Rehabilitate / assist players in the Poorhouse
	for _, p := range m.Players {
		if p.Status == PlayerInPoorhouse {
			aid := board.PoorhouseReliefAid
			if m.Treasury.FundBalance >= aid {
				_, _ = bk.RecordTransfer(
					ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
					ledger.AccountPlayer, p.ID, &p.Balance,
					aid,
					ledger.TxPoorhouseRelief,
					"Auxílio social do Apoio Social pago pelo Tesouro Público",
				)
				m.Treasury.TotalDividendsPaid += aid
			} else {
				_, _ = bk.RecordTransfer(
					ledger.AccountBank, ledger.SystemBankID, nil,
					ledger.AccountPlayer, p.ID, &p.Balance,
					aid,
					ledger.TxPoorhouseRelief,
					"Auxílio mínimo de reabilitação no Apoio Social",
				)
			}
			if p.Balance >= board.PoorhouseExitBalance {
				p.Status = PlayerActive
			}
		}
	}

	// 2. Sequential Nationalization Milestones (Section 4.4)
	// Step 2a: Railroads & Trolley (Fund >= $200)
	if !m.Treasury.RailroadsNationalized && m.Treasury.FundBalance >= board.NationalizeRailroadsThreshold {
		if err := nationalizeAssetsByType(m, bk, board.NodeRailroad, board.NationalizeRailroadsThreshold, "Estatização do Backbone & Mobilidade (uso público gratuito)"); err != nil {
			return nil, err
		}
		m.Treasury.RailroadsNationalized = true
		events = append(events, NewGameEvent(m.ID, EvtTreasuryNationalization, map[string]any{
			"stage":        "RAILROADS",
			"title":        "Redes 5G / 6G e Mobilidade Públicas!",
			"description":  "O Tesouro Público atingiu $200: Redes 5G / 6G, Metrô e Trem Bala agora são gratuitos para todos.",
			"fund_balance": m.Treasury.FundBalance.ToDollarsFloat(),
		}))
	}

	// Step 2b: Solar Energy Utility (Fund >= $100 after railroads)
	if m.Treasury.RailroadsNationalized && !m.Treasury.UtilitiesNationalized && m.Treasury.FundBalance >= board.NationalizeUtilitiesThreshold {
		if err := nationalizeAssetsByType(m, bk, board.NodeUtility, board.NationalizeUtilitiesThreshold, "Estatização da Energia Solar (utilidade pública gratuita)"); err != nil {
			return nil, err
		}
		m.Treasury.UtilitiesNationalized = true
		events = append(events, NewGameEvent(m.ID, EvtTreasuryNationalization, map[string]any{
			"stage":        "UTILITIES",
			"title":        "Energia Solar Pública!",
			"description":  "O Tesouro Público atingiu $100 após o 5G/6G: a Energia Solar agora tem tarifa zero.",
			"fund_balance": m.Treasury.FundBalance.ToDollarsFloat(),
		}))
	}

	// Step 2c: Digital & AI Labor Sectors (Fund >= $300 after utilities) + $20 Start Wage boost
	if m.Treasury.RailroadsNationalized && m.Treasury.UtilitiesNationalized && !m.Treasury.SectorsNationalized && m.Treasury.FundBalance >= board.NationalizeSectorsThreshold {
		if err := nationalizeLaborSectors(m, bk, board.NationalizeSectorsThreshold); err != nil {
			return nil, err
		}
		m.Treasury.SectorsNationalized = true
		m.MotherEarthWage += board.MotherEarthWageBoost
		events = append(events, NewGameEvent(m.ID, EvtTreasuryNationalization, map[string]any{
			"stage":             "LABOR_SECTORS",
			"title":             "Setores de Nuvem, Comércio & IA Socializados!",
			"description":       "Os operadores retêm 100% de seus salários nos setores produtivos e o salário da volta subiu em +$20!",
			"mother_earth_wage": m.MotherEarthWage.ToDollarsFloat(),
			"fund_balance":      m.Treasury.FundBalance.ToDollarsFloat(),
		}))
	}

	// Step 2d: Post-nationalization social dividend if Treasury continues accumulating >= $300
	if active := len(activePlayers(m)); m.Treasury.SectorsNationalized && m.Treasury.FundBalance >= board.NationalizeSectorsThreshold && active > 0 {
		perPlayer := board.NationalizeSectorsThreshold / board.Money(active)
		if perPlayer > 0 {
			for _, p := range m.Players {
				if !p.IsOut() {
					_, _ = bk.RecordTransfer(
						ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
						ledger.AccountPlayer, p.ID, &p.Balance,
						perPlayer,
						ledger.TxSocialDividend,
						"Dividendo Social Coletivo distribuído pelo excedente do Tesouro Público",
					)
					m.Treasury.TotalDividendsPaid += perPlayer
				}
			}
			m.MotherEarthWage += board.MotherEarthWageBoost
			events = append(events, NewGameEvent(m.ID, EvtTreasuryNationalization, map[string]any{
				"stage":             "SOCIAL_DIVIDEND",
				"title":             "Dividendo Social Distribuído!",
				"description":       fmt.Sprintf("Cada cidadão recebeu %s do Tesouro Público e o salário da volta subiu para %s.", perPlayer.FormatBRLStyle(), m.MotherEarthWage.FormatBRLStyle()),
				"mother_earth_wage": m.MotherEarthWage.ToDollarsFloat(),
				"fund_balance":      m.Treasury.FundBalance.ToDollarsFloat(),
			}))
		}
	}

	return events, nil
}

func nationalizeAssetsByType(m *MatchState, bk *ledger.Bookkeeper, nodeType board.NodeType, thresholdCost board.Money, desc string) error {
	remainingBudget := thresholdCost
	for _, a := range m.Assets {
		if a.AssetType == string(nodeType) && !a.IsPubliclyOwned {
			spec, err := board.GetNode(a.BoardIndex)
			if err == nil && a.OwnerPlayerID != nil {
				owner := m.FindPlayer(*a.OwnerPlayerID)
				if owner != nil {
					payout := spec.PurchasePrice
					if a.IsMortgaged {
						payout = (spec.PurchasePrice * board.MortgageRatePercent) / 100
					}
					if remainingBudget >= payout {
						_, _ = bk.RecordTransfer(
							ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
							ledger.AccountPlayer, owner.ID, &owner.Balance,
							payout,
							ledger.TxNationalizationBuy,
							fmt.Sprintf("Indenização pública pela estatização de %s", spec.NamePT),
						)
						remainingBudget -= payout
					} else {
						// If buyouts exceed threshold, Bank settles the remainder of fair compensation
						if remainingBudget > 0 {
							_, _ = bk.RecordTransfer(
								ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
								ledger.AccountPlayer, owner.ID, &owner.Balance,
								remainingBudget,
								ledger.TxNationalizationBuy,
								fmt.Sprintf("Indenização pública parcial de %s", spec.NamePT),
							)
							payout -= remainingBudget
							remainingBudget = 0
						}
						if payout > 0 {
							_, _ = bk.RecordTransfer(
								ledger.AccountBank, ledger.SystemBankID, nil,
								ledger.AccountPlayer, owner.ID, &owner.Balance,
								payout,
								ledger.TxNationalizationBuy,
								fmt.Sprintf("Complemento de indenização de %s", spec.NamePT),
							)
						}
					}
				}
			}
			a.OwnerPlayerID = nil
			a.IsMortgaged = false
			a.IsPubliclyOwned = true
		}
	}
	if remainingBudget > 0 {
		_, err := bk.RecordTransfer(
			ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
			ledger.AccountBank, ledger.SystemBankID, nil,
			remainingBudget,
			ledger.TxNationalizationSpend,
			desc,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func nationalizeLaborSectors(m *MatchState, bk *ledger.Bookkeeper, thresholdCost board.Money) error {
	remainingBudget := thresholdCost
	for _, s := range m.LaborSectors {
		if !s.IsNationalized {
			spec, ok := board.GetLaborSector(s.SectorID)
			if ok && s.OwnerPlayerID != nil {
				owner := m.FindPlayer(*s.OwnerPlayerID)
				if owner != nil {
					payout := spec.PurchasePrice
					if remainingBudget >= payout {
						_, _ = bk.RecordTransfer(
							ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
							ledger.AccountPlayer, owner.ID, &owner.Balance,
							payout,
							ledger.TxNationalizationBuy,
							fmt.Sprintf("Indenização pela socialização de %s", spec.NamePT),
						)
						remainingBudget -= payout
					} else {
						if remainingBudget > 0 {
							_, _ = bk.RecordTransfer(
								ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
								ledger.AccountPlayer, owner.ID, &owner.Balance,
								remainingBudget,
								ledger.TxNationalizationBuy,
								fmt.Sprintf("Indenização parcial pela socialização de %s", spec.NamePT),
							)
							payout -= remainingBudget
							remainingBudget = 0
						}
						if payout > 0 {
							_, _ = bk.RecordTransfer(
								ledger.AccountBank, ledger.SystemBankID, nil,
								ledger.AccountPlayer, owner.ID, &owner.Balance,
								payout,
								ledger.TxNationalizationBuy,
								fmt.Sprintf("Complemento de indenização de %s", spec.NamePT),
							)
						}
					}
				}
			}
			s.OwnerPlayerID = nil
			s.IsNationalized = true
		}
	}
	if remainingBudget > 0 {
		_, err := bk.RecordTransfer(
			ledger.AccountPublicTreasury, ledger.SystemTreasuryID, &m.Treasury.FundBalance,
			ledger.AccountBank, ledger.SystemBankID, nil,
			remainingBudget,
			ledger.TxNationalizationSpend,
			"Investimento público na socialização dos Setores Produtivos",
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *AntiMonopolistStrategy) CheckVictory(m *MatchState) (bool, string, map[string]any) {
	contenders := activePlayers(m)
	if len(contenders) == 0 {
		return false, "", nil
	}
	minWorth := board.Money(-1)
	for _, p := range contenders {
		nw := m.CalculateNetWorth(p.ID)
		if minWorth < 0 || nw < minWorth {
			minWorth = nw
		}
	}
	if minWorth >= board.CollectiveWinNetWorth {
		summary := fmt.Sprintf("Vitória Coletiva Georgista! Todos os participantes atingiram prosperidade compartilhada (menor patrimônio: %s).", minWorth.FormatBRLStyle())
		return true, summary, map[string]any{
			"mode":               ModeAntiMonopolist,
			"victory_type":       "COLLECTIVE_PROSPERITY",
			"minimum_net_worth":  minWorth.ToDollarsFloat(),
			"summary":            summary,
		}
	}
	return false, "", nil
}

// ============================================================================
// 2. MONOPOLIST STRATEGY
// ============================================================================

type MonopolistStrategy struct{}

func (s *MonopolistStrategy) Mode() GameMode { return ModeMonopolist }

func (s *MonopolistStrategy) CalculateNodeRent(m *MatchState, nodeSpec board.BoardNodeSpec, asset *AssetState) RentBreakdown {
	if asset == nil || asset.OwnerPlayerID == nil || asset.IsMortgaged || asset.IsPubliclyOwned {
		return RentBreakdown{}
	}
	ownerID := *asset.OwnerPlayerID

	switch nodeSpec.Type {
	case board.NodeLandLot:
		landRent := nodeSpec.BaseRentOrFee
		if ownsEntireGroup(m, ownerID, nodeSpec.Group) {
			landRent *= 2 // Monopoly doubles base land rent!
		}
		mult := board.ImprovementMultipliers[asset.ImprovementsCount]
		impRent := nodeSpec.ImprovementBaseUnit * board.Money(mult)
		total := landRent + impRent
		return RentBreakdown{
			TotalCharge:      total,
			LandRent:         landRent,
			ImprovementRent:  impRent,
			ToOwner:          total, // 100% appropriated by landlord!
			ToPublicTreasury: 0,
			OwnerPlayerID:    &ownerID,
		}

	case board.NodeRailroad:
		tariff := concessionTariff(countOwnedConcessions(m, ownerID, board.NodeRailroad))
		return RentBreakdown{
			TotalCharge:   tariff,
			ToOwner:       tariff,
			OwnerPlayerID: &ownerID,
		}

	case board.NodeUtility:
		tariff := concessionTariff(countOwnedConcessions(m, ownerID, board.NodeUtility))
		return RentBreakdown{
			TotalCharge:   tariff,
			ToOwner:       tariff,
			OwnerPlayerID: &ownerID,
		}
	}
	return RentBreakdown{}
}

func (s *MonopolistStrategy) PayLaborSector(
	m *MatchState,
	bk *ledger.Bookkeeper,
	worker *Player,
	sectorSpec board.LaborSectorSpec,
	sectorState *LaborSectorState,
) ([]GameEvent, error) {
	// 1. Bank pays gross wages
	if _, err := bk.RecordTransfer(
		ledger.AccountBank, ledger.SystemBankID, nil,
		ledger.AccountPlayer, worker.ID, &worker.Balance,
		sectorSpec.Wages,
		ledger.TxLaborWage,
		fmt.Sprintf("Salário bruto em %s (%s)", sectorSpec.NamePT, sectorSpec.Wages.FormatBRLStyle()),
	); err != nil {
		return nil, err
	}

	// 2. In Monopolist mode, private concession owner extracts Land Rent (if owned by another player)
	var rentPaid board.Money
	rentDest := "NONE"
	if sectorSpec.LandRent > 0 && sectorState.OwnerPlayerID != nil && *sectorState.OwnerPlayerID != worker.ID {
		owner := m.FindPlayer(*sectorState.OwnerPlayerID)
		if owner != nil && !owner.IsOut() {
			rentPaid = sectorSpec.LandRent
			rentDest = owner.ID
			if _, err := bk.RecordTransfer(
				ledger.AccountPlayer, worker.ID, &worker.Balance,
				ledger.AccountPlayer, owner.ID, &owner.Balance,
				rentPaid,
				ledger.TxLaborLandRent,
				fmt.Sprintf("Renda da concessão privada de %s paga a %s", sectorSpec.NamePT, owner.UserName),
			); err != nil {
				return nil, err
			}
		}
	}

	sectorState.TotalWorkersServed++
	ev := NewGameEvent(m.ID, EvtLaborCompleted, map[string]any{
		"player_id":        worker.ID,
		"player_name":      worker.UserName,
		"sector_id":        sectorSpec.ID,
		"sector_name":      sectorSpec.NamePT,
		"gross_wages":      sectorSpec.Wages.ToDollarsFloat(),
		"land_rent_paid":   rentPaid.ToDollarsFloat(),
		"net_income":       (sectorSpec.Wages - rentPaid).ToDollarsFloat(),
		"rent_destination": rentDest,
	})
	return []GameEvent{ev}, nil
}

func (s *MonopolistStrategy) HandleInsolvency(m *MatchState, bk *ledger.Bookkeeper, player *Player) ([]GameEvent, error) {
	// In Monopolist mode, insolvent player goes BANKRUPT and forfeits remaining assets to Bank for re-acquisition
	if player.Balance < 0 {
		deficit := -player.Balance
		_, _ = bk.RecordTransfer(
			ledger.AccountBank, ledger.SystemBankID, nil,
			ledger.AccountPlayer, player.ID, &player.Balance,
			deficit,
			ledger.TxPoorhouseDebtRelief,
			"Baixa contábil por falência e eliminação no modo Monopolista",
		)
	}
	player.Status = PlayerBankrupt
	player.ConsecutiveDoubles = 0

	returnHoldingsToBank(m, player.ID)

	ev := NewGameEvent(m.ID, EvtPlayerBankrupt, map[string]any{
		"player_id":   player.ID,
		"player_name": player.UserName,
		"reason":      "Falência decretada! Jogador eliminado pelo monopólio fundiário.",
	})
	return []GameEvent{ev}, nil
}

func (s *MonopolistStrategy) RunEndOfRoundHooks(_ *MatchState, _ *ledger.Bookkeeper) ([]GameEvent, error) {
	// No public nationalization or social dividends in Monopolist mode
	return nil, nil
}

func (s *MonopolistStrategy) CheckVictory(m *MatchState) (bool, string, map[string]any) {
	if len(m.Players) < 2 {
		return false, "", nil
	}
	survivors := activePlayers(m)
	if len(survivors) == 1 {
		winner := survivors[0]
		nw := m.CalculateNetWorth(winner.ID)
		reason := "Todos os concorrentes faliram"
		for _, p := range m.Players {
			if p.Status == PlayerResigned {
				reason = "Não restam concorrentes na mesa"
				break
			}
		}
		summary := fmt.Sprintf("Vitória Monopolista de %s! %s (patrimônio final: %s).", winner.UserName, reason, nw.FormatBRLStyle())
		return true, summary, map[string]any{
			"mode":             ModeMonopolist,
			"victory_type":     "LAST_SOLVENT_MONOPOLIST",
			"winner_player_id": winner.ID,
			"winner_name":      winner.UserName,
			"winner_net_worth": nw.ToDollarsFloat(),
			"summary":          summary,
		}
	}
	return false, "", nil
}
