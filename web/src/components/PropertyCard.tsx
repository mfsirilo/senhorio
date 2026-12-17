import React, { useEffect, useRef, useState } from 'react';
import { useDraggable, wasDragged } from '../useDraggable';
import { currentRent, propertyAdvice } from '../property';
import { BoardCatalog, BoardNodeSpec, formatMoneyCents, GameCommand, isOut, MatchState, Player } from '../types';

/** Casa que o jogador desta tela precisa decidir se compra, se houver. */
export function pendingPurchase(catalog: BoardCatalog, match: MatchState, me: Player | null): BoardNodeSpec | null {
  if (!me || match.status !== 'IN_PROGRESS' || match.turn_phase !== 'AWAITING_DECISION') return null;
  if (me.turn_order !== match.current_player_order) return null;
  return catalog.nodes.find((n) => n.index === match.pending_asset_index) || null;
}

/** Casa clicada no tabuleiro. `click` muda a cada clique, para reabrir uma carta guardada. */
export interface ViewedCard {
  index: number;
  click: number;
}

interface PropertyCardsProps {
  catalog: BoardCatalog;
  match: MatchState;
  me: Player | null;
  /** Compra que espera a decisão de quem está nesta tela. */
  purchase: BoardNodeSpec | null;
  viewed: ViewedCard | null;
  onCloseViewed: () => void;
  onSendCommand: (cmd: GameCommand) => void;
  /** Largura que a carta ocupa à direita do tabuleiro; 0 quando guardada. */
  onCover?: (px: number) => void;
}

/** Carta sobre o tabuleiro: a da casa clicada, em qualquer turno, ou a da compra a decidir. */
export const PropertyCards: React.FC<PropertyCardsProps> = ({ purchase, viewed, onCloseViewed, ...rest }) => {
  const { match, me } = rest;
  // Uma decisão nova passa à frente da carta que estava sendo consultada
  const decision = purchase ? `${match.current_turn}-${purchase.index}-${match.current_player_order}` : '';
  const lastDecision = useRef(decision);
  useEffect(() => {
    if (decision && decision !== lastDecision.current) onCloseViewed();
    lastDecision.current = decision;
  }, [decision]);

  const node = viewed && rest.catalog.nodes.find((n) => n.index === viewed.index && n.purchase_price > 0);
  if (node && node.index !== purchase?.index) {
    return <PropertyCard key={`ver-${node.index}`} {...rest} node={node} buying={false} onClose={onCloseViewed} />;
  }
  if (!purchase || !me) return null;
  return <PropertyCard key={`${decision}-${viewed?.click ?? 0}`} {...rest} node={purchase} buying />;
};

interface PropertyCardProps {
  catalog: BoardCatalog;
  match: MatchState;
  node: BoardNodeSpec;
  me: Player | null;
  /** O jogador está decidindo a compra; senão, a carta é só para consulta. */
  buying: boolean;
  onClose?: () => void;
  onSendCommand: (cmd: GameCommand) => void;
  onCover?: (px: number) => void;
}

/** Faixa da direita do tabuleiro coberta pela carta; 0 se ela foi levada para outro canto. */
function coveredRight(card: HTMLElement): number {
  const board = card.parentElement!.getBoundingClientRect();
  const { left, right } = card.getBoundingClientRect();
  const onRight = left > board.left + board.width * 0.3 && left < board.right && right > board.right - 40;
  return onRight ? board.right - left + 8 : 0;
}

const PropertyCard: React.FC<PropertyCardProps> = ({ catalog, match, node, me, buying, onClose, onSendCommand, onCover }) => {
  const [hidden, setHidden] = useState(false);
  const cardRef = useRef<HTMLElement>(null);
  useEffect(() => {
    // No 2D o tabuleiro pode ser maior que a tela, e a carta abre no meio dele
    if (!onCover && !hidden && !wasDragged('property')) cardRef.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    onCover?.(hidden || !cardRef.current ? 0 : coveredRight(cardRef.current));
    return () => onCover?.(0);
  }, [hidden]);

  const { rents, rentNote, pros, cons } = propertyAdvice(catalog, match, node, me);
  const handle = useDraggable(cardRef, 'property', !hidden, (el) => onCover?.(coveredRight(el)));

  const asset = match.assets.find((a) => a.board_index === node.index);
  const owner = match.players.find((p) => p.id === asset?.owner_player_id) || null;
  const isPublic = !!asset?.is_publicly_owned;
  const isMine = !!owner && owner.id === me?.id;
  const rent = currentRent(catalog, match, node);
  // Prós e contras só interessam a quem ainda pode comprar
  const showAdvice = !!me && !isOut(me) && !owner && !isPublic && match.status !== 'FINISHED';
  const left = (me?.balance ?? 0) - node.purchase_price;
  const lot = node.type === 'LAND_LOT';

  if (hidden) {
    return (
      <button
        type="button"
        onClick={() => setHidden(false)}
        className="absolute z-20 left-1/2 bottom-3 -translate-x-1/2 inline-flex items-center gap-1.5 px-gutter-md py-gutter-sm bg-light-surface-container-lowest border-2 border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] font-label text-label-md whitespace-nowrap"
      >
        <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
          style
        </span>
        Ver a carta de {node.name_pt}
      </button>
    );
  }

  const list = (title: string, icon: string, color: string, items: string[]) =>
    items.length > 0 && (
      <div>
        <h3 className={`font-label text-label-md ${color}`}>{title}</h3>
        <ul className="flex flex-col gap-1">
          {items.map((t) => (
            <li key={t} className="flex gap-1.5 font-body text-body-sm text-light-on-surface">
              <span className={`material-symbols-outlined text-[16px] mt-0.5 shrink-0 ${color}`} aria-hidden="true">
                {icon}
              </span>
              <span>{t}</span>
            </li>
          ))}
        </ul>
      </div>
    );

  return (
    <div className={`absolute inset-0 z-40 p-2 flex items-center pointer-events-none ${onCover ? 'justify-end' : 'justify-center'}`}>
      <section
        ref={cardRef}
        role="dialog"
        aria-label={`Carta de ${node.name_pt}`}
        className="property-card pointer-events-auto max-h-full flex flex-col bg-light-surface-container-lowest border-2 border-light-on-surface rounded-md shadow-[0_4px_0_#1C1B1A] overflow-hidden"
      >
        <header
          {...handle}
          className="flex items-start justify-between gap-2 px-gutter-md py-gutter-sm border-b-2 border-light-on-surface"
          style={lot ? { borderTop: `14px solid ${node.color_hex}` } : undefined}
        >
          <div className="min-w-0">
            <h2 className="font-headline text-title-lg leading-tight text-light-on-surface">{node.name_pt}</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant">
              {node.group_label ? `${node.group_label} • ` : ''}Casa {node.index}
            </p>
          </div>
          <div className="flex items-center gap-1 shrink-0">
            <span className="font-mono text-title-lg font-bold text-light-primary">
              {formatMoneyCents(node.purchase_price)}
            </span>
            <button
              type="button"
              aria-label={buying ? 'Guardar a carta e ver o tabuleiro' : 'Fechar a carta'}
              onClick={() => (onClose ? onClose() : setHidden(true))}
              className="w-9 h-9 inline-flex items-center justify-center rounded hover:bg-light-surface-container"
            >
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                close
              </span>
            </button>
          </div>
        </header>

        <div className="flex items-center gap-2 px-gutter-md py-gutter-sm border-b border-light-outline-variant bg-light-surface-container">
          {owner && !isPublic ? (
            <span
              className="w-5 h-5 shrink-0 rounded-full border-[1.5px] border-light-on-surface"
              style={{ backgroundColor: owner.color }}
              aria-hidden="true"
            />
          ) : (
            <span className="material-symbols-outlined text-[20px] shrink-0" aria-hidden="true">
              {isPublic ? 'account_balance' : 'sell'}
            </span>
          )}
          <p className="min-w-0 break-words font-label text-label-lg text-light-on-surface">
            {isPublic
              ? 'Pública: uso gratuito para todos'
              : owner
              ? `Proprietário: ${owner.user_name}${isMine ? ' (você)' : ''}`
              : 'Sem dono: está à venda'}
            {owner && !isPublic && asset?.is_mortgaged && <span className="text-light-error"> • Hipotecada</span>}
            {owner && !isPublic && lot && ` • Nível ${asset?.improvements_count ?? 0} de 5`}
          </p>
        </div>

        <div className={`property-card-body ${showAdvice ? '' : 'property-card-single'} overflow-y-auto overscroll-contain p-gutter-md`}>
          <div className="flex flex-col gap-1.5">
            {(owner || isPublic) && <p className="font-body text-body-md text-light-on-surface">{rent.text}</p>}
            {rents.length > 0 && !isPublic && (
              <>
                <h3 className="font-label text-label-md text-light-on-surface">Aluguel por visita</h3>
                <dl className="grid grid-cols-3 gap-1">
                  {rents.map((r, i) => (
                    <div
                      key={r.label}
                      aria-current={i === rent.row || undefined}
                      className={`px-1 py-0.5 border rounded-sm text-center ${
                        i === rent.row
                          ? 'border-light-on-surface ring-1 ring-light-on-surface bg-light-surface-container'
                          : 'border-light-outline-variant'
                      }`}
                    >
                      <dt className="font-body text-body-sm text-light-on-surface-variant">{r.label}</dt>
                      <dd className="font-mono text-mono-md font-bold text-light-on-surface">{r.value}</dd>
                    </div>
                  ))}
                </dl>
              </>
            )}
            {!isPublic && <p className="font-body text-body-sm text-light-on-surface-variant">{rentNote}</p>}
          </div>
          {showAdvice && (
          <div className="flex flex-col gap-gutter-sm">
            {list('Vantagens', 'add_circle', 'text-light-secondary', pros)}
            {list('Desvantagens', 'do_not_disturb_on', 'text-light-error', cons)}
          </div>
          )}
        </div>

        {buying && me && (
        <footer className="px-gutter-md py-gutter-sm border-t border-light-outline-variant flex flex-col gap-1.5">
          <p className="font-body text-body-sm text-light-on-surface-variant">
            {left >= 0
              ? `Você tem ${formatMoneyCents(me.balance)} e ficaria com ${formatMoneyCents(left)}.`
              : `Você tem ${formatMoneyCents(me.balance)}: faltam ${formatMoneyCents(-left)} para comprar.`}
          </p>
          <div className="grid grid-cols-2 gap-gutter-sm">
            <button
              type="button"
              disabled={left < 0}
              onClick={() => onSendCommand({ type: 'CMD_BUY_ASSET', player_id: me.id })}
              className="px-gutter-sm py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded font-label text-label-lg disabled:opacity-45"
            >
              Comprar
            </button>
            <button
              type="button"
              onClick={() => onSendCommand({ type: 'CMD_DECLINE_ASSET', player_id: me.id })}
              className="px-gutter-sm py-gutter-sm border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-lg"
            >
              Abrir leilão
            </button>
          </div>
        </footer>
        )}
        {!buying && (isMine || showAdvice) && (
          <p className="px-gutter-md py-gutter-sm border-t border-light-outline-variant font-body text-body-sm text-light-on-surface-variant">
            {isMine
              ? 'Para construir, vender ou hipotecar, use o painel da propriedade ao lado ou abaixo do tabuleiro.'
              : 'Só dá para comprar ao parar nesta casa ou em um leilão dela.'}
          </p>
        )}
      </section>
    </div>
  );
};
