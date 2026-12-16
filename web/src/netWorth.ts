import { BoardCatalog, formatMoneyCents, MatchState, Player } from './types';

export interface WorthItem {
  name: string;
  detail: string;
  color: string;
  value: number; // centavos
}

export interface WorthBreakdown {
  cash: number;
  properties: WorthItem[];
  improvements: WorthItem[];
  sectors: WorthItem[];
}

/** De onde vem o patrimônio do jogador. Segue CalculateNetWorth do motor: a soma tem de dar `net_worth`. */
export function worthBreakdown(catalog: BoardCatalog, match: MatchState, player: Player): WorthBreakdown {
  const out: WorthBreakdown = { cash: player.balance, properties: [], improvements: [], sectors: [] };
  const rate = catalog.parameters.mortgage_rate_percent;

  for (const node of catalog.nodes) {
    const asset = match.assets.find((a) => a.board_index === node.index);
    if (!asset || asset.owner_player_id !== player.id || asset.is_publicly_owned) continue;
    out.properties.push({
      name: node.name_pt,
      detail: asset.is_mortgaged ? `hipotecada, vale ${rate}%` : '',
      color: node.color_hex,
      value: asset.is_mortgaged ? Math.trunc((node.purchase_price * rate) / 100) : node.purchase_price,
    });
    const n = asset.improvements_count;
    if (n > 0) {
      out.improvements.push({
        name: node.name_pt,
        detail: `${n} ${n === 1 ? 'nível' : 'níveis'} × ${formatMoneyCents(node.improvement_cost)}`,
        color: node.color_hex,
        value: n * node.improvement_cost,
      });
    }
  }
  for (const spec of catalog.labor_sectors) {
    const sector = match.labor_sectors.find((s) => s.sector_id === spec.id);
    if (sector?.owner_player_id !== player.id || sector.is_nationalized) continue;
    out.sectors.push({ name: spec.name_pt, detail: '', color: spec.color_hex, value: spec.purchase_price });
  }
  return out;
}
