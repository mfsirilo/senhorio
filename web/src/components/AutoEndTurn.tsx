import React, { useEffect, useRef, useState } from 'react';

const SECONDS = 5;

interface AutoEndTurnProps {
  playsAgain: boolean; // dados iguais
  onEnd: () => void;
}

/** Contagem que encerra o turno quando não resta mais nada a fazer. Espera se houver uma janela aberta. */
export const AutoEndTurn: React.FC<AutoEndTurnProps> = ({ playsAgain, onEnd }) => {
  const [left, setLeft] = useState(SECONDS);
  const [staying, setStaying] = useState(false);
  const end = useRef(onEnd);
  end.current = onEnd;

  useEffect(() => {
    if (staying) return;
    if (left === 0) {
      end.current();
      return;
    }
    const tick = () => {
      if (document.querySelector('dialog[open]')) timer = window.setTimeout(tick, 1000);
      else setLeft(left - 1);
    };
    let timer = window.setTimeout(tick, 1000);
    return () => window.clearTimeout(timer);
  }, [left, staying]);

  if (staying || left === 0) return null;
  return (
    <div className="flex items-center justify-between gap-2 font-body text-body-sm text-light-on-surface-variant">
      <span>
        Nada mais a fazer. {playsAgain ? 'Você joga de novo' : 'O turno encerra'} em {left}s.
      </span>
      <button
        type="button"
        onClick={() => setStaying(true)}
        className="shrink-0 px-2 py-1 border border-light-on-surface rounded-sm font-label text-label-sm text-light-on-surface hover:bg-light-surface-container"
      >
        Esperar
      </button>
    </div>
  );
};
