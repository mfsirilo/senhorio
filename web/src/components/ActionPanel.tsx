import React, { useState } from 'react';
import { AuctionCountdown } from './AuctionCountdown';
import {
  BoardCatalog,
  formatDollars,
  formatMoneyCents,
  GameCommand,
  GameEvent,
  isOut,
  LaborSectorSpec,
  MatchState,
  Player,
} from '../types';
import { AutoEndTurn } from './AutoEndTurn';
import { LeaveControls } from './LeaveControls';

interface ActionPanelProps {
  catalog: BoardCatalog;
  match: MatchState;
  events: GameEvent[];
  connected: boolean;
  lastError: string | null;
  controlPlayerId: string;
  actingPlayer: Player | null;
  currentUserId: string;
  selectedNodeIndex: number | null;
  selectedSector: LaborSectorSpec | null;
  onChangeControlPlayer: (id: string) => void;
  onFocusNode: (boardIndex: number) => void;
  onSendCommand: (cmd: GameCommand) => void;
  onStartMatch: () => void;
  onJoinPlayer: (name: string) => void;
  onLeaveRoom: () => void;
  onAddBot: () => void;
  onShowResult: () => void;
  onRemoveBot: (playerId: string) => void;
  currentUserHandle: string;
}

const PHASE_LABELS: Record<string, string> = {
  AWAITING_ROLL: 'Aguardando Dados',
  RESOLVING_MOVEMENT: 'Movimento na Rede',
  AWAITING_DECISION: 'Decisão de Aquisição',
  AUCTION_IN_PROGRESS: 'Leilão Público Aberto',
  DEBT_RESOLUTION: 'Liquidação de Dívida',
  MANAGEMENT_PHASE: 'Gestão de Ativos & Turno',
  END_OF_ROUND_HOOKS: 'Balanço do Tesouro',
  GAME_OVER: 'Partida Encerrada',
};

function describeEventPT(ev: GameEvent): { badge: string; badgeColor: string; text: string } {
  const p = ev.payload || {};
  switch (ev.type) {
    case 'EVT_DICE_ROLLED':
      if (p.skipped) {
        return {
          badge: 'TURNO_PULADO',
          badgeColor: 'text-warning',
          text: `${p.player_name}: ${p.reason}`,
        };
      }
      return {
        badge: 'DADOS_ROLADOS',
        badgeColor: 'text-light-primary',
        text: `${p.player_name} rolou [${p.die1}] + [${p.die2}] = ${p.sum}${
          p.to_position ? ` e avançou para a Casa ${p.to_position}.` : '.'
        }`,
      };
    case 'EVT_ASSET_PURCHASED':
      return {
        badge: 'ATIVO_ADQUIRIDO',
        badgeColor: 'text-light-secondary',
        text: `${p.player_name} adquiriu ${p.asset_name} por $${p.price}.`,
      };
    case 'EVT_LABOR_COMPLETED':
      return {
        badge: 'TRABALHO_CONCLUIDO',
        badgeColor: 'text-light-secondary',
        text: `${p.player_name} operou em ${p.sector_name} (líquido +$${p.net_income}).`,
      };
    case 'EVT_RENT_SPLIT_PAID':
      return {
        badge: 'ALUGUEL_RECOLHIDO',
        badgeColor: 'text-light-tertiary',
        text: `${p.tenant_name} pagou $${p.total_paid} em ${p.node_name} (Tesouro: $${p.to_public_treasury} | Dono: $${p.to_owner}).`,
      };
    case 'EVT_TREASURY_NATIONALIZATION':
      return {
        badge: 'REDE_PUBLICA_ATIVA',
        badgeColor: 'text-light-secondary',
        text: String(p.description || p.title || 'Serviço estatizado pelo Tesouro Público.'),
      };
    case 'EVT_CARD_DRAWN':
      return {
        badge: `CARTA_${p.card_id || 'SORTE'}`,
        badgeColor: 'text-accent',
        text: `${p.player_name}: “${p.card_text}”`,
      };
    case 'EVT_SENT_TO_JAIL':
      return {
        badge: 'FIREWALL_BLOQUEIO',
        badgeColor: 'text-light-error',
        text: `${p.player_name} foi enviado ao Bloqueio (Casa 10).`,
      };
    case 'EVT_SENT_TO_POORHOUSE':
      return {
        badge: 'APOIO_SOCIAL',
        badgeColor: 'text-light-secondary',
        text: `${p.player_name} foi acolhido no Apoio Social (Casa 20) sem eliminação.`,
      };
    case 'EVT_PLAYER_BANKRUPT':
      return {
        badge: 'FALENCIA_DECRETADA',
        badgeColor: 'text-light-error',
        text: `${p.player_name} faliu e foi eliminado da disputa.`,
      };
    case 'EVT_PLAYER_RESIGNED':
      return {
        badge: 'DESISTENCIA',
        badgeColor: 'text-light-error',
        text: `${p.player_name} desistiu da partida. Suas propriedades voltaram ao Banco.`,
      };
    case 'EVT_AUCTION_TIMED_OUT':
      return {
        badge: 'LEILÃO',
        badgeColor: 'text-light-on-surface-variant',
        text: `${p.player_name} não deu lance a tempo e passou.`,
      };
    case 'EVT_GAME_OVER':
      return {
        badge: 'FIM_DE_PARTIDA',
        badgeColor: 'text-light-secondary',
        text: String(p.summary || 'Partida concluída!'),
      };
    default:
      return {
        badge: ev.type.replace(/^EVT_/, ''),
        badgeColor: 'text-light-on-surface-variant',
        text: JSON.stringify(p),
      };
  }
}

export const ActionPanel: React.FC<ActionPanelProps> = ({
  catalog,
  match,
  events,
  connected,
  lastError,
  controlPlayerId,
  actingPlayer,
  currentUserId,
  selectedNodeIndex,
  selectedSector,
  onChangeControlPlayer,
  onFocusNode,
  onSendCommand,
  onStartMatch,
  onJoinPlayer,
  onLeaveRoom,
  onAddBot,
  onShowResult,
  onRemoveBot,
  currentUserHandle,
}) => {
  const [newJoinName, setNewJoinName] = useState('');
  const [customBidBidderId, setCustomBidBidderId] = useState<string>('');
  const [customBidAmount, setCustomBidAmount] = useState<string>('');
  const [auditTab, setAuditTab] = useState<'ledger' | 'chronicle'>('ledger');
  const [copiedInvite, setCopiedInvite] = useState(false);

  const currentTurnPlayer = match.players.find((p) => p.turn_order === match.current_player_order) || null;
  const myPlayers = match.players.filter((p) => p.user_id === currentUserId);
  const myActivePlayers = myPlayers.filter((p) => !isOut(p));
  const bidder = myActivePlayers.find((p) => p.id === customBidBidderId) || myActivePlayers[0];

  const isActingTurn = Boolean(actingPlayer && currentTurnPlayer && actingPlayer.id === currentTurnPlayer.id);

  const adjacentSector = actingPlayer
    ? catalog.labor_sectors.find(
        (s) => actingPlayer.position >= s.min_node && actingPlayer.position <= s.max_node
      ) || null
    : null;

  const adjSectorState = adjacentSector
    ? match.labor_sectors.find((s) => s.sector_id === adjacentSector.id)
    : null;

  const pendingNode = match.pending_asset_index
    ? catalog.nodes.find((n) => n.index === match.pending_asset_index) || null
    : null;

  const inspectedNode = selectedNodeIndex
    ? catalog.nodes.find((n) => n.index === selectedNodeIndex) || null
    : null;
  const inspectedAsset = selectedNodeIndex
    ? match.assets.find((a) => a.board_index === selectedNodeIndex) || null
    : null;

  const hasHabeasCorpus = Boolean(
    actingPlayer?.inventory?.some((i) => i.item_type === 'GET_OUT_OF_JAIL_CARD')
  );

  const resolveAccountName = (accType: string, accId: string) => {
    if (accType === 'BANK') return 'BANCO';
    if (accType === 'PUBLIC_TREASURY') return 'TESOURO';
    const pl = match.players.find((p) => p.id === accId);
    return pl ? pl.user_name.split('_')[0].toUpperCase() : 'OPERADOR';
  };

  const leaveControls = (
    <LeaveControls
      match={match}
      currentUserId={currentUserId}
      onLeaveRoom={onLeaveRoom}
      onSendCommand={onSendCommand}
    />
  );

  return (
    <aside aria-label="Central de Comando" className="flex flex-col gap-gutter-md">
      {/* Cartão 1: Status da Sala & Perspectiva */}
      <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
        <div className="flex items-center justify-between gap-2">
          <h1 className="font-headline text-title-lg text-light-on-surface truncate">{match.name}</h1>
          <span
            role="status"
            className={`inline-flex items-center gap-1.5 px-2 py-0.5 border rounded-sm shrink-0 ${
              connected
                ? 'bg-light-secondary-container text-light-on-secondary-container border-light-secondary'
                : 'bg-light-error-container text-light-on-error-container border-light-error'
            }`}
          >
            <span
              className={`w-2 h-2 rounded-full ${connected ? 'bg-light-secondary' : 'bg-light-error'}`}
              aria-hidden="true"
            />
            <span className="font-label text-label-sm">
              {connected ? 'TEMPO REAL ATIVO' : 'RECONECTANDO'}
            </span>
          </span>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 text-body-sm">
          <span className="text-light-on-surface-variant">
            Fase:{' '}
            <strong className="text-light-on-surface">
              {PHASE_LABELS[match.turn_phase] || match.turn_phase}
            </strong>
          </span>
          {currentTurnPlayer && match.status === 'IN_PROGRESS' && (
            <span className="inline-flex items-center gap-1.5 font-semibold text-light-primary">
              <span
                className="w-2.5 h-2.5 rounded-full inline-block border border-light-on-surface"
                style={{ backgroundColor: currentTurnPlayer.color }}
              />
              {currentTurnPlayer.user_name} (Casa {currentTurnPlayer.position})
            </span>
          )}
        </div>

        {match.invite_code && match.status === 'WAITING' && (
          <div className="p-gutter-sm bg-light-surface-container-low border border-light-outline rounded flex items-center justify-between gap-2">
            <div>
              <span className="block font-label text-[10px] text-light-on-surface-variant uppercase">
                Código de Convite
              </span>
              <span className="font-mono text-mono-md text-light-primary">{match.invite_code}</span>
            </div>
            <button
              type="button"
              onClick={() => {
                navigator.clipboard?.writeText(match.invite_code || '');
                setCopiedInvite(true);
                window.setTimeout(() => setCopiedInvite(false), 1800);
              }}
              className="px-2 py-1 bg-light-surface-container-lowest border border-light-on-surface rounded-sm font-label text-label-sm hover:bg-light-surface-container"
            >
              {copiedInvite ? 'Copiado!' : 'Copiar Código'}
            </button>
          </div>
        )}

        {lastError && (
          <div className="p-gutter-sm bg-light-error-container text-light-on-error-container border border-light-error rounded font-label text-label-md">
            ⚠ {lastError}
          </div>
        )}

        {match.status === 'FINISHED' && (
          <div className="p-gutter-md bg-light-secondary-container/60 text-light-on-secondary-container border-[1.5px] border-light-secondary rounded font-label text-label-lg">
            {match.winner_summary?.startsWith('Vitória') ? '🏆 ' : ''}
            {match.winner_summary || 'Partida Finalizada!'}
            <button
              type="button"
              onClick={onShowResult}
              className="mt-2 w-full px-gutter-md py-gutter-sm bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded font-label text-label-lg"
            >
              Ver o patrimônio de cada jogador
            </button>
          </div>
        )}

        {/* Controles de Sala em Espera */}
        {match.status === 'WAITING' && myPlayers.length === 0 && (
          <button
            type="button"
            onClick={() => onJoinPlayer(currentUserHandle)}
            className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] font-label text-label-md"
          >
            <span className="material-symbols-outlined text-[18px]">login</span>
            <span>Entrar nesta mesa</span>
          </button>
        )}

        {match.status === 'WAITING' && myPlayers.length > 0 && (
          <div className="flex flex-col gap-gutter-sm pt-1 border-t border-light-outline-variant">
            <div className="flex gap-1.5">
              <input
                type="text"
                placeholder="Adicionar operador local..."
                value={newJoinName}
                onChange={(e) => setNewJoinName(e.target.value)}
                className="flex-1 px-gutter-sm py-1.5 bg-light-surface-container-lowest border border-light-on-surface rounded text-body-sm"
              />
              <button
                type="button"
                onClick={() => {
                  if (newJoinName.trim()) {
                    onJoinPlayer(newJoinName.trim());
                    setNewJoinName('');
                  }
                }}
                className="px-gutter-md py-1.5 bg-light-surface-container-low border border-light-on-surface rounded font-label text-label-md hover:bg-light-surface-container"
              >
                + Entrar
              </button>
            </div>
            <button
              type="button"
              disabled={match.players.length >= (match.max_players || 6)}
              onClick={onAddBot}
              className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-md py-1.5 bg-light-surface-container-low border border-light-on-surface rounded font-label text-label-md hover:bg-light-surface-container disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                smart_toy
              </span>
              <span>+ Jogador Virtual</span>
            </button>
            <button
              type="button"
              disabled={match.players.length < 2}
              onClick={onStartMatch}
              className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] font-label text-label-md disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-[18px]">play_arrow</span>
              <span>Iniciar Partida ({match.players.length} operadores)</span>
            </button>
          </div>
        )}

        {match.status === 'IN_PROGRESS' && myActivePlayers.length === 0 && (
          <p className="pt-1 border-t border-light-outline-variant text-body-sm text-light-on-surface-variant">
            {myPlayers.some((p) => p.status === 'RESIGNED')
              ? 'Você desistiu desta partida e agora está assistindo.'
              : 'Você está assistindo a esta partida.'}
          </p>
        )}

        {match.status === 'IN_PROGRESS' && myActivePlayers.length > 1 && (
          <label className="flex flex-col gap-1 pt-1 border-t border-light-outline-variant">
            <span className="font-label text-label-sm text-light-on-surface-variant uppercase">
              Perspectiva de Controle
            </span>
            <select
              value={myActivePlayers.some((p) => p.id === controlPlayerId) ? controlPlayerId : 'AUTO'}
              onChange={(e) => onChangeControlPlayer(e.target.value)}
              className="w-full px-gutter-sm py-1.5 bg-light-surface-container-low border border-light-on-surface rounded text-body-sm font-body text-light-on-surface"
            >
              <option value="AUTO">Mesa Local (Seguir Jogador do Turno)</option>
              {myActivePlayers.map((p) => (
                <option key={p.id} value={p.id}>
                  Apenas {p.user_name} ({formatDollars(p.balance_dollars)})
                </option>
              ))}
            </select>
          </label>
        )}

        {match.status === 'WAITING' && leaveControls}
      </section>

      {/* Painel Dinâmico de Leilão Público */}
      {match.turn_phase === 'AUCTION_IN_PROGRESS' && match.active_auction && (
        <section className="bg-light-surface-variant/60 border-2 border-light-primary rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
          <div className="flex items-center justify-between">
            <h2 className="font-title text-title-md text-light-primary uppercase flex items-center gap-1">
              <span className="material-symbols-outlined text-[18px]">gavel</span>
              Leilão — Casa #{match.active_auction.board_index}
            </h2>
            <span className="font-mono text-mono-md text-light-on-surface">
              Lance: {formatDollars(match.active_auction.highest_bid_dollars)}
            </span>
          </div>
          <AuctionCountdown
            auction={match.active_auction}
            deciding={myActivePlayers.some(
              (p) =>
                p.id !== match.active_auction?.highest_bidder_id &&
                !match.active_auction?.passed_player_ids?.includes(p.id)
            )}
          />

          <div className="flex flex-col gap-1.5">
            {match.players
              .filter((p) => !isOut(p))
              .map((p) => {
                const passed = match.active_auction?.passed_player_ids?.includes(p.id);
                const isLeader = match.active_auction?.highest_bidder_id === p.id;
                const nextPlus5 = (match.active_auction?.highest_bid_dollars || 0) + 5;
                const nextPlus10 = (match.active_auction?.highest_bid_dollars || 0) + 10;

                return (
                  <div
                    key={p.id}
                    className={`p-2 rounded border flex items-center justify-between gap-2 text-body-sm ${
                      isLeader
                        ? 'bg-light-secondary-container/50 border-light-secondary'
                        : 'bg-light-surface-container-lowest border-light-on-surface'
                    }`}
                  >
                    <span className="truncate font-medium">
                      {p.user_name} ({formatDollars(p.balance_dollars)})
                      {isLeader ? ' • Líder' : passed ? ' • Passou' : ''}
                    </span>
                    {p.user_id === currentUserId && (
                    <div className="flex items-center gap-1 shrink-0">
                      <button
                        type="button"
                        disabled={p.balance_dollars < nextPlus5}
                        onClick={() =>
                          onSendCommand({
                            type: 'CMD_PLACE_BID',
                            player_id: p.id,
                            bid_dollars: nextPlus5,
                          })
                        }
                        className="px-1.5 py-0.5 bg-light-surface-container-low border border-light-on-surface rounded-sm font-mono text-mono-sm hover:bg-light-surface-container disabled:opacity-40"
                      >
                        ${nextPlus5}
                      </button>
                      <button
                        type="button"
                        disabled={p.balance_dollars < nextPlus10}
                        onClick={() =>
                          onSendCommand({
                            type: 'CMD_PLACE_BID',
                            player_id: p.id,
                            bid_dollars: nextPlus10,
                          })
                        }
                        className="px-1.5 py-0.5 bg-light-surface-container-low border border-light-on-surface rounded-sm font-mono text-mono-sm hover:bg-light-surface-container disabled:opacity-40"
                      >
                        ${nextPlus10}
                      </button>
                      {!isLeader && !passed && (
                        <button
                          type="button"
                          onClick={() => onSendCommand({ type: 'CMD_PASS_AUCTION', player_id: p.id })}
                          className="px-1.5 py-0.5 bg-light-primary text-light-on-primary rounded-sm font-label text-label-sm"
                        >
                          Passar
                        </button>
                      )}
                    </div>
                    )}
                  </div>
                );
              })}

            {bidder && (
            <div className="flex gap-1 pt-1">
              <select
                value={bidder.id}
                onChange={(e) => setCustomBidBidderId(e.target.value)}
                className="flex-1 px-2 py-1 bg-light-surface-container-lowest border border-light-on-surface rounded text-body-sm"
              >
                {myActivePlayers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.user_name}
                  </option>
                ))}
              </select>
              <input
                type="number"
                placeholder="Valor $"
                value={customBidAmount}
                onChange={(e) => setCustomBidAmount(e.target.value)}
                className="w-20 px-2 py-1 bg-light-surface-container-lowest border border-light-on-surface rounded font-mono text-mono-sm"
              />
              <button
                type="button"
                onClick={() => {
                  const pid = bidder.id;
                  const amt = Number(customBidAmount);
                  if (pid && amt > 0) {
                    onSendCommand({ type: 'CMD_PLACE_BID', player_id: pid, bid_dollars: amt });
                    setCustomBidAmount('');
                  }
                }}
                className="px-2.5 py-1 bg-light-secondary text-light-on-secondary border border-light-on-surface rounded font-label text-label-sm"
              >
                Lance
              </button>
            </div>
            )}
          </div>
        </section>
      )}

      {/* Cartão 2: Console Contextual de Ações do Turno */}
      {match.status === 'IN_PROGRESS' && actingPlayer && match.turn_phase !== 'AUCTION_IN_PROGRESS' && (
        <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
          <header className="flex items-center justify-between">
            <h2 className="font-title text-title-md text-light-on-surface">
              Ações do Turno ({actingPlayer.user_name})
            </h2>
            <span
              className={`font-mono text-mono-sm ${
                isActingTurn ? 'text-light-secondary' : 'text-light-on-surface-variant'
              }`}
            >
              {isActingTurn ? 'SUA_VEZ' : 'AGUARDANDO'}
            </span>
          </header>

          <div className="grid grid-cols-1 gap-gutter-sm">
            {/* Lançar Dados */}
            {match.turn_phase === 'AWAITING_ROLL' && (
              <button
                type="button"
                disabled={!isActingTurn}
                onClick={() => onSendCommand({ type: 'CMD_ROLL_DICE', player_id: actingPlayer.id })}
                className="w-full inline-flex items-center justify-center gap-gutter-sm px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:bg-light-primary-container font-label text-label-lg disabled:opacity-45"
              >
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                  casino
                </span>
                <span>Lançar Dados</span>
              </button>
            )}

            {/* Fiança e Habeas Corpus no Bloqueio */}
            {match.turn_phase === 'AWAITING_ROLL' && actingPlayer.status === 'IN_JAIL' && (
              <div className="grid grid-cols-2 gap-gutter-sm">
                <button
                  type="button"
                  disabled={!isActingTurn || actingPlayer.balance_dollars < 50}
                  onClick={() => onSendCommand({ type: 'CMD_PAY_BAIL', player_id: actingPlayer.id })}
                  className="inline-flex items-center justify-center gap-1 px-gutter-sm py-gutter-sm bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md disabled:opacity-45"
                >
                  <span className="material-symbols-outlined text-[16px]">lock_open</span>
                  <span>Fiança ($50)</span>
                </button>
                <button
                  type="button"
                  disabled={!isActingTurn || !hasHabeasCorpus}
                  onClick={() => onSendCommand({ type: 'CMD_USE_JAIL_CARD', player_id: actingPlayer.id })}
                  className="inline-flex items-center justify-center gap-1 px-gutter-sm py-gutter-sm bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded hover:opacity-90 font-label text-label-md disabled:opacity-45"
                >
                  <span className="material-symbols-outlined text-[16px]">verified_user</span>
                  <span>Habeas Corpus</span>
                </button>
              </div>
            )}

            {/* Comprar Imóvel Pendente */}
            {match.turn_phase === 'AWAITING_DECISION' && pendingNode && (
              <button
                type="button"
                disabled={!isActingTurn || actingPlayer.balance < pendingNode.purchase_price}
                onClick={() => onSendCommand({ type: 'CMD_BUY_ASSET', player_id: actingPlayer.id })}
                className="w-full inline-flex items-center justify-center gap-gutter-sm px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:bg-light-primary-container font-label text-label-md disabled:opacity-45"
              >
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                  domain_add
                </span>
                <span>
                  Comprar {pendingNode.name_pt} ({formatMoneyCents(pendingNode.purchase_price)})
                </span>
              </button>
            )}

            {/* Leilão + Trabalhar em Setor Adjacente */}
            {((match.turn_phase === 'AWAITING_DECISION' && pendingNode) ||
              (adjacentSector && actingPlayer.status === 'ACTIVE')) && (
              <div className="grid grid-cols-2 gap-gutter-sm">
                {match.turn_phase === 'AWAITING_DECISION' && pendingNode && (
                  <button
                    type="button"
                    disabled={!isActingTurn}
                    onClick={() => onSendCommand({ type: 'CMD_DECLINE_ASSET', player_id: actingPlayer.id })}
                    className="inline-flex items-center justify-center gap-1 px-gutter-sm py-gutter-sm bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md disabled:opacity-45"
                  >
                    <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                      gavel
                    </span>
                    <span>Abrir Leilão</span>
                  </button>
                )}

                {adjacentSector && actingPlayer.status === 'ACTIVE' && (
                  <button
                    type="button"
                    disabled={!isActingTurn || match.worked_this_turn}
                    onClick={() =>
                      onSendCommand({
                        type: 'CMD_WORK_SECTOR',
                        player_id: actingPlayer.id,
                        sector_id: adjacentSector.id,
                      })
                    }
                    className={`inline-flex items-center justify-center gap-1 px-gutter-sm py-gutter-sm bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded hover:opacity-90 font-label text-label-md disabled:opacity-45 ${
                      !(match.turn_phase === 'AWAITING_DECISION' && pendingNode) ? 'col-span-2' : ''
                    }`}
                  >
                    <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                      work
                    </span>
                    <span>
                      Trabalhar (+{formatMoneyCents(adjacentSector.wages)})
                    </span>
                  </button>
                )}
              </div>
            )}

            {/* Comprar Concessão de Setor Digital */}
            {adjacentSector &&
              adjacentSector.purchasable &&
              !adjSectorState?.owner_player_id &&
              !adjSectorState?.is_nationalized &&
              !match.treasury.sectors_nationalized &&
              (match.turn_phase === 'AWAITING_DECISION' || match.turn_phase === 'MANAGEMENT_PHASE') && (
                <button
                  type="button"
                  disabled={!isActingTurn || actingPlayer.balance < adjacentSector.purchase_price}
                  onClick={() =>
                    onSendCommand({
                      type: 'CMD_BUY_SECTOR',
                      player_id: actingPlayer.id,
                      sector_id: adjacentSector.id,
                    })
                  }
                  className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-sm py-1.5 bg-light-surface-container-lowest text-light-on-surface border border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md disabled:opacity-45"
                >
                  <span className="material-symbols-outlined text-[16px]">hub</span>
                  <span>
                    Adquirir Concessão {adjacentSector.name_pt} ({formatMoneyCents(adjacentSector.purchase_price)})
                  </span>
                </button>
              )}

            {/* Bolsa Cripto (Casa 8) */}
            {actingPlayer.position === 8 &&
              (match.turn_phase === 'AWAITING_DECISION' || match.turn_phase === 'MANAGEMENT_PHASE') && (
                <button
                  type="button"
                  disabled={!isActingTurn || match.speculated_this_turn || actingPlayer.balance_dollars < 10}
                  onClick={() => onSendCommand({ type: 'CMD_SPECULATE_BET', player_id: actingPlayer.id })}
                  className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-sm py-1.5 bg-accent/20 text-light-on-surface border-[1.5px] border-accent rounded hover:bg-accent/30 font-label text-label-md disabled:opacity-45"
                >
                  <span className="material-symbols-outlined text-[16px]">candlestick_chart</span>
                  <span>Operar $10 na Bolsa Cripto (7 ou 11 dobra)</span>
                </button>
              )}

            {/* Resolução de Dívida */}
            {match.turn_phase === 'DEBT_RESOLUTION' && (
              <button
                type="button"
                disabled={!isActingTurn}
                onClick={() => onSendCommand({ type: 'CMD_RESOLVE_INSOLVENCY', player_id: actingPlayer.id })}
                className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-md py-gutter-sm bg-light-error text-light-on-error border-[1.5px] border-light-on-surface rounded font-label text-label-md disabled:opacity-45"
              >
                <span className="material-symbols-outlined text-[18px]">volunteer_activism</span>
                <span>
                  {match.game_mode === 'ANTI_MONOPOLIST'
                    ? 'Solicitar Apoio Social (Casa 20)'
                    : 'Declarar Falência Irreversível'}
                </span>
              </button>
            )}

            {/* Encerrar Turno */}
            {match.turn_idle && isActingTurn && (
              <AutoEndTurn
                key={`${match.current_turn}-${match.current_player_order}-${match.version}`}
                playsAgain={match.rolled_doubles_extra}
                onEnd={() => onSendCommand({ type: 'CMD_END_TURN', player_id: actingPlayer.id })}
              />
            )}
            {(match.turn_phase === 'MANAGEMENT_PHASE' ||
              (match.turn_phase === 'AWAITING_DECISION' && !pendingNode)) && (
              <button
                type="button"
                disabled={!isActingTurn}
                onClick={() => onSendCommand({ type: 'CMD_END_TURN', player_id: actingPlayer.id })}
                className="w-full inline-flex items-center justify-center gap-1 px-gutter-md py-1.5 bg-light-surface-container-low text-light-on-surface border border-light-outline rounded hover:bg-light-surface-container font-label text-label-md disabled:opacity-45"
              >
                <span>
                  {match.rolled_doubles_extra ? 'Jogar Novamente (Dados Duplos!)' : 'Encerrar Turno'}
                </span>
                <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                  arrow_forward
                </span>
              </button>
            )}
          </div>
        </section>
      )}

      {/* Cartão 3: Participantes & Patrimônio */}
      <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
        <header className="flex items-center justify-between gap-2">
          <h2 className="font-title text-title-md text-light-on-surface">Participantes</h2>
          {match.game_mode === 'ANTI_MONOPOLIST' && (
            <span className="font-label text-label-sm text-light-secondary">Meta Coletiva: $1.000/cada</span>
          )}
        </header>

        <div className="flex flex-col gap-gutter-xs">
          {match.players.map((p) => {
            const isCurr = p.turn_order === match.current_player_order && match.status === 'IN_PROGRESS';
            const currNodeName = catalog.nodes.find((n) => n.index === p.position)?.name_pt || `Casa ${p.position}`;
            const statusText =
              p.status === 'IN_JAIL'
                ? `Bloqueio (${p.jail_turns}/3)`
                : p.status === 'IN_POORHOUSE'
                ? 'Apoio Social'
                : p.status === 'BANKRUPT'
                ? 'Falido'
                : p.status === 'RESIGNED'
                ? 'Desistiu'
                : p.inventory?.length > 0
                ? 'Habeas Corpus'
                : p.is_bot
                ? 'Virtual'
                : 'Ativo';

            return (
              <div key={p.id} className="flex items-stretch gap-1">
              <button
                type="button"
                onClick={() => onFocusNode(p.position)}
                className={`flex-1 min-w-0 text-left p-gutter-sm rounded flex items-center justify-between gap-2 transition-colors ${
                  isCurr
                    ? 'bg-light-surface-variant/50 border-[1.5px] border-light-primary'
                    : 'bg-light-surface-container-low border border-light-outline-variant hover:border-light-on-surface'
                }`}
              >
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    className="w-3 h-3 rounded-full shrink-0 border border-light-on-surface"
                    style={{ backgroundColor: p.color }}
                  />
                  <div className="min-w-0">
                    <p className="font-title text-body-md font-semibold text-light-on-surface truncate">
                      {p.user_name}{' '}
                      <span className="font-mono text-mono-sm text-light-primary">
                        [{String(p.position).padStart(2, '0')}]
                      </span>
                    </p>
                    <p className="font-body text-body-sm text-light-on-surface-variant truncate">
                      {currNodeName} • {statusText}
                    </p>
                  </div>
                </div>
                <div className="text-right font-mono tabular-nums shrink-0">
                  <p className="text-body-md font-bold text-light-on-surface">
                    {formatDollars(p.balance_dollars)}
                  </p>
                  <p className="text-mono-sm text-light-on-surface-variant">
                    Patr. {formatDollars(p.net_worth_dollars)}
                  </p>
                </div>
              </button>
              {p.is_bot && match.status === 'WAITING' && myPlayers.length > 0 && (
                <button
                  type="button"
                  aria-label={`Remover ${p.user_name}`}
                  onClick={() => onRemoveBot(p.id)}
                  className="px-2 border border-light-outline-variant rounded hover:border-light-on-surface"
                >
                  <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                    close
                  </span>
                </button>
              )}
              </div>
            );
          })}
        </div>
        {match.status === 'IN_PROGRESS' && leaveControls}
      </section>

      {/* Cartão 4: Inspetor de Propriedade / Setor */}
      {(inspectedNode || selectedSector) && (
        <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
          {inspectedNode ? (
            <>
              <header className="flex items-center justify-between gap-2 border-b border-light-outline-variant pb-1.5">
                <div className="min-w-0">
                  <h2 className="font-title text-title-md text-light-on-surface truncate">
                    {String(inspectedNode.index).padStart(2, '0')} — {inspectedNode.name_pt}
                  </h2>
                  <p className="font-body text-body-sm text-light-on-surface-variant italic truncate">
                    {inspectedNode.group_label || inspectedNode.subtitle || 'Nó do Tabuleiro'} • Orig.{' '}
                    {inspectedNode.original_name}
                  </p>
                </div>
                <span className="font-mono text-mono-md text-light-primary shrink-0">
                  {inspectedNode.purchasable
                    ? formatMoneyCents(inspectedNode.purchase_price)
                    : inspectedNode.index === 40
                    ? `Salário $${match.mother_earth_dollars}`
                    : 'Público'}
                </span>
              </header>

              {inspectedNode.purchasable && (
                <>
                  <div className="grid grid-cols-3 gap-gutter-xs text-center font-mono text-mono-sm bg-light-surface-container-low p-2 rounded border border-light-outline-variant">
                    <div>
                      <span className="block text-[10px] text-light-on-surface-variant">
                        {inspectedNode.type === 'LAND_LOT' ? 'Aluguel Solo' : 'Tarifa Base'}
                      </span>
                      <strong className="text-light-secondary">
                        {formatMoneyCents(inspectedNode.base_rent_or_fee)}
                        {inspectedNode.type === 'LAND_LOT'
                          ? match.game_mode === 'ANTI_MONOPOLIST'
                            ? ' (Tesouro)'
                            : ' (Dono)'
                          : ''}
                      </strong>
                    </div>
                    <div>
                      <span className="block text-[10px] text-light-on-surface-variant">Benfeitoria</span>
                      <strong className="text-light-on-surface">
                        {inspectedNode.improvement_cost > 0
                          ? `${formatMoneyCents(inspectedNode.improvement_cost)} / nív`
                          : '—'}
                      </strong>
                    </div>
                    <div>
                      <span className="block text-[10px] text-light-on-surface-variant">Hipoteca 50%</span>
                      <strong className="text-light-on-surface">
                        {formatMoneyCents(inspectedNode.purchase_price / 2)}
                      </strong>
                    </div>
                  </div>

                  {inspectedNode.type === 'LAND_LOT' && (
                    <div className="flex items-center justify-between text-mono-sm font-mono text-light-on-surface-variant px-1">
                      <span>Nív. 1–5:</span>
                      <span className="text-light-on-surface font-bold">
                        {[1, 2, 3, 4, 5]
                          .map((lvl) =>
                            formatMoneyCents(
                              inspectedNode.improvement_base_unit *
                                catalog.parameters.improvement_multipliers[lvl]
                            )
                          )
                          .join(' / ')}
                      </span>
                    </div>
                  )}

                  {/* Botões de Gestão quando o jogador controlado é o dono */}
                  {actingPlayer &&
                    inspectedAsset &&
                    inspectedAsset.owner_player_id === actingPlayer.id &&
                    !inspectedAsset.is_publicly_owned && (
                      <div className="grid grid-cols-2 gap-gutter-xs pt-1">
                        {inspectedNode.type === 'LAND_LOT' && !inspectedAsset.is_mortgaged && (
                          <>
                            <button
                              type="button"
                              disabled={!isActingTurn || inspectedAsset.improvements_count >= 5}
                              onClick={() =>
                                onSendCommand({
                                  type: 'CMD_BUILD_IMPROVEMENT',
                                  player_id: actingPlayer.id,
                                  board_index: inspectedNode.index,
                                })
                              }
                              className="px-2 py-1 bg-light-secondary text-light-on-secondary border border-light-on-surface rounded font-label text-label-sm disabled:opacity-40"
                            >
                              + Construir ({formatMoneyCents(inspectedNode.improvement_cost)})
                            </button>
                            <button
                              type="button"
                              disabled={!isActingTurn || inspectedAsset.improvements_count <= 0}
                              onClick={() =>
                                onSendCommand({
                                  type: 'CMD_SELL_IMPROVEMENT',
                                  player_id: actingPlayer.id,
                                  board_index: inspectedNode.index,
                                })
                              }
                              className="px-2 py-1 bg-light-surface-container-low border border-light-on-surface rounded font-label text-label-sm disabled:opacity-40"
                            >
                              Vender (+{formatMoneyCents(inspectedNode.improvement_cost / 2)})
                            </button>
                          </>
                        )}
                        {!inspectedAsset.is_mortgaged ? (
                          <button
                            type="button"
                            disabled={!isActingTurn || inspectedAsset.improvements_count > 0}
                            onClick={() =>
                              onSendCommand({
                                type: 'CMD_MORTGAGE_ASSET',
                                player_id: actingPlayer.id,
                                board_index: inspectedNode.index,
                              })
                            }
                            className="col-span-2 px-2 py-1 bg-light-surface-container-low border border-light-on-surface rounded font-label text-label-sm disabled:opacity-40"
                          >
                            Hipotecar (+{formatMoneyCents(inspectedNode.purchase_price / 2)})
                          </button>
                        ) : (
                          <button
                            type="button"
                            disabled={!isActingTurn}
                            onClick={() =>
                              onSendCommand({
                                type: 'CMD_UNMORTGAGE_ASSET',
                                player_id: actingPlayer.id,
                                board_index: inspectedNode.index,
                              })
                            }
                            className="col-span-2 px-2 py-1 bg-light-primary text-light-on-primary border border-light-on-surface rounded font-label text-label-sm disabled:opacity-40"
                          >
                            Resgatar Hipoteca (+10% juros)
                          </button>
                        )}
                      </div>
                    )}
                </>
              )}
            </>
          ) : (
            selectedSector && (
              <>
                <header className="flex items-center justify-between gap-2 border-b border-light-outline-variant pb-1.5">
                  <div>
                    <h2 className="font-title text-title-md text-light-on-surface">
                      Setor — {selectedSector.name_pt}
                    </h2>
                    <p className="font-body text-body-sm text-light-on-surface-variant italic">
                      Casas {selectedSector.min_node}–{selectedSector.max_node} • Orig.{' '}
                      {selectedSector.original_name}
                    </p>
                  </div>
                  <span className="font-mono text-mono-md text-light-primary">
                    {selectedSector.purchasable
                      ? formatMoneyCents(selectedSector.purchase_price)
                      : 'Livre'}
                  </span>
                </header>
                <div className="grid grid-cols-2 gap-gutter-xs text-center font-mono text-mono-sm bg-light-surface-container-low p-2 rounded border border-light-outline-variant">
                  <div>
                    <span className="block text-[10px] text-light-on-surface-variant">Salário Bruto</span>
                    <strong className="text-light-secondary">{formatMoneyCents(selectedSector.wages)}</strong>
                  </div>
                  <div>
                    <span className="block text-[10px] text-light-on-surface-variant">Aluguel da Rede</span>
                    <strong className="text-light-on-surface">
                      {formatMoneyCents(selectedSector.land_rent)}
                    </strong>
                  </div>
                </div>
              </>
            )
          )}
        </section>
      )}

      {/* Cartão 5: Livro-Razão & Crônica (Tabs) */}
      <div className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md overflow-hidden shadow-[0_2px_0_#1C1B1A]">
        <div
          role="tablist"
          aria-label="Auditoria da Partida"
          className="grid grid-cols-2 border-b-[1.5px] border-light-on-surface bg-light-surface-container-low"
        >
          <button
            role="tab"
            type="button"
            aria-selected={auditTab === 'ledger'}
            onClick={() => setAuditTab('ledger')}
            className={`flex items-center justify-center gap-gutter-xs py-gutter-sm px-gutter-md border-r-[1.5px] border-light-on-surface font-label transition-colors ${
              auditTab === 'ledger'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
              account_balance_wallet
            </span>
            <span className="font-label text-label-md">
              Livro-Razão ({match.recent_transactions?.length || 0})
            </span>
          </button>

          <button
            role="tab"
            type="button"
            aria-selected={auditTab === 'chronicle'}
            onClick={() => setAuditTab('chronicle')}
            className={`flex items-center justify-center gap-gutter-xs py-gutter-sm px-gutter-md font-label transition-colors ${
              auditTab === 'chronicle'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
              history
            </span>
            <span className="font-label text-label-md">Crônica ({events.length})</span>
          </button>
        </div>

        {auditTab === 'ledger' ? (
          <div role="tabpanel" className="p-gutter-md flex flex-col gap-gutter-sm max-h-48 overflow-y-auto">
            {(match.recent_transactions || []).length === 0 ? (
              <p className="font-body text-body-sm text-light-on-surface-variant italic">
                Nenhuma movimentação registrada ainda.
              </p>
            ) : (
              [...(match.recent_transactions || [])].reverse().map((tx) => (
                <div key={tx.id} className="border-b border-light-outline-variant pb-2 last:border-b-0 last:pb-0">
                  <div className="flex items-center justify-between text-mono-sm font-mono text-light-on-surface">
                    <span>
                      [T{String(tx.turn_number).padStart(2, '0')}]{' '}
                      {resolveAccountName(tx.source_type, tx.source_id)} ➔{' '}
                      {resolveAccountName(tx.dest_type, tx.dest_id)}
                    </span>
                    <span className="text-light-secondary font-bold">
                      +{formatDollars(tx.amount_dollars)}
                    </span>
                  </div>
                  <p className="font-body text-body-sm text-light-on-surface-variant">{tx.description}</p>
                </div>
              ))
            )}
          </div>
        ) : (
          <div role="tabpanel" className="p-gutter-md flex flex-col gap-gutter-sm max-h-48 overflow-y-auto">
            {events.length === 0 ? (
              <p className="font-body text-body-sm text-light-on-surface-variant italic">
                Nenhum evento emitido ainda.
              </p>
            ) : (
              [...events].reverse().map((ev, idx) => {
                const info = describeEventPT(ev);
                return (
                  <div
                    key={ev.sequence_id || idx}
                    className="border-b border-light-outline-variant pb-2 last:border-b-0 last:pb-0"
                  >
                    <span className={`font-mono text-mono-sm font-bold ${info.badgeColor}`}>
                      {info.badge}
                    </span>
                    <p className="font-body text-body-sm text-light-on-surface-variant">{info.text}</p>
                  </div>
                );
              })
            )}
          </div>
        )}
      </div>
    </aside>
  );
};
