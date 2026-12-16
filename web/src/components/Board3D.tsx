import React, { useEffect, useRef, useState } from 'react';
import { BoardScene } from '../three/BoardScene';
import { ActionCardDraw, BoardCatalog, DiceRoll, LaborSectorSpec, MatchState } from '../types';

interface Board3DProps {
  catalog: BoardCatalog;
  match: MatchState;
  selectedNodeIndex: number | null;
  lastDice: DiceRoll | null;
  lastCard: ActionCardDraw | null;
  onSelectNode: (index: number) => void;
  onSelectSector: (sector: LaborSectorSpec) => void;
  onUnsupported: () => void;
}

const Board3D: React.FC<Board3DProps> = (props) => {
  const { catalog, match, selectedNodeIndex, lastDice, lastCard } = props;
  const hostRef = useRef<HTMLDivElement>(null);
  const sceneRef = useRef<BoardScene | null>(null);
  const propsRef = useRef(props);
  propsRef.current = props;

  const [follow, setFollow] = useState(true);
  const [shownCard, setShownCard] = useState<ActionCardDraw | null>(null);
  const seenCard = useRef(lastCard);

  useEffect(() => {
    let scene: BoardScene;
    try {
      scene = new BoardScene(hostRef.current!, catalog, propsRef.current.lastDice, {
        onSelectNode: (i) => propsRef.current.onSelectNode(i),
        onSelectSector: (s) => propsRef.current.onSelectSector(s),
        onSettled: () => {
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
    if (!shownCard) return;
    const timer = window.setTimeout(() => setShownCard(null), 7000);
    return () => window.clearTimeout(timer);
  }, [shownCard]);

  const buttonClass =
    'inline-flex items-center gap-1 px-2 py-1 bg-light-surface-container-lowest/95 border-[1.5px] border-light-on-surface rounded font-label text-label-md text-light-on-surface hover:bg-light-surface-container';

  return (
    <section
      aria-label="Tabuleiro 3D"
      className="board-3d relative rounded-md overflow-hidden border-[1.5px] border-light-on-surface shadow-[0_2px_0_#1C1B1A]"
    >
      <div ref={hostRef} className="absolute inset-0" />

      <div className="absolute left-2 top-2 flex gap-1.5">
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
      </div>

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
