import React, { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { ActionPanel } from './components/ActionPanel';
import { AuthView } from './components/AuthView';
import { Board1906 } from './components/Board1906';
import { AuctionDialog } from './components/AuctionDialog';
import { CollectiveVictory } from './components/CollectiveVictory';
import { HelpDialog } from './components/HelpDialog';
import { LobbyView } from './components/LobbyView';
import { ResultDialog } from './components/ResultDialog';
import { SyncView } from './components/SyncView';
import { canFullscreen, enterLandscapeFullscreen, isInstalled, leaveFullscreen } from './fullscreen';
import { useMatchSocket } from './hooks/useMatchSocket';
import { apiPost, clearSession, getToken, loadSessionUser, resolveActingPlayer, saveSession } from './session';
import type { ViewedCard } from './components/PropertyCard';
import { BoardCatalog, LaborSectorSpec, UserAccount } from './types';

// Three.js só é baixado por quem abre a mesa em 3D
const Board3D = lazy(() => import('./components/Board3D'));
const BOARD_MODE_KEY = 'senhorio_board_mode';

export const App: React.FC = () => {
  const [catalog, setCatalog] = useState<BoardCatalog | null>(null);
  const [currentUser, setCurrentUser] = useState<UserAccount | null>(loadSessionUser);

  const [activeMatchId, setActiveMatchId] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('match');
  });

  const [controlPlayerId, setControlPlayerIdState] = useState<string>(() => {
    return sessionStorage.getItem('senhorio_control_player') || 'AUTO';
  });

  const setControlPlayerId = (id: string) => {
    sessionStorage.setItem('senhorio_control_player', id);
    setControlPlayerIdState(id);
  };

  const [selectedNodeIndex, setSelectedNodeIndex] = useState<number | null>(14);
  const [viewedCard, setViewedCard] = useState<ViewedCard | null>(null);
  const [selectedSector, setSelectedSector] = useState<LaborSectorSpec | null>(null);
  const [boardMode, setBoardModeState] = useState<'2d' | '3d'>(() =>
    localStorage.getItem(BOARD_MODE_KEY) === '2d' ? '2d' : '3d'
  );
  const setBoardMode = (mode: '2d' | '3d') => {
    localStorage.setItem(BOARD_MODE_KEY, mode);
    setBoardModeState(mode);
  };
  const [copiedLink, setCopiedLink] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);

  const { match, setMatch, events, connected, lastError, setLastError, lastDice, lastCard, sendCommand } =
    useMatchSocket(currentUser ? activeMatchId : null);

  // Fora da mesa em 3D a tela volta ao normal
  useEffect(() => {
    if (!activeMatchId || boardMode === '2d') leaveFullscreen();
  }, [activeMatchId, boardMode]);

  // Load Master Board Catalog
  useEffect(() => {
    fetch('/api/board')
      .then((r) => r.json())
      .then((data) => setCatalog(data))
      .catch((err) => console.error('Failed to load board catalog', err));
  }, []);

  // Validate stored auth token on boot
  useEffect(() => {
    const token = getToken();
    if (!token) return;
    fetch('/api/auth/me', {
      headers: { Authorization: `Bearer ${token}` },
    })
      .then((r) => {
        if (r.status === 401) {
          // Sessão expirada ou revogada: volta ao login mantendo o link da sala
          clearSession();
          setCurrentUser(null);
        }
        return r.ok ? r.json() : null;
      })
      .then((data) => {
        if (data?.user) {
          setCurrentUser(data.user);
          saveSession(data.user);
        }
      })
      .catch(() => {});
  }, []);

  const handleAuthenticated = async (user: UserAccount, token: string) => {
    saveSession(user, token);
    setCurrentUser(user);

    // If user arrived via a direct ?match=UUID invite link and room is WAITING, join automatically!
    if (activeMatchId) {
      try {
        await apiPost('/api/matches/join-by-code', {
          code: activeMatchId,
          pawn_color: user.pawn_color,
        });
      } catch {
        // ignore if already started
      }
    }
  };

  const handleLogout = () => {
    clearSession();
    sessionStorage.removeItem('senhorio_control_player');
    setCurrentUser(null);
    selectMatch(null);
  };

  const selectMatch = (id: string | null, preferredPlayerId?: string) => {
    if (preferredPlayerId) {
      setControlPlayerId(preferredPlayerId);
    }
    setActiveMatchId(id);
    const url = new URL(window.location.href);
    if (id) {
      url.searchParams.set('match', id);
    } else {
      url.searchParams.delete('match');
    }
    window.history.pushState({}, '', url.toString());
  };

  const handleJoinPlayer = async (userName: string) => {
    if (!activeMatchId) return;
    const resp = await apiPost(`/api/matches/${activeMatchId}/join`, { user_name: userName });
    const data = await resp.json();
    if (resp.ok && data.match) {
      setMatch(data.match);
    } else {
      setLastError(data?.error || 'Não foi possível concluir a ação');
    }
  };

  const postRoom = async (path: string) => {
    if (!activeMatchId) return;
    const resp = await apiPost(`/api/matches/${activeMatchId}/${path}`);
    const data = await resp.json().catch(() => null);
    if (resp.ok && data?.match) {
      setMatch(data.match);
    } else {
      setLastError(data?.error || 'Não foi possível concluir a ação');
    }
  };

  const handleStartMatch = async () => {
    if (!activeMatchId) return;
    const resp = await apiPost(`/api/matches/${activeMatchId}/start`);
    const data = await resp.json();
    if (resp.ok && data.match) {
      setMatch(data.match);
    } else {
      setLastError(data?.error || 'Não foi possível concluir a ação');
    }
  };

  const handleLeaveRoom = async () => {
    if (!activeMatchId) return;
    const resp = await apiPost(`/api/matches/${activeMatchId}/leave`);
    if (resp.ok) {
      selectMatch(null);
    } else {
      const data = await resp.json().catch(() => null);
      setLastError(data?.error || 'Não foi possível sair da mesa');
    }
  };

  const actingPlayer = match ? resolveActingPlayer(match, controlPlayerId, currentUser?.id) : null;

  // Clique no tabuleiro: seleciona no painel e abre a carta, seja de quem for o turno
  const openNode = (idx: number) => {
    setSelectedSector(null);
    setSelectedNodeIndex(idx);
    setViewedCard((v) => ({ index: idx, click: (v?.click ?? 0) + 1 }));
  };
  useEffect(() => setViewedCard(null), [activeMatchId]);

  // O resultado abre sozinho no fim; em jogo, espera um pouco para a última jogada aparecer
  const [resultOpen, setResultOpen] = useState(false);
  const [celebrating, setCelebrating] = useState(false);
  const collectiveWin = Boolean(match?.winner_summary?.startsWith('Vitória Coletiva'));
  const playedLive = useRef(false);
  const shownMatchId = activeMatchId ? match?.id : undefined;
  const status = match?.status;
  useEffect(() => {
    setResultOpen(false);
    setCelebrating(false);
    if (!shownMatchId) playedLive.current = false;
    else if (status === 'IN_PROGRESS') playedLive.current = true;
    else if (status === 'FINISHED') {
      const timer = window.setTimeout(
        () => (collectiveWin ? setCelebrating(true) : setResultOpen(true)),
        playedLive.current ? 2500 : 0
      );
      playedLive.current = false;
      return () => window.clearTimeout(timer);
    }
  }, [shownMatchId, status]);

  const isAuthScreen = !currentUser;

  return (
    <div className="min-h-screen flex flex-col bg-light-background text-light-on-background font-body">
      {/* Cabeçalho Global Fixo */}
      <header className="bg-light-surface-container-lowest border-b-[1.5px] border-light-on-surface px-page-margin py-gutter-sm sticky top-0 z-30">
        <div className="max-w-[1600px] mx-auto flex flex-wrap items-center justify-between gap-gutter-md">
          <div className="flex items-center gap-gutter-md">
            <div
              className="w-9 h-9 rounded bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface flex items-center justify-center shadow-[0_2px_0_#1C1B1A]"
              aria-hidden="true"
            >
              <span className="material-symbols-outlined text-[20px]">hub</span>
            </div>
            <div className="brand-text">
              <div className="flex items-center gap-gutter-sm">
                <span className="font-headline text-title-lg text-light-on-surface tracking-tight">
                  O JOGO DO SENHORIO
                </span>
                <span className="px-gutter-sm py-0.5 bg-light-secondary-container text-light-on-secondary-container border border-light-secondary rounded-sm font-label text-label-md">
                  IA &amp; REDE
                </span>
              </div>
              <p className="font-body text-body-sm text-light-on-surface-variant hidden sm:block">
                {isAuthScreen
                  ? 'Baseado na Patente US 748,626 (Elizabeth Magie, 1904) • Edição Digital Multiplayer'
                  : "The Landlord's Game (Elizabeth Magie, 1904) — Servidor Autoritativo Go + PostgreSQL"}
              </p>
            </div>
          </div>

          {/* Ações Contextuais do Cabeçalho */}
          <div className="flex flex-wrap items-center gap-gutter-sm [&>button]:whitespace-nowrap">
            {isAuthScreen && (
              <span
                role="status"
                className="inline-flex items-center gap-1.5 px-gutter-sm py-gutter-xs bg-light-secondary-container text-light-on-secondary-container border border-light-secondary rounded-sm"
              >
                <span className="w-2 h-2 rounded-full bg-light-secondary" aria-hidden="true" />
                <span className="font-label text-label-md">SERVIDOR ONLINE</span>
              </span>
            )}

            {currentUser && catalog && (
              <button
                type="button"
                onClick={() => setHelpOpen(true)}
                className="inline-flex items-center gap-gutter-xs px-gutter-md py-gutter-xs bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded hover:opacity-90 font-label text-label-md"
              >
                <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                  help
                </span>
                <span>Ajuda</span>
              </button>
            )}

            {currentUser && !activeMatchId && (
              <>
                <div className="inline-flex items-center gap-gutter-xs px-gutter-sm py-gutter-xs bg-light-surface-container-low border border-light-on-surface rounded-sm">
                  <span
                    className="w-2.5 h-2.5 rounded-full border border-light-on-surface"
                    style={{ backgroundColor: currentUser.pawn_color }}
                    aria-hidden="true"
                  />
                  <span className="font-label text-label-md text-light-on-surface">
                    {currentUser.handle}
                  </span>
                </div>
                <button
                  type="button"
                  onClick={handleLogout}
                  className="inline-flex items-center gap-1 px-gutter-sm py-gutter-xs bg-light-surface-container-lowest text-light-on-surface border border-light-on-surface rounded-sm hover:bg-light-surface-container font-label text-label-md"
                >
                  <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                    logout
                  </span>
                  <span>Sair</span>
                </button>
              </>
            )}

            {currentUser && activeMatchId && (
              <>
                <button
                  type="button"
                  onClick={() => setBoardMode(boardMode === '3d' ? '2d' : '3d')}
                  className="inline-flex items-center gap-gutter-xs px-gutter-md py-gutter-xs bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md"
                >
                  <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                    {boardMode === '3d' ? 'grid_on' : 'view_in_ar'}
                  </span>
                  <span>{boardMode === '3d' ? 'Tabuleiro 2D' : 'Tabuleiro 3D'}</span>
                </button>
                {match && (
                  <button
                    type="button"
                    onClick={() => {
                      navigator.clipboard?.writeText(window.location.href);
                      setCopiedLink(true);
                      window.setTimeout(() => setCopiedLink(false), 1800);
                    }}
                    className="inline-flex items-center gap-gutter-xs px-gutter-md py-gutter-xs bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md"
                  >
                    <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                      link
                    </span>
                    <span>{copiedLink ? 'Link Copiado!' : 'Copiar Link da Sala'}</span>
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => selectMatch(null)}
                  className="inline-flex items-center gap-gutter-xs px-gutter-md py-gutter-xs bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-md"
                >
                  <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                    arrow_back
                  </span>
                  <span>Voltar ao Salão</span>
                </button>
              </>
            )}
          </div>
        </div>
      </header>

      {/* Roteamento das 4 Telas */}
      {!currentUser ? (
        /* Tela 0 — Apresentação, Login & Pré-cadastro */
        <AuthView onAuthenticated={handleAuthenticated} />
      ) : !activeMatchId ? (
        /* Tela 1 — Salão Principal (Matchmaking & Sala por Convite) */
        <LobbyView
          currentUser={currentUser}
          onSelectMatch={(id, myPid) => selectMatch(id, myPid)}
        />
      ) : !catalog || !match ? (
        /* Tela 2 — Sincronização Inicial */
        <SyncView
          matchId={activeMatchId || ''}
          catalogLoaded={Boolean(catalog)}
          matchLoaded={Boolean(match)}
        />
      ) : (
        /* Tela 3 — Mesa de Jogo Principal (Tabuleiro 11x11 + Central de Comando) */
        <main
          className={`${
            boardMode === '3d' ? 'match-3d' : ''
          } flex-1 w-full max-w-[1600px] mx-auto p-gutter-lg grid grid-cols-1 xl:grid-cols-[minmax(680px,1fr)_400px] gap-gutter-lg items-start`}
        >
          {boardMode === '3d' ? (
            <>
              <div className="rotate-hint">
                <span className="material-symbols-outlined text-[56px] text-light-primary" aria-hidden="true">
                  screen_rotation
                </span>
                <p className="font-headline text-title-lg">Deite o celular para jogar em 3D</p>
                {canFullscreen ? (
                  <button
                    type="button"
                    onClick={() => enterLandscapeFullscreen().catch(() => setLastError('O navegador não permitiu a tela cheia'))}
                    className="inline-flex items-center gap-gutter-sm px-gutter-lg py-gutter-md bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] font-label text-label-lg"
                  >
                    <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                      fullscreen
                    </span>
                    <span>Girar e usar tela cheia</span>
                  </button>
                ) : (
                  !isInstalled && (
                    <p className="max-w-xs font-body text-body-sm text-light-on-surface-variant">
                      Para jogar em tela cheia no iPhone, toque em Compartilhar, depois em "Adicionar à Tela de Início", e
                      abra o jogo por lá.
                    </p>
                  )
                )}
                <button
                  type="button"
                  onClick={() => setBoardMode('2d')}
                  className="px-gutter-md py-gutter-sm border-[1.5px] border-light-on-surface rounded font-label text-label-lg bg-light-surface-container-lowest"
                >
                  Usar o tabuleiro 2D
                </button>
              </div>
              <Suspense fallback={<div className="board-3d" role="status">Carregando o tabuleiro 3D...</div>}>
                <Board3D
                  catalog={catalog}
                  match={match}
                  actingPlayer={actingPlayer}
                  onSendCommand={sendCommand}
                  selectedNodeIndex={selectedNodeIndex}
                  lastDice={lastDice}
                  lastCard={lastCard}
                  viewedCard={viewedCard}
                  onCloseCard={() => setViewedCard(null)}
                  onSelectNode={openNode}
                  onSelectSector={(sec) => {
                    setSelectedNodeIndex(null);
                    setSelectedSector(sec);
                  }}
                  onUnsupported={() => setBoardModeState('2d')}
                />
              </Suspense>
            </>
          ) : (
          <Board1906
            catalog={catalog}
            match={match}
            actingPlayer={actingPlayer}
            selectedNodeIndex={selectedNodeIndex}
            lastDice={lastDice}
            lastCard={lastCard}
            viewedCard={viewedCard}
            onCloseCard={() => setViewedCard(null)}
            onSelectNode={openNode}
            onSelectSector={(sec) => {
              setSelectedNodeIndex(null);
              setSelectedSector(sec);
            }}
            onSendCommand={sendCommand}
          />
          )}

          <ActionPanel
            catalog={catalog}
            match={match}
            events={events}
            connected={connected}
            lastError={lastError}
            controlPlayerId={controlPlayerId}
            actingPlayer={actingPlayer}
            currentUserId={currentUser.id}
            selectedNodeIndex={selectedNodeIndex}
            selectedSector={selectedSector}
            onChangeControlPlayer={setControlPlayerId}
            onFocusNode={(idx) => {
              setSelectedSector(null);
              setSelectedNodeIndex(idx);
            }}
            onSendCommand={sendCommand}
            onStartMatch={handleStartMatch}
            onJoinPlayer={handleJoinPlayer}
            onLeaveRoom={handleLeaveRoom}
            onShowResult={() => setResultOpen(true)}
            onAddBot={() => postRoom('bots')}
            onRemoveBot={(id) => postRoom(`bots/${id}/remove`)}
            currentUserHandle={currentUser.handle}
          />
        </main>
      )}

      {activeMatchId && catalog && currentUser && match?.turn_phase === 'AUCTION_IN_PROGRESS' && match.active_auction && (
        <AuctionDialog
          key={match.active_auction.id}
          catalog={catalog}
          match={match}
          auction={match.active_auction}
          currentUserId={currentUser.id}
          onSendCommand={sendCommand}
        />
      )}

      {celebrating && (
        <CollectiveVictory
          onDone={() => {
            setCelebrating(false);
            setResultOpen(true);
          }}
        />
      )}

      {resultOpen && catalog && currentUser && shownMatchId && match && (
        <ResultDialog
          catalog={catalog}
          match={match}
          currentUserId={currentUser.id}
          onClose={() => setResultOpen(false)}
          onLeave={() => selectMatch(null)}
        />
      )}

      {helpOpen && catalog && (
        <HelpDialog
          catalog={catalog}
          match={activeMatchId ? match : null}
          actingPlayer={actingPlayer}
          currentUserId={currentUser?.id}
          onClose={() => setHelpOpen(false)}
        />
      )}
    </div>
  );
};
