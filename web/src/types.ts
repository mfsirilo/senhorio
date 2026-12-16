export type GameMode = 'ANTI_MONOPOLIST' | 'MONOPOLIST';
export type MatchStatus = 'WAITING' | 'IN_PROGRESS' | 'FINISHED';
export type TurnPhase =
  | 'AWAITING_ROLL'
  | 'RESOLVING_MOVEMENT'
  | 'AWAITING_DECISION'
  | 'AUCTION_IN_PROGRESS'
  | 'DEBT_RESOLUTION'
  | 'MANAGEMENT_PHASE'
  | 'END_OF_ROUND_HOOKS'
  | 'GAME_OVER';

export type PlayerStatus = 'ACTIVE' | 'IN_JAIL' | 'IN_POORHOUSE' | 'BANKRUPT' | 'RESIGNED';

export type SectorID =
  | 'SECTOR_TIMBERLAND'
  | 'SECTOR_FARMLANDS'
  | 'SECTOR_COAL_MINES'
  | 'SECTOR_OIL_FIELDS';

export interface UserAccount {
  id: string;
  handle: string;
  email: string;
  pawn_color: string;
  created_at?: string;
}

export interface BoardNodeSpec {
  index: number;
  name_pt: string;
  original_name: string;
  type: string;
  group: string;
  group_label?: string;
  icon?: string;
  purchasable: boolean;
  purchase_price: number; // cents
  base_rent_or_fee: number; // cents
  improvement_base_unit: number; // cents
  improvement_cost: number; // cents
  color_hex: string;
  subtitle?: string;
}

export interface LaborSectorSpec {
  id: SectorID;
  name_pt: string;
  short_label?: string;
  original_name: string;
  side: 'BOTTOM' | 'LEFT' | 'TOP' | 'RIGHT';
  min_node: number;
  max_node: number;
  purchasable: boolean;
  purchase_price: number; // cents
  wages: number; // cents
  land_rent: number; // cents
  regime_desc: string;
  color_hex: string;
}

export interface ActionCardSpec {
  id: string;
  text: string;
  action_type: string;
}

export interface BoardCatalog {
  nodes: BoardNodeSpec[];
  labor_sectors: LaborSectorSpec[];
  action_cards: ActionCardSpec[];
  parameters: {
    initial_player_balance: number;
    mother_earth_cycle_wage: number;
    jail_bail_fee: number;
    speculation_ante: number;
    mortgage_rate_percent: number;
    unmortgage_interest: number;
    improvement_multipliers: number[];
    collective_win_net_worth: number;
    poorhouse_relief_aid: number;
    mother_earth_wage_boost: number;
    nationalize_railroads: number;
    nationalize_utilities: number;
    nationalize_sectors: number;
  };
}

export interface PublicTreasury {
  match_id: string;
  fund_balance: number;
  fund_balance_dollars: number;
  railroads_nationalized: boolean;
  utilities_nationalized: boolean;
  sectors_nationalized: boolean;
  total_dividends_paid: number;
  total_dividends_dollars: number;
}

export interface InventoryItem {
  id: string;
  player_id: string;
  item_type: string;
  acquired_at_turn: number;
}

export interface Player {
  id: string;
  match_id: string;
  user_id?: string; // conta que controla o peão
  is_bot?: boolean; // jogador virtual, movido pelo servidor
  user_name: string;
  color: string;
  turn_order: number;
  balance: number;
  balance_dollars: number;
  net_worth: number;
  net_worth_dollars: number;
  position: number;
  status: PlayerStatus;
  jail_turns: number;
  consecutive_doubles: number;
  skip_next_turn: boolean;
  inventory: InventoryItem[];
}

/** Fora da disputa: faliu ou desistiu. */
export function isOut(p: Player): boolean {
  return p.status === 'BANKRUPT' || p.status === 'RESIGNED';
}

export interface AssetState {
  id: string;
  match_id: string;
  board_index: number;
  asset_type: string;
  owner_player_id: string | null;
  improvements_count: number;
  is_mortgaged: boolean;
  is_publicly_owned: boolean;
}

export interface LaborSectorState {
  id: string;
  match_id: string;
  sector_id: SectorID;
  owner_player_id: string | null;
  is_nationalized: boolean;
  total_workers_served: number;
}

export interface AuctionState {
  id: string;
  match_id: string;
  asset_id?: string;
  board_index: number;
  highest_bid: number;
  highest_bid_dollars: number;
  highest_bidder_id: string | null;
  passed_player_ids: string[];
  expires_in_ms: number; // tempo que resta para responder, contado quando o servidor enviou
  status: string;
}

export interface LedgerTransaction {
  id: string;
  match_id: string;
  turn_number: number;
  source_type: 'BANK' | 'PUBLIC_TREASURY' | 'PLAYER';
  source_id: string;
  dest_type: 'BANK' | 'PUBLIC_TREASURY' | 'PLAYER';
  dest_id: string;
  amount: number;
  amount_dollars: number;
  tx_type: string;
  description: string;
  created_at: string;
}

export interface GameEvent {
  sequence_id?: number;
  match_id: string;
  type: string;
  payload: Record<string, unknown>;
  created_at: string;
}

export interface MatchState {
  id: string;
  name: string;
  game_mode: GameMode;
  status: MatchStatus;
  turn_phase: TurnPhase;
  current_turn: number;
  current_player_order: number;
  mother_earth_wage: number;
  mother_earth_dollars: number;
  pending_asset_index?: number;
  worked_this_turn: boolean;
  speculated_this_turn: boolean;
  rolled_doubles_extra: boolean;
  turn_idle?: boolean; // só resta encerrar o turno
  winner_summary?: string;
  invite_code?: string;
  is_private?: boolean;
  max_players?: number;
  version: number;
  treasury: PublicTreasury;
  players: Player[];
  assets: AssetState[];
  labor_sectors: LaborSectorState[];
  active_auction?: AuctionState | null;
  recent_transactions?: LedgerTransaction[];
}

export interface MatchSummary {
  id: string;
  name: string;
  game_mode: GameMode;
  status: MatchStatus;
  current_turn: number;
  players_count: number;
  max_players?: number;
  invite_code?: string;
  is_private?: boolean;
  created_at: string;
}

export interface DiceRoll {
  die1: number;
  die2: number;
  sum: number;
  playerId: string;
  playerName: string;
  toPosition?: number; // ausente quando o peão não anda (ex.: Bloqueio)
}

export interface ActionCardDraw {
  id: string;
  text: string;
  playerName: string;
}

export interface GameCommand {
  type: string;
  player_id: string;
  board_index?: number;
  sector_id?: SectorID;
  bid_dollars?: number;
}

export function formatMoneyCents(cents: number): string {
  const sign = cents < 0 ? '-' : '';
  const abs = Math.abs(cents);
  if (abs % 100 === 0) {
    return `${sign}$${Math.round(abs / 100)}`;
  }
  return `${sign}$${(abs / 100).toFixed(2)}`;
}

export function formatDollars(dollars: number): string {
  const sign = dollars < 0 ? '-' : '';
  const abs = Math.abs(dollars);
  if (Math.abs(abs - Math.round(abs)) < 0.001) {
    return `${sign}$${Math.round(abs)}`;
  }
  return `${sign}$${abs.toFixed(2)}`;
}
