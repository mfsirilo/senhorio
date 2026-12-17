import React, { useEffect, useRef, useState } from 'react';
import { useDraggable } from '../useDraggable';
import { propertyAdvice } from '../property';
import { AuctionState, BoardCatalog, formatDollars, formatMoneyCents, GameCommand, isOut, MatchState, Player } from '../types';
import { AuctionCountdown, useAuctionSeconds } from './AuctionCountdown';

interface AuctionDialogProps {
  catalog: BoardCatalog;
  match: MatchState;
  auction: AuctionState;
  currentUserId: string;
  onSendCommand: (cmd: GameCommand) => void;
}

/**
 * Janela do leilão para quem joga. Abre sozinha, some para quem passou e volta se alguém cobrir
 * o lance de quem a guardou. Monte com uma key por leilão.
 */
export const AuctionDialog: React.FC<AuctionDialogProps> = ({ catalog, match, auction, currentUserId, onSendCommand }) => {
  const ref = useRef<HTMLDialogElement>(null);
  const [hidden, setHidden] = useState(false);
  const left = useAuctionSeconds(auction);

  const playing = match.players.filter((p) => !isOut(p));
  const hasPassed = (p: Player) => auction.passed_player_ids?.includes(p.id);
  const leader = playing.find((p) => p.id === auction.highest_bidder_id) || null;
  // Quem passou já fez sua parte; se mudar de ideia, ainda pode dar lance pelo painel
  const mine = playing.filter((p) => p.user_id === currentUserId && !hasPassed(p));
  const deciding = mine.some((p) => p.id !== leader?.id);
  const node = catalog.nodes.find((n) => n.index === auction.board_index);

  useEffect(() => {
    if (deciding) setHidden(false);
  }, [deciding]);

  const open = mine.length > 0 && !hidden && Boolean(node);
  const handle = useDraggable(ref, 'auction', open);
  useEffect(() => {
    if (open) ref.current?.showModal();
  }, [open]);

  if (!node || mine.length === 0) return null;

  if (hidden) {
    return (
      <button
        type="button"
        onClick={() => setHidden(false)}
        className="fixed z-40 left-1/2 bottom-4 -translate-x-1/2 inline-flex items-center gap-1.5 px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-2 border-light-on-surface rounded shadow-[0_3px_0_#1C1B1A] font-label text-label-lg whitespace-nowrap"
      >
        <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
          gavel
        </span>
        Voltar ao leilão ({left}s)
      </button>
    );
  }

  const { rents } = propertyAdvice(catalog, match, node, null);

  return (
    <dialog
      ref={ref}
      aria-labelledby="auction-title"
      onClose={() => setHidden(true)}
      className="app-dialog auction-dialog w-[min(460px,calc(100vw-16px))]"
    >
      <div className="flex flex-col max-h-[calc(100dvh-16px)]">
        <header
          {...handle}
          className="flex items-center justify-between gap-2 pl-gutter-lg pr-gutter-sm py-1 bg-light-primary text-light-on-primary">
          <h2 id="auction-title" className="flex items-center gap-1.5 font-headline text-title-lg">
            <span className="material-symbols-outlined text-[24px]" aria-hidden="true">
              gavel
            </span>
            {deciding ? 'Leilão: sua decisão' : 'Leilão: o maior lance é seu'}
          </h2>
          <button
            type="button"
            aria-label="Guardar o leilão e ver o tabuleiro"
            onClick={() => ref.current?.close()}
            className="w-10 h-10 shrink-0 inline-flex items-center justify-center rounded hover:bg-black/20"
          >
            <span className="material-symbols-outlined text-[22px]" aria-hidden="true">
              close
            </span>
          </button>
        </header>

        <div className="overflow-y-auto overscroll-contain px-gutter-lg py-gutter-md flex flex-col gap-gutter-sm">
          <div
            className="flex items-start justify-between gap-2 pl-gutter-sm border-l-8"
            style={{ borderColor: node.color_hex }}
          >
            <div className="min-w-0">
              <h3 className="font-headline text-title-lg leading-tight text-light-on-surface">{node.name_pt}</h3>
              <p className="font-body text-body-sm text-light-on-surface-variant">
                {node.group_label ? `${node.group_label} • ` : ''}Preço normal {formatMoneyCents(node.purchase_price)}
              </p>
            </div>
            <p className="shrink-0 text-right">
              <span className="block font-mono text-title-lg font-bold text-light-primary">
                {leader ? formatDollars(auction.highest_bid_dollars) : 'Sem lances'}
              </span>
              {leader && (
                <span className="font-body text-body-sm text-light-on-surface-variant">lance de {leader.user_name}</span>
              )}
            </p>
          </div>
          {rents.length > 0 && (
            <p className="font-body text-body-sm text-light-on-surface-variant">
              Aluguel: {rents.map((r) => `${r.label} ${r.value}`).join(' • ')}
            </p>
          )}

          <AuctionCountdown auction={auction} deciding={deciding} />

          {mine.map((p) =>
            p.id === leader?.id ? (
              <p key={p.id} className="font-body text-body-md text-light-on-surface">
                {mine.length > 1 ? `${p.user_name}: o` : 'O'} maior lance é seu. Se ninguém cobrir, a propriedade é sua.
              </p>
            ) : (
              <BidForm
                key={p.id}
                player={p}
                showName={mine.length > 1}
                highest={auction.highest_bid_dollars}
                onSendCommand={onSendCommand}
              />
            )
          )}
        </div>
      </div>
    </dialog>
  );
};

interface BidFormProps {
  player: Player;
  showName: boolean;
  highest: number;
  onSendCommand: (cmd: GameCommand) => void;
}

const BidForm: React.FC<BidFormProps> = ({ player, showName, highest, onSendCommand }) => {
  const [amount, setAmount] = useState('');
  const bid = (dollars: number) => onSendCommand({ type: 'CMD_PLACE_BID', player_id: player.id, bid_dollars: dollars });
  const custom = Number(amount);
  const customOk = custom > highest && custom <= player.balance_dollars;

  return (
    <div className="flex flex-col gap-gutter-sm">
      <p className="font-body text-body-sm text-light-on-surface-variant">
        {showName ? `${player.user_name} tem` : 'Você tem'} {formatDollars(player.balance_dollars)}.
      </p>
      <div className="grid grid-cols-3 gap-gutter-sm">
        {[5, 10, 25].map((step) => (
          <button
            key={step}
            type="button"
            disabled={player.balance_dollars < highest + step}
            onClick={() => bid(highest + step)}
            className="py-gutter-sm bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded font-label text-label-lg disabled:opacity-40"
          >
            Lance {formatDollars(highest + step)}
          </button>
        ))}
      </div>
      <div className="flex gap-gutter-sm">
        <form
          className="flex-1 min-w-0 flex"
          onSubmit={(e) => {
            e.preventDefault();
            if (!customOk) return;
            bid(custom);
            setAmount('');
          }}
        >
          <input
            type="number"
            inputMode="numeric"
            aria-label={`Outro valor de lance para ${player.user_name}`}
            placeholder="Outro valor"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            className="flex-1 min-w-0 px-2 border-[1.5px] border-r-0 border-light-on-surface rounded-l font-mono text-mono-md"
          />
          <button
            type="submit"
            disabled={!customOk}
            className="px-gutter-md border-[1.5px] border-light-on-surface rounded-r font-label text-label-lg disabled:opacity-40"
          >
            Dar lance
          </button>
        </form>
        <button
          type="button"
          onClick={() => onSendCommand({ type: 'CMD_PASS_AUCTION', player_id: player.id })}
          className="px-gutter-lg py-gutter-sm border-[1.5px] border-light-error text-light-error rounded font-label text-label-lg"
        >
          Passar
        </button>
      </div>
    </div>
  );
};
