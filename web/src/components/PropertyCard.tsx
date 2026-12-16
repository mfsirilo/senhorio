import React, { useEffect, useRef, useState } from 'react';
import { propertyAdvice } from '../property';
import { BoardCatalog, BoardNodeSpec, formatMoneyCents, GameCommand, MatchState, Player } from '../types';

/** Casa que o jogador desta tela precisa decidir se compra, se houver. */
export function pendingPurchase(catalog: BoardCatalog, match: MatchState, me: Player | null): BoardNodeSpec | null {
  if (!me || match.status !== 'IN_PROGRESS' || match.turn_phase !== 'AWAITING_DECISION') return null;
  if (me.turn_order !== match.current_player_order) return null;
  return catalog.nodes.find((n) => n.index === match.pending_asset_index) || null;
}

interface PropertyCardProps {
  catalog: BoardCatalog;
  match: MatchState;
  node: BoardNodeSpec;
  me: Player;
  onSendCommand: (cmd: GameCommand) => void;
  /** Largura que a carta ocupa à direita do tabuleiro; 0 quando guardada. */
  onCover?: (px: number) => void;
}

/** Carta da propriedade em que o jogador parou. Monte com uma key por casa e turno. */
export const PropertyCard: React.FC<PropertyCardProps> = ({ catalog, match, node, me, onSendCommand, onCover }) => {
  const [hidden, setHidden] = useState(false);
  const cardRef = useRef<HTMLElement>(null);
  useEffect(() => {
    onCover?.(hidden ? 0 : (cardRef.current?.offsetWidth || 0) + 16);
    return () => onCover?.(0);
  }, [hidden]);

  const { rents, rentNote, pros, cons } = propertyAdvice(catalog, match, node, me);
  const left = me.balance - node.purchase_price;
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
    <div className={`absolute inset-0 z-20 p-2 flex items-center pointer-events-none ${onCover ? 'justify-end' : 'justify-center'}`}>
      <section
        ref={cardRef}
        role="dialog"
        aria-label={`Carta de ${node.name_pt}`}
        className="property-card pointer-events-auto max-h-full flex flex-col bg-light-surface-container-lowest border-2 border-light-on-surface rounded-md shadow-[0_4px_0_#1C1B1A] overflow-hidden"
      >
        <header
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
              aria-label="Guardar a carta e ver o tabuleiro"
              onClick={() => setHidden(true)}
              className="w-9 h-9 inline-flex items-center justify-center rounded hover:bg-light-surface-container"
            >
              <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                close
              </span>
            </button>
          </div>
        </header>

        <div className="property-card-body overflow-y-auto overscroll-contain p-gutter-md">
          <div className="flex flex-col gap-1.5">
            {rents.length > 0 && (
              <>
                <h3 className="font-label text-label-md text-light-on-surface">Aluguel por visita</h3>
                <dl className="grid grid-cols-3 gap-1">
                  {rents.map((r) => (
                    <div key={r.label} className="px-1 py-0.5 border border-light-outline-variant rounded-sm text-center">
                      <dt className="font-body text-body-sm text-light-on-surface-variant">{r.label}</dt>
                      <dd className="font-mono text-mono-md font-bold text-light-on-surface">{r.value}</dd>
                    </div>
                  ))}
                </dl>
              </>
            )}
            <p className="font-body text-body-sm text-light-on-surface-variant">{rentNote}</p>
          </div>
          <div className="flex flex-col gap-gutter-sm">
            {list('Vantagens', 'add_circle', 'text-light-secondary', pros)}
            {list('Desvantagens', 'do_not_disturb_on', 'text-light-error', cons)}
          </div>
        </div>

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
      </section>
    </div>
  );
};
