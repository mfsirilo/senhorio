package board

import (
	"fmt"
)

// Money represents currency in integer cents ($1.00 = 100 cents) to guarantee exact accounting.
type Money int64

func Dollars(d int64) Money {
	return Money(d * 100)
}

func (m Money) ToDollarsFloat() float64 {
	return float64(m) / 100.0
}

func (m Money) FormatBRLStyle() string {
	sign := ""
	val := m
	if val < 0 {
		sign = "-"
		val = -val
	}
	if val%100 == 0 {
		return fmt.Sprintf("%s$%d", sign, val/100)
	}
	return fmt.Sprintf("%s$%d.%02d", sign, val/100, val%100)
}

// Global Economic Parameters
const (
	InitialPlayerBalance  Money = 100_00  // $100.00
	MotherEarthCycleWage  Money = 100_00  // $100.00
	MotherEarthWageBoost  Money = 20_00   // +$20.00 on sector nationalization
	JailBailFee           Money = 50_00   // $50.00
	SpeculationAnte       Money = 10_00   // $10.00
	PoorhouseReliefAid    Money = 25_00   // $25.00 aid per round in Apoio Social
	PoorhouseExitBalance  Money = 10_00   // Minimum positive balance to leave Apoio Social
	CollectiveWinNetWorth Money = 1000_00 // $1,000.00 minimum net worth for shared victory

	// Nationalization thresholds on PublicTreasury
	NationalizeRailroadsThreshold Money = 200_00 // $200.00 (Redes 5G / 6G & Transporte)
	NationalizeUtilitiesThreshold Money = 100_00 // $100.00 (Energia Solar)
	NationalizeSectorsThreshold   Money = 300_00 // $300.00 (Setores Digitais & IA)

	MortgageRatePercent       = 50 // 50% of purchase price
	UnmortgageInterestPercent = 10 // +10% interest on mortgaged value
)

// ImprovementMultipliers maps improvement count (0..5) to multiplier over improvement base rent.
var ImprovementMultipliers = [6]int64{0, 5, 15, 45, 80, 125}

type NodeType string

const (
	NodeLandLot          NodeType = "LAND_LOT"
	NodeAbsoluteNec      NodeType = "ABSOLUTE_NECESSITY"
	NodeGoToJail         NodeType = "GO_TO_JAIL"
	NodeRailroad         NodeType = "RAILROAD"
	NodeSpeculation      NodeType = "SPECULATION"
	NodeJailAndNecessity NodeType = "JAIL_AND_NECESSITY"
	NodeUtility          NodeType = "UTILITY"
	NodeParkAndPoorhouse NodeType = "PARK_AND_POORHOUSE"
	NodeActionCard       NodeType = "ACTION_CARD"
	NodeTaxOrFee         NodeType = "TAX_OR_FEE"
	NodeStart            NodeType = "START"
)

type SectorID string

const (
	SectorTimberland SectorID = "SECTOR_TIMBERLAND"
	SectorFarmlands  SectorID = "SECTOR_FARMLANDS"
	SectorCoalMines  SectorID = "SECTOR_COAL_MINES"
	SectorOilFields  SectorID = "SECTOR_OIL_FIELDS"
)

type LaborSectorSpec struct {
	ID            SectorID `json:"id"`
	NamePT        string   `json:"name_pt"`
	ShortLabel    string   `json:"short_label"`
	OriginalName  string   `json:"original_name"`
	Side          string   `json:"side"`
	MinNode       int      `json:"min_node"`
	MaxNode       int      `json:"max_node"`
	Purchasable   bool     `json:"purchasable"`
	PurchasePrice Money    `json:"purchase_price"`
	Wages         Money    `json:"wages"`
	LandRent      Money    `json:"land_rent"`
	RegimeDesc    string   `json:"regime_desc"`
	ColorHex      string   `json:"color_hex"`
}

type BoardNodeSpec struct {
	Index               int      `json:"index"`
	NamePT              string   `json:"name_pt"`
	OriginalName        string   `json:"original_name"`
	Type                NodeType `json:"type"`
	Group               string   `json:"group"`
	GroupLabel          string   `json:"group_label,omitempty"`
	Icon                string   `json:"icon,omitempty"`
	Purchasable         bool     `json:"purchasable"`
	PurchasePrice       Money    `json:"purchase_price"`
	BaseRentOrFee       Money    `json:"base_rent_or_fee"`
	ImprovementBaseUnit Money    `json:"improvement_base_unit"`
	ImprovementCost     Money    `json:"improvement_cost"`
	ColorHex            string   `json:"color_hex"`
	Subtitle            string   `json:"subtitle,omitempty"`
}

type CardActionType string

const (
	CardCreditPlayer             CardActionType = "CREDIT_PLAYER"
	CardPaySectorOwnerOrBank     CardActionType = "PAY_SECTOR_OWNER_OR_BANK"
	CardSendToJail               CardActionType = "SEND_TO_JAIL"
	CardSkipNextTurn             CardActionType = "SKIP_NEXT_TURN"
	CardPayPerLandLotToTreasury  CardActionType = "PAY_PER_LAND_LOT_TO_TREASURY"
	CardGrantItem                CardActionType = "GRANT_ITEM"
	CardMoveToNode               CardActionType = "MOVE_TO_NODE"
	CardPayNodeOwnerOrTreasury   CardActionType = "PAY_NODE_OWNER_OR_TREASURY"
	CardDebitPlayer              CardActionType = "DEBIT_PLAYER"
	CardCreditFromTreasuryOrBank CardActionType = "CREDIT_FROM_TREASURY_OR_BANK"
)

const ItemGetOutOfJailCard = "GET_OUT_OF_JAIL_CARD"

type ActionCardSpec struct {
	ID            string         `json:"id"`
	Text          string         `json:"text"`
	ActionType    CardActionType `json:"action_type"`
	Amount        Money          `json:"amount,omitempty"`
	TargetNode    int            `json:"target_node,omitempty"`
	CollectPassGo bool           `json:"collect_pass_go,omitempty"`
	TargetSector  SectorID       `json:"target_sector,omitempty"`
	SkipTurns     int            `json:"skip_turns,omitempty"`
	ItemGranted   string         `json:"item_granted,omitempty"`
}

// Palette Hex Constants — Edição IA & Rede
const (
	ColorSurface    = "#FDF9F6"
	ColorInk        = "#1C1B1A"
	ColorGroup1     = "#84CC16" // Lado Inferior ($25 — Acesso Básico)
	ColorGroup2     = "#10B981" // Lado Esquerdo ($50 — Digital)
	ColorGroup3     = "#0D9488" // Lado Superior ($75 — Inovação)
	ColorGroup4     = "#0F766E" // Lado Direito ($100 — Mercado & IA)
	ColorRailroad   = "#EA580C" // Backbone: 5G, 6G, Metrô, Trem Bala
	ColorUtilityTax = "#D97706" // Utilidades, Energia Solar, Cripto e Taxas
	ColorTrespass   = "#DC2626" // Firewall / Condomínio VIP / Área Privada
)

var laborSectors = []LaborSectorSpec{
	{
		ID:            SectorTimberland,
		NamePT:        "Economia Colaborativa (Livre)",
		ShortLabel:    "ECONOMIA COLABORATIVA (LIVRE)",
		OriginalName:  "Timberland - No Man's Land",
		Side:          "BOTTOM",
		MinNode:       1,
		MaxNode:       9,
		Purchasable:   false,
		PurchasePrice: 0,
		Wages:         40_00,
		LandRent:      0,
		RegimeDesc:    "Trabalho Livre (Taxa $0)",
		ColorHex:      "#006A61",
	},
	{
		ID:            SectorFarmlands,
		NamePT:        "Entregas & Comércio",
		ShortLabel:    "ENTREGAS & COMÉRCIO",
		OriginalName:  "Farmlands",
		Side:          "LEFT",
		MinNode:       11,
		MaxNode:       19,
		Purchasable:   true,
		PurchasePrice: 150_00,
		Wages:         60_00,
		LandRent:      25_00,
		RegimeDesc:    "Concessão Digital",
		ColorHex:      ColorUtilityTax,
	},
	{
		ID:            SectorCoalMines,
		NamePT:        "Serviços de Nuvem & 5G",
		ShortLabel:    "SERVIÇOS DE NUVEM & 5G",
		OriginalName:  "Coal Mines - Wylie Bear",
		Side:          "TOP",
		MinNode:       21,
		MaxNode:       29,
		Purchasable:   true,
		PurchasePrice: 250_00,
		Wages:         80_00,
		LandRent:      50_00,
		RegimeDesc:    "Infraestrutura de Nuvem",
		ColorHex:      ColorUtilityTax,
	},
	{
		ID:            SectorOilFields,
		NamePT:        "Empresas de IA",
		ShortLabel:    "EMPRESAS DE IA",
		OriginalName:  "Oil Fields - John D. Squeezum",
		Side:          "RIGHT",
		MinNode:       31,
		MaxNode:       39,
		Purchasable:   true,
		PurchasePrice: 350_00,
		Wages:         100_00,
		LandRent:      75_00,
		RegimeDesc:    "Clusters de IA",
		ColorHex:      ColorUtilityTax,
	},
}

var boardNodes = [40]BoardNodeSpec{
	// LADO INFERIOR (1 a 10)
	{Index: 1, NamePT: "Vila Popular", OriginalName: "Wayback", Type: NodeLandLot, Group: "GROUP_1", GroupLabel: "Grupo 1 (Acesso)", Purchasable: true, PurchasePrice: 25_00, BaseRentOrFee: 0, ImprovementBaseUnit: 2_00, ImprovementCost: 25_00, ColorHex: ColorGroup1, Subtitle: "Solo Livre"},
	{Index: 2, NamePT: "Internet Casa", OriginalName: "Necessity: Fuel", Type: NodeAbsoluteNec, Group: "", Icon: "wifi", Purchasable: false, BaseRentOrFee: 10_00, ColorHex: ColorUtilityTax, Subtitle: "Serviço Essencial"},
	{Index: 3, NamePT: "Rua do Wi-Fi", OriginalName: "Lonely Lane", Type: NodeLandLot, Group: "GROUP_1", GroupLabel: "Grupo 1 (Acesso)", Purchasable: true, PurchasePrice: 25_00, BaseRentOrFee: 2_00, ImprovementBaseUnit: 2_00, ImprovementCost: 25_00, ColorHex: ColorGroup1},
	{Index: 4, NamePT: "Área Privada", OriginalName: "D.F. Hogg's Preserves", Type: NodeGoToJail, Group: "", Icon: "gpp_bad", Purchasable: false, ColorHex: ColorTrespass, Subtitle: "Acesso Restrito — Vá p/ Bloqueio"},
	{Index: 5, NamePT: "Metrô Elétr.", OriginalName: "Royal Rusher R.R.", Type: NodeRailroad, Group: "RAILROAD", GroupLabel: "Backbone & Mobilidade", Icon: "train", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorRailroad},
	{Index: 6, NamePT: "Av. dos Apps", OriginalName: "The Pike", Type: NodeLandLot, Group: "GROUP_1", GroupLabel: "Grupo 1 (Acesso)", Purchasable: true, PurchasePrice: 25_00, BaseRentOrFee: 4_00, ImprovementBaseUnit: 4_00, ImprovementCost: 25_00, ColorHex: ColorGroup1},
	{Index: 7, NamePT: "Café Wi-Fi", OriginalName: "The Farm", Type: NodeLandLot, Group: "GROUP_1", GroupLabel: "Grupo 1 (Acesso)", Purchasable: true, PurchasePrice: 25_00, BaseRentOrFee: 4_00, ImprovementBaseUnit: 4_00, ImprovementCost: 25_00, ColorHex: ColorGroup1},
	{Index: 8, NamePT: "Bolsa Cripto", OriginalName: "Speculation - I.B. Sharp", Type: NodeSpeculation, Group: "SPECULATION", GroupLabel: "Especulação Digital", Icon: "candlestick_chart", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 10_00, ColorHex: ColorUtilityTax, Subtitle: "Mercado Volátil"},
	{Index: 9, NamePT: "Bairro Solar", OriginalName: "Rubeville", Type: NodeLandLot, Group: "GROUP_1", GroupLabel: "Grupo 1 (Acesso)", Purchasable: true, PurchasePrice: 25_00, BaseRentOrFee: 6_00, ImprovementBaseUnit: 6_00, ImprovementCost: 25_00, ColorHex: ColorGroup1},
	{Index: 10, NamePT: "Hotel $10 / Bloqueio", OriginalName: "Shelter / Jail", Type: NodeJailAndNecessity, Group: "CORNER", Icon: "lock", Purchasable: false, BaseRentOrFee: 10_00, ColorHex: ColorSurface, Subtitle: "Hotel $10 | Fiança $50"},

	// LADO ESQUERDO (11 a 20)
	{Index: 11, NamePT: "Polo Digital", OriginalName: "Boomtown", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 6_00, ImprovementBaseUnit: 6_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 12, NamePT: "Rua Delivery", OriginalName: "Goat Alley", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 8_00, ImprovementBaseUnit: 8_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 13, NamePT: "Energia Solar", OriginalName: "Soakum Lighting", Type: NodeUtility, Group: "UTILITY", GroupLabel: "Energia Limpa", Icon: "solar_power", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorUtilityTax},
	{Index: 14, NamePT: "Home Office", OriginalName: "Beggarman's Court", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 8_00, ImprovementBaseUnit: 8_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 15, NamePT: "Rede 5G", OriginalName: "Shooting Star R.R.", Type: NodeRailroad, Group: "RAILROAD", GroupLabel: "Backbone & Mobilidade", Icon: "router", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorRailroad},
	{Index: 16, NamePT: "Loja Online", OriginalName: "Rickety Row", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 10_00, ImprovementBaseUnit: 10_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 17, NamePT: "Conta de Luz", OriginalName: "Necessity: Food", Type: NodeAbsoluteNec, Group: "", Icon: "bolt", Purchasable: false, BaseRentOrFee: 10_00, ColorHex: ColorUtilityTax, Subtitle: "Serviço Essencial"},
	{Index: 18, NamePT: "Shop. Virtual", OriginalName: "Market Place", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 10_00, ImprovementBaseUnit: 10_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 19, NamePT: "Lofts Smart", OriginalName: "Cottage Terrace", Type: NodeLandLot, Group: "GROUP_2", GroupLabel: "Grupo 2 (Digital)", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 12_00, ImprovementBaseUnit: 12_00, ImprovementCost: 50_00, ColorHex: ColorGroup2},
	{Index: 20, NamePT: "Praça Wi-Fi / Apoio Social", OriginalName: "Central Park / Poorhouse", Type: NodeParkAndPoorhouse, Group: "CORNER", Icon: "volunteer_activism", Purchasable: false, ColorHex: ColorSurface, Subtitle: "Livre / Abrigo Sem Taxa"},

	// LADO SUPERIOR (21 a 30)
	{Index: 21, NamePT: "Rua da Fibra", OriginalName: "Easy Street", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 12_00, ImprovementBaseUnit: 12_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 22, NamePT: "Sorte ou Azar", OriginalName: "Chance", Type: NodeActionCard, Group: "CARD", Icon: "style", Purchasable: false, ColorHex: ColorUtilityTax, Subtitle: "Saca Carta"},
	{Index: 23, NamePT: "Av. Inovação", OriginalName: "George Street", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 14_00, ImprovementBaseUnit: 14_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 24, NamePT: "Edifício Smart", OriginalName: "Maguire Flats", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 14_00, ImprovementBaseUnit: 14_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 25, NamePT: "Rede 6G", OriginalName: "Gee Whiz R.R.", Type: NodeRailroad, Group: "RAILROAD", GroupLabel: "Backbone & Mobilidade", Icon: "cell_tower", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorRailroad},
	{Index: 26, NamePT: "Al. Drones", OriginalName: "Fairhope Avenue", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 16_00, ImprovementBaseUnit: 16_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 27, NamePT: "Carros Elétr.", OriginalName: "Slambang Trolley", Type: NodeRailroad, Group: "RAILROAD", GroupLabel: "Backbone & Mobilidade", Icon: "electric_car", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorRailroad},
	{Index: 28, NamePT: "Praça da IA", OriginalName: "Johnson Circle", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 16_00, ImprovementBaseUnit: 16_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 29, NamePT: "Streaming Hub", OriginalName: "The Bowery", Type: NodeLandLot, Group: "GROUP_3", GroupLabel: "Grupo 3 (Inovação)", Purchasable: true, PurchasePrice: 75_00, BaseRentOrFee: 18_00, ImprovementBaseUnit: 18_00, ImprovementCost: 75_00, ColorHex: ColorGroup3},
	{Index: 30, NamePT: "Condomínio VIP", OriginalName: "Lord Blueblood's Estate", Type: NodeGoToJail, Group: "CORNER", Icon: "security", Purchasable: false, ColorHex: ColorTrespass, Subtitle: "Proibido Invadir — Vá p/ Bloqueio"},

	// LADO DIREITO (31 a 40)
	{Index: 31, NamePT: "Distrito IA", OriginalName: "Broadway", Type: NodeLandLot, Group: "GROUP_4", GroupLabel: "Grupo 4 (Mercado & IA)", Purchasable: true, PurchasePrice: 100_00, BaseRentOrFee: 18_00, ImprovementBaseUnit: 18_00, ImprovementCost: 100_00, ColorHex: ColorGroup4},
	{Index: 32, NamePT: "Plano Saúde", OriginalName: "Necessity: Clothing", Type: NodeAbsoluteNec, Group: "", Icon: "medical_services", Purchasable: false, BaseRentOrFee: 10_00, ColorHex: ColorUtilityTax, Subtitle: "Serviço Essencial"},
	{Index: 33, NamePT: "Praça Futuro", OriginalName: "Madison Square", Type: NodeLandLot, Group: "GROUP_4", GroupLabel: "Grupo 4 (Mercado & IA)", Purchasable: true, PurchasePrice: 100_00, BaseRentOrFee: 20_00, ImprovementBaseUnit: 20_00, ImprovementCost: 100_00, ColorHex: ColorGroup4},
	{Index: 34, NamePT: "5ª Av. Digital", OriginalName: "Fifth Avenue", Type: NodeLandLot, Group: "GROUP_4", GroupLabel: "Grupo 4 (Mercado & IA)", Purchasable: true, PurchasePrice: 100_00, BaseRentOrFee: 20_00, ImprovementBaseUnit: 20_00, ImprovementCost: 100_00, ColorHex: ColorGroup4},
	{Index: 35, NamePT: "Trem Bala", OriginalName: "P.D. & Q. R.R.", Type: NodeRailroad, Group: "RAILROAD", GroupLabel: "Backbone & Mobilidade", Icon: "directions_railway", Purchasable: true, PurchasePrice: 50_00, BaseRentOrFee: 5_00, ColorHex: ColorRailroad},
	{Index: 36, NamePT: "Av. Startups", OriginalName: "Grand Boulevard", Type: NodeLandLot, Group: "GROUP_4", GroupLabel: "Grupo 4 (Mercado & IA)", Purchasable: true, PurchasePrice: 100_00, BaseRentOrFee: 22_00, ImprovementBaseUnit: 22_00, ImprovementCost: 100_00, ColorHex: ColorGroup4},
	{Index: 37, NamePT: "Sorte ou Azar", OriginalName: "Chance", Type: NodeActionCard, Group: "CARD", Icon: "style", Purchasable: false, ColorHex: ColorUtilityTax, Subtitle: "Saca Carta"},
	{Index: 38, NamePT: "Faria Lima", OriginalName: "Wall Street", Type: NodeLandLot, Group: "GROUP_4", GroupLabel: "Grupo 4 (Mercado & IA)", Purchasable: true, PurchasePrice: 100_00, BaseRentOrFee: 22_00, ImprovementBaseUnit: 22_00, ImprovementCost: 100_00, ColorHex: ColorGroup4},
	{Index: 39, NamePT: "Imposto Luxo", OriginalName: "Luxury $75", Type: NodeTaxOrFee, Group: "", Icon: "diamond", Purchasable: false, BaseRentOrFee: 75_00, ColorHex: ColorUtilityTax, Subtitle: "Taxa de Luxo"},
	{Index: 40, NamePT: "Ponto Partida", OriginalName: "Mother Earth", Type: NodeStart, Group: "CORNER", Icon: "language", Purchasable: false, BaseRentOrFee: 100_00, ColorHex: "#86F2E4", Subtitle: "Comece Aqui — Ciclo Produtivo"},
}

var actionCards = []ActionCardSpec{
	{
		ID:         "C01",
		Text:       "Projeto open-source adotado globalmente na rede! Receba $100.",
		ActionType: CardCreditPlayer,
		Amount:     100_00,
	},
	{
		ID:           "C02",
		Text:         "O oligopólio da nuvem elevou o custo dos servidores. Pague $25 ao dono de Serviços de Nuvem & 5G ou ao Banco.",
		ActionType:   CardPaySectorOwnerOrBank,
		TargetSector: SectorCoalMines,
		Amount:       25_00,
	},
	{
		ID:         "C03",
		Text:       "Firewall acionado por invadir o Condomínio VIP! Vá diretamente para o Bloqueio (Casa 10).",
		ActionType: CardSendToJail,
		TargetNode: 10,
	},
	{
		ID:         "C04",
		Text:       "Apagão nas redes 5G e transporte elétrico paralisa a mobilidade. Perca 1 turno.",
		ActionType: CardSkipNextTurn,
		SkipTurns:  1,
	},
	{
		ID:         "C05",
		Text:       "Imposto Único sobre imóveis parados. Pague $10 por cada propriedade sua ao Tesouro Público.",
		ActionType: CardPayPerLandLotToTreasury,
		Amount:     10_00,
	},
	{
		ID:          "C06",
		Text:        "Habeas Corpus Digital concedido! Guarde este token para sair livre do Bloqueio.",
		ActionType:  CardGrantItem,
		ItemGranted: ItemGetOutOfJailCard,
	},
	{
		ID:            "C07",
		Text:          "Avance até o Ponto de Partida (Casa 40) e receba seu salário da volta.",
		ActionType:    CardMoveToNode,
		TargetNode:    40,
		CollectPassGo: true,
	},
	{
		ID:         "C08",
		Text:       "Crash repentino na Bolsa Cripto! Pague $20 ao dono da Bolsa Cripto ou ao Tesouro Público.",
		ActionType: CardPayNodeOwnerOrTreasury,
		TargetNode: 8,
		Amount:     20_00,
	},
	{
		ID:         "C09",
		Text:       "Recorde de entregas e vendas digitais na semana. Receba $40.",
		ActionType: CardCreditPlayer,
		Amount:     40_00,
	},
	{
		ID:         "C10",
		Text:       "Despesas extras com energia, internet e plano de saúde. Pague $20.",
		ActionType: CardDebitPlayer,
		Amount:     20_00,
	},
	{
		ID:            "C11",
		Text:          "Conexão livre na Praça Wi-Fi (Casa 20). Avance para descansar sem taxas.",
		ActionType:    CardMoveToNode,
		TargetNode:    20,
		CollectPassGo: false,
	},
	{
		ID:         "C12",
		Text:       "Dividendo digital distribuído pelo Tesouro Público. Receba $30.",
		ActionType: CardCreditFromTreasuryOrBank,
		Amount:     30_00,
	},
}

func GetNode(index int) (BoardNodeSpec, error) {
	if index < 1 || index > 40 {
		return BoardNodeSpec{}, fmt.Errorf("invalid board index %d: must be between 1 and 40", index)
	}
	return boardNodes[index-1], nil
}

func AllNodes() []BoardNodeSpec {
	out := make([]BoardNodeSpec, 40)
	copy(out, boardNodes[:])
	return out
}

func GroupNodes(group string) []int {
	var indices []int
	for _, n := range boardNodes {
		if n.Group == group && n.Type == NodeLandLot {
			indices = append(indices, n.Index)
		}
	}
	return indices
}

func AllLaborSectors() []LaborSectorSpec {
	out := make([]LaborSectorSpec, len(laborSectors))
	copy(out, laborSectors)
	return out
}

func GetLaborSector(id SectorID) (LaborSectorSpec, bool) {
	for _, s := range laborSectors {
		if s.ID == id {
			return s, true
		}
	}
	return LaborSectorSpec{}, false
}

func AdjacentSectorForPosition(pos int) (LaborSectorSpec, bool) {
	for _, s := range laborSectors {
		if pos >= s.MinNode && pos <= s.MaxNode {
			return s, true
		}
	}
	return LaborSectorSpec{}, false
}

func AllActionCards() []ActionCardSpec {
	out := make([]ActionCardSpec, len(actionCards))
	copy(out, actionCards)
	return out
}

func GetActionCard(id string) (ActionCardSpec, bool) {
	for _, c := range actionCards {
		if c.ID == id {
			return c, true
		}
	}
	return ActionCardSpec{}, false
}

func ValidateCatalog() error {
	for i, n := range boardNodes {
		if n.Index != i+1 {
			return fmt.Errorf("node array mismatch at %d: got index %d", i, n.Index)
		}
		if n.NamePT == "" {
			return fmt.Errorf("node %d has empty Portuguese name", n.Index)
		}
		if n.Purchasable && n.PurchasePrice <= 0 {
			return fmt.Errorf("purchasable node %d must have positive price", n.Index)
		}
		if n.Type == NodeLandLot && n.ImprovementBaseUnit <= 0 {
			return fmt.Errorf("land lot %d must have positive improvement base unit", n.Index)
		}
	}
	if len(laborSectors) != 4 {
		return fmt.Errorf("expected 4 labor sectors, got %d", len(laborSectors))
	}
	if len(actionCards) != 12 {
		return fmt.Errorf("expected 12 action cards, got %d", len(actionCards))
	}
	return nil
}
