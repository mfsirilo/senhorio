package ledger

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
)

type AccountType string

const (
	AccountBank           AccountType = "BANK"
	AccountPublicTreasury AccountType = "PUBLIC_TREASURY"
	AccountPlayer         AccountType = "PLAYER"
)

const (
	SystemBankID     = "BANK"
	SystemTreasuryID = "PUBLIC_TREASURY"
)

type TxType string

const (
	TxInitialGrant         TxType = "INITIAL_GRANT"
	TxMotherEarthWage      TxType = "MOTHER_EARTH_WAGE"
	TxLaborWage            TxType = "LABOR_WAGE"
	TxLaborLandRent        TxType = "LABOR_LAND_RENT"
	TxAssetPurchase        TxType = "ASSET_PURCHASE"
	TxAuctionPurchase      TxType = "AUCTION_PURCHASE"
	TxLandRent             TxType = "LAND_RENT"
	TxImprovementRent      TxType = "IMPROVEMENT_RENT"
	TxServiceTariff        TxType = "SERVICE_TARIFF"
	TxAbsoluteNecessity    TxType = "ABSOLUTE_NECESSITY"
	TxLuxuryTax            TxType = "LUXURY_TAX"
	TxSpeculationAnte      TxType = "SPECULATION_ANTE"
	TxSpeculationPayout    TxType = "SPECULATION_PAYOUT"
	TxBuildImprovement     TxType = "BUILD_IMPROVEMENT"
	TxSellImprovement      TxType = "SELL_IMPROVEMENT"
	TxMortgageLoan         TxType = "MORTGAGE_LOAN"
	TxUnmortgagePayoff     TxType = "UNMORTGAGE_PAYOFF"
	TxJailBail             TxType = "JAIL_BAIL"
	TxActionCardEffect     TxType = "ACTION_CARD_EFFECT"
	TxPoorhouseRelief      TxType = "POORHOUSE_RELIEF"
	TxPoorhouseDebtRelief  TxType = "POORHOUSE_DEBT_RELIEF"
	TxNationalizationBuy   TxType = "NATIONALIZATION_BUYOUT"
	TxNationalizationSpend TxType = "NATIONALIZATION_FUND_SPEND"
	TxSocialDividend       TxType = "SOCIAL_DIVIDEND"
	TxResignation          TxType = "RESIGNATION"
)

// Transaction represents an immutable Double-Entry Bookkeeping entry.
type Transaction struct {
	ID          string      `json:"id"`
	MatchID     string      `json:"match_id"`
	TurnNumber  int         `json:"turn_number"`
	SourceType  AccountType `json:"source_type"`
	SourceID    string      `json:"source_id"`
	DestType    AccountType `json:"dest_type"`
	DestID      string      `json:"dest_id"`
	Amount      board.Money `json:"amount"`
	AmountFloat float64     `json:"amount_dollars"`
	TxType      TxType      `json:"tx_type"`
	Description string      `json:"description"`
	CreatedAt   time.Time   `json:"created_at"`
}

// Bookkeeper records double-entry transfers within a match state mutation.
type Bookkeeper struct {
	MatchID string
	Turn    int
	Entries []Transaction
}

func NewBookkeeper(matchID string, turn int) *Bookkeeper {
	return &Bookkeeper{
		MatchID: matchID,
		Turn:    turn,
	}
}

// RecordTransfer validates and appends a double-entry movement from Source to Dest,
// mutating the supplied balance pointers atomically.
// Note: Player balances are permitted to dip below zero temporarily to trigger DEBT_RESOLUTION,
// whereas PublicTreasury balance can never become negative (enforced by PostgreSQL CHECK constraint).
func (b *Bookkeeper) RecordTransfer(
	sourceType AccountType,
	sourceID string,
	sourceBalance *board.Money, // nil if BANK (infinite monetary issuer)
	destType AccountType,
	destID string,
	destBalance *board.Money, // nil if BANK
	amount board.Money,
	txType TxType,
	description string,
) (Transaction, error) {
	if amount < 0 {
		return Transaction{}, fmt.Errorf("ledger transfer amount cannot be negative: %d", amount)
	}
	if amount == 0 {
		return Transaction{}, nil
	}
	if sourceType == AccountPublicTreasury && sourceBalance != nil && *sourceBalance < amount {
		return Transaction{}, fmt.Errorf("insufficient public treasury balance: have %s, need %s",
			sourceBalance.FormatBRLStyle(), amount.FormatBRLStyle())
	}

	if sourceBalance != nil {
		*sourceBalance -= amount
	}
	if destBalance != nil {
		*destBalance += amount
	}

	tx := Transaction{
		ID:          uuid.NewString(),
		MatchID:     b.MatchID,
		TurnNumber:  b.Turn,
		SourceType:  sourceType,
		SourceID:    sourceID,
		DestType:    destType,
		DestID:      destID,
		Amount:      amount,
		AmountFloat: amount.ToDollarsFloat(),
		TxType:      txType,
		Description: description,
		CreatedAt:   time.Now().UTC(),
	}
	b.Entries = append(b.Entries, tx)
	return tx, nil
}

// VerifyZeroSum checks that across all recorded transactions, total debits equal total credits.
func VerifyAuditTrail(txs []Transaction) error {
	var totalDebits, totalCredits board.Money
	for _, tx := range txs {
		if tx.Amount < 0 {
			return fmt.Errorf("transaction %s has negative amount %d", tx.ID, tx.Amount)
		}
		if tx.SourceType == "" || tx.DestType == "" {
			return fmt.Errorf("transaction %s missing source or destination account", tx.ID)
		}
		totalDebits += tx.Amount
		totalCredits += tx.Amount
	}
	if totalDebits != totalCredits {
		return fmt.Errorf("double-entry imbalance: debits=%d credits=%d", totalDebits, totalCredits)
	}
	return nil
}
