import React from 'react';
import {
  formatDollars,
  formatMoneyCents,
  GameCommand,
  LaborSectorSpec,
  MatchState,
  Player,
  SectorID,
} from '../types';

interface CenterCoreProps {
  sectors: LaborSectorSpec[];
  match: MatchState;
  actingPlayer: Player | null;
  lastDice: { die1: number; die2: number; sum: number; playerName: string } | null;
  lastCard: { id: string; text: string; playerName: string } | null;
  onSelectSector: (sector: LaborSectorSpec) => void;
  onSendCommand: (cmd: GameCommand) => void;
}

export const CenterCore: React.FC<CenterCoreProps> = ({
  sectors,
  match,
  actingPlayer,
  lastDice,
  lastCard,
  onSelectSector,
  onSendCommand,
}) => {
  const findState = (id: SectorID) => match.labor_sectors.find((s) => s.sector_id === id);

  const isAdjacentToActing = (spec: LaborSectorSpec) => {
    if (!actingPlayer) return false;
    return actingPlayer.position >= spec.min_node && actingPlayer.position <= spec.max_node;
  };

  const currTurnPlayer = match.players.find((p) => p.turn_order === match.current_player_order);
  const adjacentSectorForActing = sectors.find((s) => isAdjacentToActing(s)) || null;
  const canQuickWork =
    actingPlayer &&
    currTurnPlayer?.id === actingPlayer.id &&
    !match.worked_this_turn &&
    actingPlayer.status === 'ACTIVE' &&
    Boolean(adjacentSectorForActing);

  const topSpec = sectors.find((s) => s.side === 'TOP');
  const leftSpec = sectors.find((s) => s.side === 'LEFT');
  const rightSpec = sectors.find((s) => s.side === 'RIGHT');
  const bottomSpec = sectors.find((s) => s.side === 'BOTTOM');

  const renderHorizontalSector = (spec: LaborSectorSpec | undefined, gridRow: number) => {
    if (!spec) return null;
    const st = findState(spec.id);
    const isNat = Boolean(st?.is_nationalized || match.treasury.sectors_nationalized || !spec.purchasable);
    const adj = isAdjacentToActing(spec);

    return (
      <button
        type="button"
        onClick={() => onSelectSector(spec)}
        style={{ gridRow, gridColumn: 2 }}
        className={`rounded-sm px-2 flex items-center justify-between gap-2 transition-colors overflow-hidden ${
          adj
            ? 'bg-light-secondary-container/70 border-2 border-light-secondary'
            : isNat
            ? 'bg-light-secondary-container/40 border border-light-secondary hover:bg-light-secondary-container/60'
            : 'bg-utility/25 border border-light-on-surface hover:bg-utility/40'
        }`}
      >
        <span
          className={`font-title text-[10px] sm:text-[11px] font-bold uppercase truncate ${
            isNat || adj ? 'text-light-on-secondary-container' : 'text-light-on-surface'
          }`}
        >
          {spec.short_label || spec.name_pt}
          {adj && !match.worked_this_turn ? ' [ADJACENTE]' : ''}
        </span>
        <span
          className={`font-mono text-[9px] sm:text-[10px] shrink-0 ${
            isNat || adj ? 'text-light-on-secondary-container' : 'text-light-on-surface'
          }`}
        >
          Salário {formatMoneyCents(spec.wages)} •{' '}
          {isNat ? 'Taxa $0' : `Aluguel ${formatMoneyCents(spec.land_rent)}`}
          {spec.purchasable && !isNat && !st?.owner_player_id
            ? ` • Conc. ${formatMoneyCents(spec.purchase_price)}`
            : ''}
        </span>
      </button>
    );
  };

  const renderVerticalSector = (spec: LaborSectorSpec | undefined, gridColumn: number, isLeft: boolean) => {
    if (!spec) return null;
    const st = findState(spec.id);
    const isNat = Boolean(st?.is_nationalized || match.treasury.sectors_nationalized || !spec.purchasable);
    const adj = isAdjacentToActing(spec);

    return (
      <button
        type="button"
        onClick={() => onSelectSector(spec)}
        style={{ gridRow: 2, gridColumn }}
        className={`rounded-sm py-2 flex items-center justify-center transition-colors overflow-hidden ${
          adj
            ? 'bg-light-secondary-container/60 border-2 border-light-secondary hover:bg-light-secondary-container'
            : isNat
            ? 'bg-light-secondary-container/40 border border-light-secondary hover:bg-light-secondary-container/60'
            : 'bg-utility/25 border border-light-on-surface hover:bg-utility/40'
        }`}
      >
        <span
          className={`${
            isLeft ? 'vertical-text-left' : 'vertical-text-right'
          } font-title text-[10px] sm:text-[11px] font-bold uppercase tracking-wide whitespace-nowrap ${
            isNat || adj ? 'text-light-on-secondary-container' : 'text-light-on-surface'
          }`}
        >
          {spec.short_label || spec.name_pt} • {formatMoneyCents(spec.wages)}
          {adj && !match.worked_this_turn ? ' [ADJACENTE]' : isNat ? ' [LIVRE]' : ''}
        </span>
      </button>
    );
  };

  const turnBadge = String(match.current_turn).padStart(2, '0');

  return (
    <div
      style={{ gridRow: '2 / 11', gridColumn: '2 / 11' }}
      className="bg-light-surface grid grid-cols-[38px_1fr_38px] sm:grid-cols-[44px_1fr_44px] grid-rows-[38px_1fr_38px] sm:grid-rows-[44px_1fr_44px] gap-1 p-1"
    >
      {renderHorizontalSector(topSpec, 1)}
      {renderVerticalSector(leftSpec, 1, true)}
      {renderVerticalSector(rightSpec, 3, false)}
      {renderHorizontalSector(bottomSpec, 3)}

      {/* PAINEL CENTRAL DUPLO */}
      <div style={{ gridRow: 2, gridColumn: 2 }} className="grid grid-rows-2 gap-1.5 p-0.5 sm:p-1 min-h-0">
        {/* Metade Superior: DIVERSOS */}
        <div className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded p-2 sm:p-gutter-md flex flex-col justify-between min-h-0">
          <div className="flex items-center justify-between gap-2 border-b border-light-outline-variant pb-1">
            <span
              className={`px-2 py-0.5 border rounded-sm font-label text-[10px] sm:text-label-md truncate ${
                match.game_mode === 'ANTI_MONOPOLIST'
                  ? 'bg-light-secondary-container text-light-on-secondary-container border-light-secondary'
                  : 'bg-light-surface-variant text-light-primary border-light-primary'
              }`}
            >
              {match.game_mode === 'ANTI_MONOPOLIST'
                ? 'ECONOMIA ABERTA (GEORGISTA)'
                : 'BIG TECH (MONOPOLISTA)'}
            </span>
            <span className="font-mono text-[11px] sm:text-mono-md text-light-on-surface tabular-nums shrink-0">
              RODADA #{turnBadge}
            </span>
          </div>

          {/* Carta Sorte ou Azar */}
          <div className="bg-light-surface-container-low border border-light-outline rounded p-1.5 sm:p-gutter-sm my-1 overflow-hidden">
            <div className="flex items-center justify-between mb-0.5">
              <span className="font-label text-[10px] sm:text-[11px] font-bold text-light-primary uppercase">
                Baralho Sorte ou Azar
              </span>
              <span className="font-mono text-[10px] sm:text-[11px] text-light-on-surface-variant">
                {lastCard ? `[${lastCard.id}]` : '[12 CARTAS]'}
              </span>
            </div>
            <p className="font-body text-[11px] sm:text-body-sm text-light-on-surface leading-snug line-clamp-2">
              {lastCard
                ? `“${lastCard.text}” (${lastCard.playerName})`
                : 'Caia nas Casas 22 ou 37 para sacar eventos econômicos da rede.'}
            </p>
          </div>

          {/* Última Rolagem + Atalho Trabalhar */}
          <div className="flex flex-wrap items-center justify-between gap-1.5 pt-0.5">
            <div className="flex items-center gap-1.5 font-mono text-[10px] sm:text-mono-sm text-light-on-surface">
              <span className="material-symbols-outlined text-[15px] text-light-primary" aria-hidden="true">
                casino
              </span>
              {lastDice ? (
                <span>
                  {lastDice.playerName}: [{lastDice.die1}] + [{lastDice.die2}] = <strong>{lastDice.sum}</strong>
                </span>
              ) : (
                <span>Aguardando dados...</span>
              )}
            </div>

            {canQuickWork && actingPlayer && adjacentSectorForActing && (
              <button
                type="button"
                onClick={() =>
                  onSendCommand({
                    type: 'CMD_WORK_SECTOR',
                    player_id: actingPlayer.id,
                    sector_id: adjacentSectorForActing.id,
                  })
                }
                className="inline-flex items-center gap-1 px-2 py-0.5 sm:px-2.5 sm:py-1 bg-light-secondary text-light-on-secondary rounded-sm border border-light-on-surface font-label text-[10px] sm:text-[11px] hover:opacity-90"
              >
                <span className="material-symbols-outlined text-[13px]" aria-hidden="true">
                  work
                </span>
                <span>Trabalhar Agora (+{formatMoneyCents(adjacentSectorForActing.wages)})</span>
              </button>
            )}
          </div>
        </div>

        {/* Metade Inferior: TESOURO PÚBLICO */}
        <div className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded p-2 sm:p-gutter-md flex flex-col justify-between min-h-0">
          <div className="flex items-center justify-between gap-2">
            <span className="font-headline text-xs sm:text-title-md text-light-on-surface uppercase tracking-wide">
              TESOURO PÚBLICO
            </span>
            {/* 5 Medalhões Monetários */}
            <div className="flex items-center gap-1" aria-label="Denominações monetárias">
              <span className="w-5 h-5 sm:w-6 sm:h-6 rounded-full bg-light-surface-container-lowest border border-light-on-surface flex items-center justify-center font-mono text-[8px] sm:text-[9px] font-bold">
                $1
              </span>
              <span className="w-5 h-5 sm:w-6 sm:h-6 rounded-full bg-group-1/40 border border-light-on-surface flex items-center justify-center font-mono text-[8px] sm:text-[9px] font-bold">
                $5
              </span>
              <span className="w-5 h-5 sm:w-6 sm:h-6 rounded-full bg-utility/40 border border-light-on-surface flex items-center justify-center font-mono text-[8px] sm:text-[9px] font-bold">
                $10
              </span>
              <span className="w-5 h-5 sm:w-6 sm:h-6 rounded-full bg-backbone/40 border border-light-on-surface flex items-center justify-center font-mono text-[8px] sm:text-[9px] font-bold">
                $50
              </span>
              <span className="w-5 h-5 sm:w-6 sm:h-6 rounded-full bg-light-secondary-container border border-light-on-surface flex items-center justify-center font-mono text-[8px] sm:text-[9px] font-bold">
                $100
              </span>
            </div>
          </div>

          {/* Mostrador Duplo Central */}
          <div className="grid grid-cols-2 gap-gutter-sm my-1">
            <div className="bg-light-surface-container-lowest border border-light-on-surface rounded p-1.5 sm:p-2 text-center">
              <span className="block font-label text-[9px] sm:text-[10px] text-light-on-surface-variant uppercase">
                Cofre Público
              </span>
              <span className="font-mono text-base sm:text-headline-md text-light-secondary tabular-nums">
                {formatDollars(match.treasury.fund_balance_dollars)}
              </span>
            </div>
            <div className="bg-light-surface-container-lowest border border-light-on-surface rounded p-1.5 sm:p-2 text-center">
              <span className="block font-label text-[9px] sm:text-[10px] text-light-on-surface-variant uppercase">
                Salário da Volta
              </span>
              <span className="font-mono text-base sm:text-headline-md text-light-on-surface tabular-nums">
                {formatDollars(match.mother_earth_dollars)}
              </span>
            </div>
          </div>

          {/* Metas de Estatização Georgista */}
          {match.game_mode === 'ANTI_MONOPOLIST' ? (
            <div className="grid grid-cols-3 gap-1 text-center">
              <div
                className={`px-1 py-0.5 sm:px-1.5 sm:py-1 rounded-sm font-label text-[9px] sm:text-[10px] truncate ${
                  match.treasury.railroads_nationalized
                    ? 'bg-light-secondary text-light-on-secondary font-semibold'
                    : 'bg-light-surface-container-lowest border border-light-outline text-light-on-surface'
                }`}
              >
                {match.treasury.railroads_nationalized ? '✓ 5G / 6G Grátis' : '1º 5G / 6G ($200)'}
              </div>
              <div
                className={`px-1 py-0.5 sm:px-1.5 sm:py-1 rounded-sm font-label text-[9px] sm:text-[10px] truncate ${
                  match.treasury.utilities_nationalized
                    ? 'bg-light-secondary text-light-on-secondary font-semibold'
                    : 'bg-light-surface-container-lowest border border-light-outline text-light-on-surface'
                }`}
              >
                {match.treasury.utilities_nationalized ? '✓ Energia Grátis' : '2º Energia ($100)'}
              </div>
              <div
                className={`px-1 py-0.5 sm:px-1.5 sm:py-1 rounded-sm font-label text-[9px] sm:text-[10px] truncate ${
                  match.treasury.sectors_nationalized
                    ? 'bg-light-secondary text-light-on-secondary font-semibold'
                    : 'bg-light-surface-container-lowest border border-light-outline text-light-on-surface'
                }`}
              >
                {match.treasury.sectors_nationalized ? '✓ Setores (+$20)' : '3º Setores ($300)'}
              </div>
            </div>
          ) : (
            <div className="px-2 py-1 bg-light-surface-variant/60 border border-light-primary rounded-sm text-center font-label text-[10px] text-light-primary">
              Regime Big Tech: Rendas privadas • Último operador solvente vence
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
