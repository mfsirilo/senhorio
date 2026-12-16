import React, { useEffect, useMemo, useRef, useState } from 'react';
import { AuctionState } from '../types';

interface AuctionCountdownProps {
  auction: AuctionState;
  /** Alguém desta tela ainda precisa dar lance ou passar. */
  deciding: boolean;
}

/** Tempo para responder ao leilão. Quem encerra é o servidor; aqui só se mostra a contagem. */
export const AuctionCountdown: React.FC<AuctionCountdownProps> = ({ auction, deciding }) => {
  // Cada estado recebido traz o tempo que resta, sem depender do relógio do aparelho
  const deadline = useMemo(() => performance.now() + auction.expires_in_ms, [auction]);
  const secondsLeft = () => Math.max(0, Math.ceil((deadline - performance.now()) / 1000));
  const [, redraw] = useState(0);
  const ref = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    const timer = window.setInterval(() => redraw((n) => n + 1), 250);
    return () => window.clearInterval(timer);
  }, []);

  // O prazo é curto: no celular o painel pode estar fora da tela
  useEffect(() => {
    if (deciding) ref.current?.closest('section')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }, [auction.id, deciding]);

  const left = secondsLeft();
  return (
    <p
      ref={ref}
      className={`font-label text-label-lg ${deciding && left <= 5 ? 'text-light-error' : 'text-light-on-surface'}`}
    >
      {left === 0
        ? 'Tempo esgotado.'
        : deciding
        ? `Dê um lance em ${left}s ou você passa automaticamente.`
        : `Os outros têm ${left}s para dar um lance.`}
    </p>
  );
};
