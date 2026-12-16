import React from 'react';
import {
  BoardCatalog,
  BoardNodeSpec,
  formatMoneyCents,
  GameCommand,
  isOut,
  LaborSectorSpec,
  MatchState,
  Player,
} from '../types';
import { CenterCore } from './CenterCore';
import { PawnPiece } from './PawnPiece';
import { pendingPurchase, PropertyCards, ViewedCard } from './PropertyCard';

interface Board1906Props {
  catalog: BoardCatalog;
  match: MatchState;
  actingPlayer: Player | null;
  selectedNodeIndex: number | null;
  lastDice: { die1: number; die2: number; sum: number; playerName: string } | null;
  lastCard: { id: string; text: string; playerName: string } | null;
  viewedCard: ViewedCard | null;
  onCloseCard: () => void;
  onSelectNode: (index: number) => void;
  onSelectSector: (sector: LaborSectorSpec) => void;
  onSendCommand: (cmd: GameCommand) => void;
}

function nodeGridPosition(index: number): { gridRow: number; gridColumn: number } {
  if (index === 40) return { gridRow: 11, gridColumn: 11 };
  if (index >= 1 && index <= 9) return { gridRow: 11, gridColumn: 11 - index };
  if (index === 10) return { gridRow: 11, gridColumn: 1 };
  if (index >= 11 && index <= 19) return { gridRow: 21 - index, gridColumn: 1 };
  if (index === 20) return { gridRow: 1, gridColumn: 1 };
  if (index >= 21 && index <= 29) return { gridRow: 1, gridColumn: index - 19 };
  if (index === 30) return { gridRow: 1, gridColumn: 11 };
  return { gridRow: index - 29, gridColumn: 11 };
}

export const Board1906: React.FC<Board1906Props> = ({
  catalog,
  match,
  actingPlayer,
  selectedNodeIndex,
  lastDice,
  lastCard,
  viewedCard,
  onCloseCard,
  onSelectNode,
  onSelectSector,
  onSendCommand,
}) => {
  const currentTurnOrder = match.current_player_order;

  const renderPawnCluster = (players: Player[], posClass = 'right-1 bottom-1', size = 21) => {
    if (players.length === 0) return null;
    const sorted = [...players].sort((a, b) => {
      if (a.turn_order === currentTurnOrder) return 1;
      if (b.turn_order === currentTurnOrder) return -1;
      return a.turn_order - b.turn_order;
    });
    return (
      <div className={`absolute ${posClass} flex items-end -space-x-1.5 z-20 pointer-events-none`}>
        {sorted.map((p) => (
          <PawnPiece
            key={p.id}
            color={p.color}
            label={p.user_name.slice(0, 1).toUpperCase()}
            userName={p.user_name}
            isCurrentTurn={match.status === 'IN_PROGRESS' && p.turn_order === currentTurnOrder}
            status={p.status}
            size={players.length > 3 ? Math.max(17, size - 3) : size}
          />
        ))}
      </div>
    );
  };

  const renderCornerCell = (
    node: BoardNodeSpec,
    playersHere: Player[],
    posStyle: { gridRow: number; gridColumn: number },
    ringClass: string
  ) => {
    // CANTO 20: PRAÇA WI-FI / APOIO SOCIAL (Topo Esquerdo)
    if (node.index === 20) {
      const socialResidents = playersHere.filter((p) => p.status === 'IN_POORHOUSE');
      const parkVisitors = playersHere.filter((p) => p.status !== 'IN_POORHOUSE');
      return (
        <div
          key={20}
          onClick={() => onSelectNode(20)}
          style={posStyle}
          className={`bg-light-surface-container-lowest p-1 flex flex-col justify-between cursor-pointer hover:bg-light-surface-container-low relative ${ringClass}`}
        >
          <div className="bg-group-1/30 border-b border-light-on-surface px-1 py-0.5 flex items-center justify-between relative">
            <span className="font-mono text-[10px] font-bold text-light-on-surface">20</span>
            <span className="font-label text-[8px] sm:text-[9px] font-bold text-light-on-surface uppercase">
              PRAÇA WI-FI
            </span>
            {renderPawnCluster(parkVisitors, 'right-1 -bottom-2', 18)}
          </div>
          <div className="flex-1 flex flex-col items-center justify-center text-center p-0.5 bg-light-primary-container/10 border border-dashed border-light-primary/40 mt-0.5 rounded-sm relative">
            <span className="material-symbols-outlined text-[15px] text-light-primary" aria-hidden="true">
              volunteer_activism
            </span>
            <span className="font-title text-[8px] sm:text-[9px] font-bold leading-tight text-light-on-surface uppercase">
              Apoio Social
            </span>
            <span className="font-mono text-[8px] text-light-on-surface-variant">Abrigo Sem Taxa</span>
            {renderPawnCluster(socialResidents, 'right-1 bottom-0.5', 19)}
          </div>
        </div>
      );
    }

    // CANTO 30: CONDOMÍNIO VIP (Topo Direito)
    if (node.index === 30) {
      return (
        <div
          key={30}
          onClick={() => onSelectNode(30)}
          style={posStyle}
          className={`bg-light-error-container p-1 flex flex-col justify-between items-center cursor-pointer hover:opacity-95 text-center relative ${ringClass}`}
        >
          <span className="w-full px-1 py-0.5 bg-firewall text-light-on-error font-mono text-[8px] font-bold rounded-sm uppercase">
            Proibido Invadir
          </span>
          <span className="material-symbols-outlined text-[20px] text-firewall" aria-hidden="true">
            security
          </span>
          <span className="font-title text-[9px] font-bold leading-tight text-light-on-error-container uppercase">
            Condomínio VIP
          </span>
          <span className="font-mono text-[8px] font-bold text-light-on-error-container">VÁ P/ BLOQUEIO</span>
          {renderPawnCluster(playersHere, 'right-1 bottom-2', 20)}
        </div>
      );
    }

    // CANTO 10: HOTEL $10 / BLOQUEIO (Inferior Esquerdo)
    if (node.index === 10) {
      const jailed = playersHere.filter((p) => p.status === 'IN_JAIL');
      const visitors = playersHere.filter((p) => p.status !== 'IN_JAIL');
      return (
        <div
          key={10}
          onClick={() => onSelectNode(10)}
          style={posStyle}
          className={`bg-light-surface-container-lowest p-1 flex flex-col justify-between cursor-pointer hover:bg-light-surface-container-low relative ${ringClass}`}
        >
          <div className="bg-utility/30 border-b border-light-on-surface px-1 py-0.5 flex items-center justify-between relative">
            <span className="font-mono text-[10px] font-bold text-light-on-surface">10</span>
            <span className="font-label text-[8px] sm:text-[9px] font-bold text-light-on-surface uppercase">
              HOTEL $10
            </span>
            {renderPawnCluster(visitors, 'right-1 -bottom-2', 18)}
          </div>
          <div className="flex-1 flex flex-col items-center justify-center text-center p-0.5 bg-light-surface-container border border-light-on-surface mt-0.5 rounded-sm relative">
            <span className="material-symbols-outlined text-[15px] text-light-on-surface" aria-hidden="true">
              lock
            </span>
            <span className="font-title text-[8px] sm:text-[9px] font-bold leading-tight text-light-on-surface uppercase">
              Bloqueio
            </span>
            <span className="font-mono text-[8px] text-light-on-surface-variant">Fiança $50</span>
            {renderPawnCluster(jailed, 'right-1 bottom-0.5', 19)}
          </div>
        </div>
      );
    }

    // CANTO 40: PONTO DE PARTIDA (Inferior Direito)
    return (
      <div
        key={40}
        onClick={() => onSelectNode(40)}
        style={posStyle}
        className={`bg-light-secondary-container p-1 flex flex-col justify-between items-center text-center cursor-pointer hover:opacity-95 relative ${ringClass}`}
      >
        <span className="w-full px-1 py-0.5 bg-light-secondary text-light-on-secondary font-mono text-[8px] font-bold rounded-sm uppercase">
          Comece Aqui
        </span>
        <span
          className="material-symbols-outlined text-[22px] text-light-on-secondary-container"
          aria-hidden="true"
        >
          language
        </span>
        <span className="font-headline text-[9px] sm:text-[10px] font-bold leading-tight text-light-on-secondary-container uppercase">
          Ponto Partida
        </span>
        <span className="font-mono text-[8px] sm:text-[9px] font-bold text-light-on-secondary-container">
          SALÁRIO ${match.mother_earth_dollars}
        </span>
        {renderPawnCluster(playersHere, 'right-1 bottom-3', 21)}
      </div>
    );
  };

  const purchase = pendingPurchase(catalog, match, actingPlayer);

  return (
    <section
      aria-label="Tabuleiro 11 por 11"
      className="relative w-full max-w-[960px] mx-auto bg-light-surface-container-lowest border-2 border-light-on-surface rounded-md p-1.5 shadow-[0_3px_0_#1C1B1A]"
    >
      <div className="board-grid gap-0.5 bg-light-on-surface p-0.5 rounded-sm">
        {catalog.nodes.map((node) => {
          const posStyle = nodeGridPosition(node.index);
          const asset = match.assets.find((a) => a.board_index === node.index);
          const owner = asset?.owner_player_id
            ? match.players.find((p) => p.id === asset.owner_player_id)
            : null;
          const playersHere = match.players.filter(
            (p) => p.position === node.index && !isOut(p)
          );
          const hasCurrentTurn =
            match.status === 'IN_PROGRESS' &&
            playersHere.some((p) => p.turn_order === currentTurnOrder);
          const isSelected = selectedNodeIndex === node.index;
          const isPending = match.pending_asset_index === node.index;

          const ringClass = hasCurrentTurn
            ? 'ring-2 ring-inset ring-light-primary z-10'
            : isPending
            ? 'ring-2 ring-inset ring-accent animate-pulse z-10'
            : isSelected
            ? 'ring-2 ring-inset ring-light-tertiary z-10'
            : '';

          if ([10, 20, 30, 40].includes(node.index)) {
            return renderCornerCell(node, playersHere, posStyle, ringClass);
          }

          const isLeftSide = node.index >= 11 && node.index <= 19;
          const isRightSide = node.index >= 31 && node.index <= 39;
          const isTrespass = node.type === 'GO_TO_JAIL';

          const baseBg = hasCurrentTurn
            ? 'bg-light-surface-variant'
            : isTrespass
            ? 'bg-light-error-container hover:opacity-95'
            : 'bg-light-surface-container-lowest hover:bg-light-surface-container-low';

          // Build compact footer badge or price|rent string
          let footerEl: React.ReactNode = null;
          if (asset?.is_publicly_owned) {
            footerEl = (
              <span className="px-1 bg-light-secondary text-light-on-secondary font-mono text-[8px] rounded-sm inline-block">
                PÚBLICO
              </span>
            );
          } else if (owner) {
            footerEl = (
              <span
                className="px-1 text-white font-mono text-[8px] rounded-sm inline-block max-w-full truncate"
                style={{ backgroundColor: asset?.is_mortgaged ? '#59413A' : owner.color }}
              >
                {asset?.is_mortgaged ? `HIP.${owner.user_name.slice(0, 5)}` : owner.user_name.split('_')[0]}
              </span>
            );
          } else if (node.type === 'LAND_LOT' || node.type === 'RAILROAD' || node.type === 'UTILITY') {
            footerEl = (
              <span className="font-mono text-[8px] sm:text-[9px] font-bold text-light-on-surface">
                {formatMoneyCents(node.purchase_price)}|{formatMoneyCents(node.base_rent_or_fee)}
              </span>
            );
          } else if (node.type === 'SPECULATION') {
            footerEl = (
              <span className="font-mono text-[8px] sm:text-[9px] font-bold text-light-on-surface">AP. $10</span>
            );
          } else if (node.type === 'ABSOLUTE_NECESSITY') {
            footerEl = (
              <span className="font-mono text-[8px] sm:text-[9px] font-bold text-warning">
                TAXA {formatMoneyCents(node.base_rent_or_fee)}
              </span>
            );
          } else if (node.type === 'TAX_OR_FEE') {
            footerEl = (
              <span className="font-mono text-[8px] sm:text-[9px] font-bold text-light-error">
                TAXA {formatMoneyCents(node.base_rent_or_fee)}
              </span>
            );
          } else if (node.type === 'ACTION_CARD') {
            footerEl = <span className="font-mono text-[8px] sm:text-[9px] font-bold text-light-on-surface">CARTA</span>;
          } else if (node.type === 'GO_TO_JAIL') {
            footerEl = (
              <span className="font-mono text-[8px] font-bold text-light-on-error-container">BLOQUEIO</span>
            );
          }

          const renderImprovementDots = (vertical = false) => {
            if (!asset || asset.improvements_count <= 0) return null;
            return (
              <div
                className={`flex ${
                  vertical ? 'flex-col' : 'flex-row'
                } items-center justify-center gap-0.5`}
                title={`${asset.improvements_count} benfeitoria(s)`}
              >
                {Array.from({ length: asset.improvements_count }).map((_, i) => (
                  <span
                    key={i}
                    className={`w-1.5 h-1.5 rounded-full ${
                      asset.improvements_count === 5 ? 'bg-amber-300 ring-1 ring-black' : 'bg-white'
                    }`}
                  />
                ))}
              </div>
            );
          };

          // LADO ESQUERDO (11..19)
          if (isLeftSide) {
            return (
              <div
                key={node.index}
                onClick={() => onSelectNode(node.index)}
                style={posStyle}
                className={`${baseBg} ${ringClass} flex cursor-pointer relative`}
              >
                <div className="flex-1 p-1 flex flex-col justify-between min-w-0">
                  <div className="flex items-center justify-between">
                    <span className="font-mono text-[9px] text-light-on-surface-variant">{node.index}</span>
                    {hasCurrentTurn && (
                      <span className="w-1.5 h-1.5 rounded-full bg-light-primary" title="Jogador da vez" />
                    )}
                  </div>
                  <span className="font-title text-[9px] sm:text-[10px] font-semibold leading-tight text-light-on-surface truncate">
                    {node.name_pt}
                  </span>
                  <div className="truncate">{footerEl}</div>
                </div>
                <div
                  className="w-2.5 border-l border-light-on-surface flex items-center justify-center shrink-0"
                  style={{ backgroundColor: node.color_hex }}
                >
                  {renderImprovementDots(true)}
                </div>
                {renderPawnCluster(playersHere, 'right-3 bottom-0.5', 21)}
              </div>
            );
          }

          // LADO DIREITO (31..39)
          if (isRightSide) {
            return (
              <div
                key={node.index}
                onClick={() => onSelectNode(node.index)}
                style={posStyle}
                className={`${baseBg} ${ringClass} flex cursor-pointer relative`}
              >
                <div
                  className="w-2.5 border-r border-light-on-surface flex items-center justify-center shrink-0"
                  style={{ backgroundColor: node.color_hex }}
                >
                  {renderImprovementDots(true)}
                </div>
                <div className="flex-1 p-1 flex flex-col justify-between text-right min-w-0">
                  <div className="flex items-center justify-between">
                    {hasCurrentTurn ? (
                      <span className="w-1.5 h-1.5 rounded-full bg-light-primary" title="Jogador da vez" />
                    ) : (
                      <span />
                    )}
                    <span className="font-mono text-[9px] text-light-on-surface-variant">{node.index}</span>
                  </div>
                  <span className="font-title text-[9px] sm:text-[10px] font-semibold leading-tight text-light-on-surface truncate">
                    {node.name_pt}
                  </span>
                  <div className="truncate">{footerEl}</div>
                </div>
                {renderPawnCluster(playersHere, 'left-3 bottom-0.5', 21)}
              </div>
            );
          }

          // LADOS SUPERIOR (21..29) & INFERIOR (1..9)
          const showIcon =
            node.icon && (node.type === 'RAILROAD' || node.type === 'ACTION_CARD' || node.type === 'SPECULATION');

          return (
            <div
              key={node.index}
              onClick={() => onSelectNode(node.index)}
              style={posStyle}
              className={`${baseBg} ${ringClass} flex flex-col justify-between cursor-pointer relative`}
            >
              <div
                className="h-2.5 border-b border-light-on-surface flex items-center justify-center shrink-0"
                style={{ backgroundColor: node.color_hex }}
              >
                {renderImprovementDots(false)}
              </div>
              <div className="p-0.5 sm:p-1 flex-1 flex flex-col justify-between items-center text-center min-h-0">
                <span
                  className={`font-mono text-[8px] sm:text-[9px] self-end leading-none ${
                    isTrespass ? 'text-light-on-error-container' : 'text-light-on-surface-variant'
                  }`}
                >
                  {node.index}
                </span>

                {showIcon && (
                  <span
                    className="material-symbols-outlined text-[13px] sm:text-[15px] leading-none"
                    style={{ color: node.color_hex }}
                    aria-hidden="true"
                  >
                    {node.icon}
                  </span>
                )}

                <span
                  className={`font-title text-[9px] sm:text-[10px] font-semibold leading-tight line-clamp-2 ${
                    isTrespass ? 'text-light-on-error-container' : 'text-light-on-surface'
                  }`}
                >
                  {node.name_pt}
                </span>

                <div className="w-full border-t border-light-outline-variant/60 pt-0.5 truncate">{footerEl}</div>
              </div>
              {renderPawnCluster(playersHere, 'left-0.5 top-3', 20)}
            </div>
          );
        })}

        {/* MIOLO CENTRAL 9x9 */}
        <CenterCore
          sectors={catalog.labor_sectors}
          match={match}
          actingPlayer={actingPlayer}
          lastDice={lastDice}
          lastCard={lastCard}
          onSelectSector={onSelectSector}
          onSendCommand={onSendCommand}
        />
      </div>
      <PropertyCards
        catalog={catalog}
        match={match}
        me={actingPlayer}
        purchase={purchase}
        viewed={viewedCard}
        onCloseViewed={onCloseCard}
        onSendCommand={onSendCommand}
      />
    </section>
  );
};
