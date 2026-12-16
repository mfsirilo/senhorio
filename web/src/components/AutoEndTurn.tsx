import React, { useEffect, useRef, useState } from 'react';

const SECONDS = 5;
const SERVER_LIMIT = 20; // IdleTurnTime no motor: passado esse tempo, o servidor encerra o turno

interface AutoEndTurnProps {
  playsAgain: boolean; // dados iguais
  onEnd: () => void;
}

/**
 * Contagem que encerra o turno quando não resta mais nada a fazer. "Esperar" ou uma janela aberta
 * adiam até o limite do servidor.
 */
export const AutoEndTurn: React.FC<AutoEndTurnProps> = ({ playsAgain, onEnd }) => {
  const [started] = useState(() => performance.now());
  const [waiting, setWaiting] = useState(false);
  const [, redraw] = useState(0);
  const sent = useRef(false);
  const latest = useRef({ waiting, onEnd });
  latest.current = { waiting, onEnd };

  const elapsed = () => (performance.now() - started) / 1000;

  useEffect(() => {
    const timer = window.setInterval(() => {
      if (!latest.current.waiting) {
        if (document.querySelector('dialog[open]')) setWaiting(true);
        else if (elapsed() >= SECONDS && !sent.current) {
          sent.current = true;
          latest.current.onEnd();
        }
      }
      redraw((n) => n + 1);
    }, 250);
    return () => window.clearInterval(timer);
  }, []);

  const left = Math.max(0, Math.ceil((waiting ? SERVER_LIMIT : SECONDS) - elapsed()));
  return (
    <div className="flex items-center justify-between gap-2 px-gutter-sm py-1.5 bg-light-surface-container border border-light-on-surface rounded font-label text-label-lg text-light-on-surface">
      <span role="timer">
        Nada mais a fazer. {playsAgain ? 'Você joga de novo' : 'O turno encerra'} em {left}s.
      </span>
      {!waiting && (
        <button
          type="button"
          onClick={() => setWaiting(true)}
          className="shrink-0 px-2 py-1 border border-light-on-surface rounded-sm font-label text-label-md bg-light-surface-container-lowest"
        >
          Esperar
        </button>
      )}
    </div>
  );
};
