import React from 'react';

interface SyncViewProps {
  matchId: string;
  catalogLoaded: boolean;
  matchLoaded: boolean;
}

export const SyncView: React.FC<SyncViewProps> = ({ matchId, catalogLoaded, matchLoaded }) => {
  const shortId = matchId.length > 14 ? matchId.slice(0, 13) : matchId;

  return (
    <main className="flex-1 flex items-center justify-center p-page-margin">
      <section className="w-full max-w-lg bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-xl shadow-[0_4px_0_#1C1B1A] flex flex-col gap-gutter-lg">
        <div className="flex items-center gap-gutter-md">
          <div
            className="w-12 h-12 rounded-md bg-light-secondary-container text-light-on-secondary-container border-[1.5px] border-light-secondary flex items-center justify-center animate-node-pulse"
            aria-hidden="true"
          >
            <span className="material-symbols-outlined text-[26px]">sync</span>
          </div>
          <div>
            <span className="font-mono text-mono-sm text-light-secondary uppercase">?match={shortId}</span>
            <h1 className="font-headline text-headline-md text-light-on-surface">
              Sincronizando Tabuleiro Digital
            </h1>
          </div>
        </div>

        <p className="font-body text-body-md text-light-on-surface-variant text-pretty">
          Carregando topologia de 40 nós e conectando ao canal autoritativo em tempo real para restaurar o estado
          exato da partida.
        </p>

        {/* Etapas de Sincronização */}
        <div className="flex flex-col gap-gutter-sm">
          <div
            className={`flex items-center justify-between gap-gutter-sm p-gutter-md rounded border ${
              catalogLoaded
                ? 'bg-light-secondary-container/30 border-light-secondary'
                : 'bg-light-surface-container-low border-light-on-surface'
            }`}
          >
            <div className="flex items-center gap-gutter-sm">
              <span
                className={`material-symbols-outlined text-[18px] ${
                  catalogLoaded ? 'text-light-secondary' : 'text-light-primary'
                }`}
                aria-hidden="true"
              >
                {catalogLoaded ? 'check_circle' : 'bolt'}
              </span>
              <div>
                <p className="font-title text-title-md text-light-on-surface">Catálogo Mestre do Tabuleiro</p>
                <p className="font-mono text-mono-sm text-light-on-surface-variant">
                  GET /api/board • 40 nós, 4 clusters, 12 cartas
                </p>
              </div>
            </div>
            <span
              className={`font-label text-label-md ${
                catalogLoaded ? 'text-light-secondary' : 'text-light-primary'
              }`}
            >
              {catalogLoaded ? 'OK' : 'CARREGANDO'}
            </span>
          </div>

          <div
            className={`flex items-center justify-between gap-gutter-sm p-gutter-md rounded border ${
              matchLoaded
                ? 'bg-light-secondary-container/30 border-light-secondary'
                : 'bg-light-surface-container-low border-light-on-surface'
            }`}
          >
            <div className="flex items-center gap-gutter-sm">
              <span
                className={`material-symbols-outlined text-[18px] ${
                  matchLoaded ? 'text-light-secondary' : 'text-light-primary'
                }`}
                aria-hidden="true"
              >
                {matchLoaded ? 'check_circle' : 'bolt'}
              </span>
              <div>
                <p className="font-title text-title-md text-light-on-surface">Snapshot WebSocket</p>
                <p className="font-mono text-mono-sm text-light-on-surface-variant">
                  INITIAL_SNAPSHOT • Saldos, peões e livro-razão
                </p>
              </div>
            </div>
            <span
              className={`font-label text-label-md ${
                matchLoaded ? 'text-light-secondary' : 'text-light-primary'
              }`}
            >
              {matchLoaded ? 'OK' : 'SINCRONIZANDO'}
            </span>
          </div>
        </div>

        <div className="pt-gutter-sm border-t border-light-outline-variant flex items-center justify-between">
          <span className="font-mono text-mono-sm text-light-on-surface-variant">
            Heartbeat 18s • Auto-reconexão ativa
          </span>
          <span className="font-label text-label-md text-light-on-surface-variant">v3.0.0</span>
        </div>
      </section>
    </main>
  );
};
