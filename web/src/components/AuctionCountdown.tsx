import React, { useEffect, useMemo, useState } from 'react';
import { AuctionState } from '../types';

/** Segundos que restam para responder ao leilão. Quem encerra é o servidor; aqui só se mostra a contagem. */
export function useAuctionSeconds(auction: AuctionState): number {
  // Cada estado recebido traz o tempo que resta, sem depender do relógio do aparelho
  const deadline = useMemo(() => performance.now() + auction.expires_in_ms, [auction]);
  const [, redraw] = useState(0);
  useEffect(() => {
    const timer = window.setInterval(() => redraw((n) => n + 1), 250);
    return () => window.clearInterval(timer);
  }, []);
  return Math.max(0, Math.ceil((deadline - performance.now()) / 1000));
}

interface AuctionCountdownProps {
  auction: AuctionState;
  /** Alguém desta tela ainda precisa dar lance ou passar. */
  deciding: boolean;
}

export const AuctionCountdown: React.FC<AuctionCountdownProps> = ({ auction, deciding }) => {
  const left = useAuctionSeconds(auction);
  return (
    <p className={`font-label text-label-lg ${deciding && left <= 5 ? 'text-light-error' : 'text-light-on-surface'}`}>
      {left === 0
        ? 'Tempo esgotado.'
        : deciding
        ? `Dê um lance em ${left}s ou você passa automaticamente.`
        : `Os outros têm ${left}s para dar um lance.`}
    </p>
  );
};
