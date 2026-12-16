import React, { useEffect, useRef } from 'react';

const DURATION = 3000; // acompanha as animações .victory-* em theme.css

/** Foice e martelo entram pelos lados, se cruzam no centro e somem encolhendo. Tocar na tela pula. */
export const CollectiveVictory: React.FC<{ onDone: () => void }> = ({ onDone }) => {
  const done = useRef(onDone);
  done.current = onDone;
  useEffect(() => {
    const timer = window.setTimeout(() => done.current(), DURATION);
    return () => window.clearTimeout(timer);
  }, []);

  return (
    <div className="victory" role="status" aria-label="Vitória coletiva" onClick={() => done.current()}>
      <div className="victory-emblem" aria-hidden="true">
        <div className="victory-flash" />
        <svg className="victory-sickle" viewBox="0 0 200 200">
          <path d="M84 16 A74 74 0 1 1 52 148 L66 134 A60 60 0 1 0 84 16 Z" />
          <path d="M62 128 L72 138 L36 178 A10 10 0 0 1 22 164 Z" />
        </svg>
        <svg className="victory-hammer" viewBox="0 0 200 200">
          <g transform="rotate(-45 100 100)">
            <rect x="92" y="52" width="16" height="136" rx="5" />
            <path d="M66 24 H128 L142 40 V58 H66 Z" />
          </g>
        </svg>
      </div>
      <p className="victory-text">Vitória Coletiva!</p>
    </div>
  );
};
