import React, { useEffect, useRef } from 'react';
import { useDraggable } from '../useDraggable';
import { WorthItem, worthBreakdown } from '../netWorth';
import { BoardCatalog, formatMoneyCents, isOut, MatchState, Player } from '../types';

interface ResultDialogProps {
  catalog: BoardCatalog;
  match: MatchState;
  currentUserId: string;
  onClose: () => void;
  onLeave: () => void;
}

/** Resultado da partida: um card por jogador, explicando de onde vem o patrimônio de cada um. */
export const ResultDialog: React.FC<ResultDialogProps> = ({ catalog, match, currentUserId, onClose, onLeave }) => {
  const ref = useRef<HTMLDialogElement>(null);
  const handle = useDraggable(ref, 'result');
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  // Quem terminou a partida vem antes de quem faliu ou desistiu
  const ranking = [...match.players].sort(
    (a, b) => Number(isOut(a)) - Number(isOut(b)) || b.net_worth - a.net_worth || a.turn_order - b.turn_order
  );

  return (
    <dialog
      ref={ref}
      aria-labelledby="result-title"
      onClose={onClose}
      className="app-dialog auction-dialog w-[min(920px,calc(100vw-16px))]"
    >
      <div className="flex flex-col max-h-[calc(100dvh-16px)]">
        <header
          {...handle}
          className="flex items-center justify-between gap-2 pl-gutter-lg pr-gutter-sm py-1 bg-light-secondary text-light-on-secondary">
          <h2 id="result-title" className="flex items-center gap-1.5 font-headline text-title-lg">
            <span className="material-symbols-outlined text-[24px]" aria-hidden="true">
              flag
            </span>
            Fim da partida
          </h2>
          <button
            type="button"
            aria-label="Fechar o resultado"
            onClick={() => ref.current?.close()}
            className="w-10 h-10 shrink-0 inline-flex items-center justify-center rounded hover:bg-black/20"
          >
            <span className="material-symbols-outlined text-[22px]" aria-hidden="true">
              close
            </span>
          </button>
        </header>

        <div className="overflow-y-auto overscroll-contain p-gutter-lg flex flex-col gap-gutter-md">
          <div>
            <p className="font-title text-title-md text-light-on-surface">{match.winner_summary || 'Partida encerrada.'}</p>
            <p className="font-body text-body-sm text-light-on-surface-variant">
              Patrimônio é o dinheiro em caixa mais o valor do que o jogador possui.
            </p>
          </div>
          <div className="grid gap-gutter-md grid-cols-[repeat(auto-fit,minmax(min(100%,270px),1fr))] items-start">
            {ranking.map((p, i) => (
              <PlayerResult
                key={p.id}
                catalog={catalog}
                match={match}
                player={p}
                place={isOut(p) ? null : i + 1}
                isMe={p.user_id === currentUserId}
              />
            ))}
          </div>
        </div>

        <footer className="flex justify-end gap-gutter-sm px-gutter-lg py-gutter-sm border-t border-light-outline-variant">
          <button
            type="button"
            onClick={() => ref.current?.close()}
            className="px-gutter-md py-gutter-sm border-[1.5px] border-light-on-surface rounded font-label text-label-lg"
          >
            Ver o tabuleiro
          </button>
          <button
            type="button"
            onClick={onLeave}
            className="px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded font-label text-label-lg"
          >
            Voltar ao Salão
          </button>
        </footer>
      </div>
    </dialog>
  );
};

interface PlayerResultProps {
  catalog: BoardCatalog;
  match: MatchState;
  player: Player;
  place: number | null;
  isMe: boolean;
}

const PlayerResult: React.FC<PlayerResultProps> = ({ catalog, match, player, place, isMe }) => {
  const { cash, properties, improvements, sectors } = worthBreakdown(catalog, match, player);
  const status =
    player.status === 'RESIGNED'
      ? 'Desistiu: entregou o dinheiro e as propriedades.'
      : player.status === 'BANKRUPT'
      ? 'Faliu: perdeu o dinheiro e as propriedades.'
      : '';

  return (
    <section
      aria-label={`Patrimônio de ${player.user_name}`}
      className="border-[1.5px] border-light-on-surface rounded-md overflow-hidden shadow-[0_2px_0_#1C1B1A]"
    >
      <header
        className="flex items-center justify-between gap-2 px-gutter-md py-gutter-sm bg-light-surface-container border-b border-light-on-surface border-t-8"
        style={{ borderTopColor: player.color }}
      >
        <h3 className="min-w-0 break-words font-title text-title-md text-light-on-surface">
          {place && `${place}º `}
          {player.user_name}
          {isMe && ' (você)'}
        </h3>
        <p className="shrink-0 text-right">
          <span className="block font-body text-body-sm text-light-on-surface-variant">Patrimônio</span>
          <span className="font-mono text-title-lg font-bold text-light-primary">{formatMoneyCents(player.net_worth)}</span>
        </p>
      </header>
      <div className="p-gutter-md flex flex-col gap-gutter-sm">
        {status ? (
          <p className="font-body text-body-sm text-light-on-surface">{status}</p>
        ) : (
          <>
            <Part title="Dinheiro em caixa" total={cash} />
            <Part title="Propriedades" items={properties} />
            <Part title="Benfeitorias" items={improvements} />
            <Part title="Setores" items={sectors} />
          </>
        )}
      </div>
    </section>
  );
};

/** Uma parcela do patrimônio, com os itens que a compõem. Parcela vazia não aparece. */
const Part: React.FC<{ title: string; total?: number; items?: WorthItem[] }> = ({ title, total, items }) => {
  if (items && items.length === 0) return null;
  return (
    <div>
      <p className="flex justify-between gap-2 font-label text-label-lg text-light-on-surface">
        <span>
          {title}
          {items && ` (${items.length})`}
        </span>
        <span className="font-mono">{formatMoneyCents(total ?? items!.reduce((sum, i) => sum + i.value, 0))}</span>
      </p>
      {items && (
        <ul className="mt-0.5 flex flex-col gap-0.5">
          {items.map((i) => (
            <li key={i.name} className="flex items-baseline justify-between gap-2 font-body text-body-sm text-light-on-surface-variant">
              <span className="min-w-0">
                <span
                  className="inline-block w-2.5 h-2.5 mr-1.5 border border-light-on-surface"
                  style={{ backgroundColor: i.color }}
                  aria-hidden="true"
                />
                {i.name}
                {i.detail && ` (${i.detail})`}
              </span>
              <span className="shrink-0 font-mono">{formatMoneyCents(i.value)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
};
