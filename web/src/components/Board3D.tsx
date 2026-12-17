import React, { useEffect, useRef, useState } from 'react';
import { BoardScene } from '../three/BoardScene';
import { ActionCardDraw, BoardCatalog, DiceRoll, GameCommand, LaborSectorSpec, MatchState, Player } from '../types';
import { pendingPurchase, PropertyCards, ViewedCard } from './PropertyCard';

interface Board3DProps {
  catalog: BoardCatalog;
  match: MatchState;
  actingPlayer: Player | null;
  selectedNodeIndex: number | null;
  lastDice: DiceRoll | null;
  lastCard: ActionCardDraw | null;
  viewedCard: ViewedCard | null;
  onCloseCard: () => void;
  onSelectNode: (index: number) => void;
  onSelectSector: (sector: LaborSectorSpec) => void;
  onSendCommand: (cmd: GameCommand) => void;
  onUnsupported: () => void;
}

const Board3D: React.FC<Board3DProps> = (props) => {
  const { catalog, match, selectedNodeIndex, lastDice, lastCard } = props;
  const hostRef = useRef<HTMLDivElement>(null);
  const sceneRef = useRef<BoardScene | null>(null);
  const propsRef = useRef(props);
  propsRef.current = props;

  const [follow, setFollow] = useState(true);
  const [dragMode, setDragMode] = useState<'rotate' | 'move'>('rotate');
  const [shownCard, setShownCard] = useState<ActionCardDraw | null>(null);
  const seenCard = useRef(lastCard);

  // Casa em que o peão já chegou na tela; a carta da propriedade espera a animação
  const pendingIndex = match.pending_asset_index || 0;
  const [arrivedAt, setArrivedAt] = useState(pendingIndex);
  useEffect(() => {
    if (!pendingIndex) setArrivedAt(0);
  }, [pendingIndex]);
  const purchase = arrivedAt === pendingIndex ? pendingPurchase(catalog, match, props.actingPlayer) : null;

  useEffect(() => {
    let scene: BoardScene;
    try {
      scene = new BoardScene(hostRef.current!, catalog, propsRef.current.lastDice, {
        onSelectNode: (i) => propsRef.current.onSelectNode(i),
        onSelectSector: (s) => propsRef.current.onSelectSector(s),
        onSettled: (shown) => {
          // A partida pode já estar adiante do que a animação mostrou
          setArrivedAt(shown.pending_asset_index || 0);
          // A carta só aparece depois que o peão chega na casa
          const card = propsRef.current.lastCard;
          if (card && card !== seenCard.current) {
            seenCard.current = card;
            setShownCard(card);
          }
        },
      });
    } catch (err) {
      console.error('WebGL indisponível', err);
      propsRef.current.onUnsupported();
      return;
    }
    sceneRef.current = scene;
    return () => {
      sceneRef.current = null;
      scene.dispose();
    };
  }, [catalog, match.id]);

  useEffect(() => {
    sceneRef.current?.update(match, lastDice, selectedNodeIndex);
  }, [catalog, match, lastDice, selectedNodeIndex]);

  useEffect(() => {
    if (sceneRef.current) sceneRef.current.followCamera = follow;
  }, [follow]);

  useEffect(() => {
    sceneRef.current?.setDragMode(dragMode);
  }, [dragMode, catalog, match.id]);

  useEffect(() => {
    if (!shownCard) return;
    const timer = window.setTimeout(() => setShownCard(null), 7000);
    return () => window.clearTimeout(timer);
  }, [shownCard]);

  const buttonClass =
    'inline-flex items-center gap-1 px-2 py-1 bg-light-surface-container-lowest/95 border-[1.5px] border-light-on-surface rounded font-label text-label-md text-light-on-surface hover:bg-light-surface-container';

  return (
    <section
      aria-label="Tabuleiro 3D"
      className="board-3d relative rounded-md border-[1.5px] border-light-on-surface shadow-[0_2px_0_#1C1B1A]"
    >
      <div ref={hostRef} className="absolute inset-0 rounded overflow-hidden" />

      <div className="absolute left-2 top-2 flex flex-wrap gap-1.5">
        <button type="button" className={buttonClass} onClick={() => sceneRef.current?.resetCamera()}>
          <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
            zoom_out_map
          </span>
          Ver tudo
        </button>
        <button type="button" aria-pressed={follow} className={buttonClass} onClick={() => setFollow(!follow)}>
          <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
            {follow ? 'videocam' : 'videocam_off'}
          </span>
          {follow ? 'Câmera segue' : 'Câmera livre'}
        </button>
        <div role="group" aria-label="Ao arrastar o tabuleiro" className="flex">
          {(['rotate', 'move'] as const).map((mode) => (
            <button
              key={mode}
              type="button"
              aria-pressed={dragMode === mode}
              onClick={() => setDragMode(mode)}
              className={`inline-flex items-center gap-1 px-2 py-1 border-[1.5px] border-light-on-surface font-label text-label-md ${
                mode === 'rotate' ? 'rounded-l border-r-0' : 'rounded-r'
              } ${
                dragMode === mode
                  ? 'bg-light-primary text-light-on-primary'
                  : 'bg-light-surface-container-lowest/95 text-light-on-surface hover:bg-light-surface-container'
              }`}
            >
              <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                {mode === 'rotate' ? '360' : 'drag_pan'}
              </span>
              {mode === 'rotate' ? 'Girar' : 'Mover'}
            </button>
          ))}
        </div>
      </div>

      <PropertyCards
        catalog={catalog}
        match={match}
        me={props.actingPlayer}
        purchase={purchase}
        viewed={props.viewedCard}
        onCloseViewed={props.onCloseCard}
        onSendCommand={props.onSendCommand}
        onCover={(px) => sceneRef.current?.setCoveredRight(px)}
      />

      {shownCard && (
        <button
          type="button"
          onClick={() => setShownCard(null)}
          className="absolute left-1/2 bottom-4 -translate-x-1/2 w-[min(92%,380px)] p-gutter-md text-left bg-light-surface-container-lowest border-2 border-light-on-surface rounded-md shadow-[0_4px_0_#1C1B1A]"
        >
          <span className="block font-label text-label-md text-light-primary uppercase">
            Sorte ou Azar • {shownCard.playerName}
          </span>
          <span className="font-body text-body-md text-light-on-surface">{shownCard.text}</span>
        </button>
      )}
    </section>
  );
};

export default Board3D;
