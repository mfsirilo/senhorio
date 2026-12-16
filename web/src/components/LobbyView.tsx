import React, { useEffect, useState } from 'react';
import { apiPost } from '../session';
import { GameMode, MatchState, MatchSummary, UserAccount } from '../types';

interface LobbyViewProps {
  currentUser: UserAccount;
  onSelectMatch: (matchId: string, myPlayerId?: string) => void;
}

function randomInviteCode(): string {
  const num = Math.floor(1000 + Math.random() * 9000);
  return `SENHORIO-AI-${num}`;
}

export const LobbyView: React.FC<LobbyViewProps> = ({ currentUser, onSelectMatch }) => {
  const [lobbyMode, setLobbyMode] = useState<'random' | 'invite'>('random');
  const [regime, setRegime] = useState<GameMode>('ANTI_MONOPOLIST');
  const [onlineCount, setOnlineCount] = useState<number>(1);
  const [recentMatches, setRecentMatches] = useState<MatchSummary[]>([]);

  // Matchmaking Squad state
  const [searching, setSearching] = useState(false);
  const [queuedMatch, setQueuedMatch] = useState<MatchState | null>(null);
  const [queuedPlayerId, setQueuedPlayerId] = useState<string | undefined>(undefined);

  // Private Invite Room state
  const [privateRoomName, setPrivateRoomName] = useState('Squad Lab IA');
  const [generatedCode, setGeneratedCode] = useState<string>(() => randomInviteCode());
  const [copiedCode, setCopiedCode] = useState(false);
  const [joinCodeInput, setJoinCodeInput] = useState('');

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const refreshStatsAndMatches = async () => {
    try {
      const [sResp, mResp] = await Promise.all([fetch('/api/lobby/stats'), fetch('/api/matches')]);
      if (sResp.ok) {
        const sData = await sResp.json();
        setOnlineCount(Math.max(1, Number(sData.online_operators || 1)));
      }
      if (mResp.ok) {
        const mData = await mResp.json();
        // Sala em que todos saíram antes de começar não interessa a ninguém
        setRecentMatches((mData.matches || []).filter((m: MatchSummary) => m.players_count > 0));
      }
    } catch {
      // ignore transient error
    }
  };

  useEffect(() => {
    refreshStatsAndMatches();
    const timer = window.setInterval(refreshStatsAndMatches, 8000);
    return () => window.clearInterval(timer);
  }, []);

  // Subscribe via WebSocket while waiting inside Matchmaking Squad!
  useEffect(() => {
    if (!queuedMatch) return;
    if (queuedMatch.status === 'IN_PROGRESS') {
      onSelectMatch(queuedMatch.id, queuedPlayerId);
      return;
    }

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${protocol}//${window.location.host}/ws/matches/${queuedMatch.id}`);

    ws.onmessage = (ev) => {
      try {
        const env = JSON.parse(ev.data);
        if (env.match) {
          setQueuedMatch(env.match);
          if (env.match.status === 'IN_PROGRESS') {
            onSelectMatch(env.match.id, queuedPlayerId);
          }
        }
      } catch {
        // ignore
      }
    };

    return () => {
      ws.close();
    };
  }, [queuedMatch?.id, queuedMatch?.status, queuedPlayerId, onSelectMatch]);

  const handleJoinMatchmaking = async () => {
    setSearching(true);
    setError(null);
    try {
      const resp = await apiPost('/api/matchmaking/join', {
        game_mode: regime,
        target_players: 4,
        pawn_color: currentUser.pawn_color,
      });
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Erro ao entrar na fila');
        setSearching(false);
        return;
      }
      const m: MatchState = data.match;
      const pid: string | undefined = data.player?.id;
      setQueuedPlayerId(pid);
      setQueuedMatch(m);
      if (m.status === 'IN_PROGRESS') {
        onSelectMatch(m.id, pid);
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setSearching(false);
    }
  };

  const handleStartQueuedNow = async () => {
    if (!queuedMatch) return;
    setBusy(true);
    try {
      const resp = await apiPost(`/api/matches/${queuedMatch.id}/start`);
      const data = await resp.json();
      if (resp.ok && data.match) {
        onSelectMatch(data.match.id, queuedPlayerId);
      } else {
        setError(data?.error || 'Mínimo de 2 jogadores para iniciar');
      }
    } finally {
      setBusy(false);
    }
  };

  const handleLeaveQueue = async () => {
    if (!queuedMatch) return;
    setBusy(true);
    setError(null);
    try {
      const resp = await apiPost(`/api/matches/${queuedMatch.id}/leave`);
      if (resp.ok) {
        setQueuedMatch(null);
        setQueuedPlayerId(undefined);
      } else {
        const data = await resp.json();
        setError(data?.error || 'Não foi possível sair da fila');
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleAddBotToQueue = async () => {
    if (!queuedMatch) return;
    setBusy(true);
    setError(null);
    try {
      const resp = await apiPost(`/api/matches/${queuedMatch.id}/bots`);
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Não foi possível incluir o jogador virtual');
        return;
      }
      setQueuedMatch(data.match);
      if (data.match.players.length >= (data.match.max_players || 4)) {
        await apiPost(`/api/matches/${queuedMatch.id}/start`);
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleAddLocalGuestToQueue = async () => {
    if (!queuedMatch) return;
    const guestNames = ['Alan_Turing', 'Grace_Hopper', 'Satoshi_Node', 'Linus_Kernel'];
    const existing = new Set(queuedMatch.players.map((p) => p.user_name.toLowerCase()));
    const pick = guestNames.find((n) => !existing.has(n.toLowerCase())) || `Operador_${queuedMatch.players.length + 1}`;

    setBusy(true);
    try {
      const resp = await apiPost(`/api/matches/${queuedMatch.id}/join`, { user_name: pick });
      const data = await resp.json();
      if (resp.ok && data.match) {
        setQueuedMatch(data.match);
        const cap = data.match.max_players || 4;
        if (data.match.players.length >= cap) {
          await apiPost(`/api/matches/${queuedMatch.id}/start`);
        }
      }
    } finally {
      setBusy(false);
    }
  };

  const handleCreatePrivateRoom = async () => {
    setBusy(true);
    setError(null);
    try {
      const resp = await apiPost('/api/matches', {
        name: privateRoomName.trim() || 'Squad Lab IA',
        game_mode: regime,
        invite_code: generatedCode,
        is_private: true,
        max_players: 6,
        player_names: [currentUser.handle],
        creator_color: currentUser.pawn_color,
        auto_start: false,
      });
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Falha ao criar sala privada');
        setGeneratedCode(randomInviteCode());
        return;
      }
      const created: MatchState = data.match;
      onSelectMatch(created.id, created.players[0]?.id);
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleJoinByInviteCode = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!joinCodeInput.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const resp = await apiPost('/api/matches/join-by-code', {
        code: joinCodeInput.trim(),
        pawn_color: currentUser.pawn_color,
      });
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Sala não encontrada para este código');
        return;
      }
      onSelectMatch(data.match.id, data.player?.id);
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const maxSquadSlots = queuedMatch?.max_players || 4;
  const squadPlayers = queuedMatch?.players || [];

  return (
    <main className="flex-1 w-full max-w-[1600px] mx-auto px-page-margin py-gutter-xl flex flex-col gap-gutter-xl">
      {/* Banner de Seleção de Sala */}
      <section className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-xl shadow-[0_2px_0_#1C1B1A] flex flex-col md:flex-row md:items-center md:justify-between gap-gutter-lg">
        <div className="max-w-2xl flex flex-col gap-gutter-xs">
          <span className="font-mono text-mono-sm text-light-primary uppercase tracking-wider">
            SELEÇÃO DE MESA • MATCHMAKING OU CONVITE
          </span>
          <h1 className="font-headline text-headline-lg-mobile md:text-headline-lg text-light-on-surface text-balance">
            Como você quer jogar hoje?
          </h1>
          <p className="font-body text-body-md text-light-on-surface-variant text-pretty">
            Entre na fila global para pareamento automático com jogadores aleatórios ou monte uma sala privada por
            código de convite.
          </p>
        </div>

        <span className="px-gutter-md py-gutter-xs bg-light-secondary-container text-light-on-secondary-container border border-light-secondary rounded-sm font-mono text-mono-sm tabular-nums shrink-0">
          {onlineCount} {onlineCount === 1 ? 'operador online na rede' : 'operadores online na fila'}
        </span>
      </section>

      {error && (
        <div className="p-gutter-md bg-light-error-container text-light-on-error-container border-[1.5px] border-light-error rounded-md font-label text-label-lg">
          ⚠ {error}
        </div>
      )}

      {/* Seleção de Sala em Tela Cheia */}
      <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md overflow-hidden shadow-[0_2px_0_#1C1B1A] flex flex-col">
        {/* Abas de Modo de Sala */}
        <div
          role="tablist"
          aria-label="Modo de formação de sala"
          className="grid grid-cols-2 border-b-[1.5px] border-light-on-surface bg-light-surface-container-low"
        >
          <button
            role="tab"
            type="button"
            aria-selected={lobbyMode === 'random'}
            onClick={() => {
              setLobbyMode('random');
              setError(null);
            }}
            className={`flex items-center justify-center gap-gutter-sm py-gutter-md px-gutter-lg border-r-[1.5px] border-light-on-surface font-label transition-colors ${
              lobbyMode === 'random'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
              shuffle
            </span>
            <span className="font-label text-label-lg">Partida Aleatória (Matchmaking)</span>
          </button>

          <button
            role="tab"
            type="button"
            aria-selected={lobbyMode === 'invite'}
            onClick={() => {
              setLobbyMode('invite');
              setError(null);
            }}
            className={`flex items-center justify-center gap-gutter-sm py-gutter-md px-gutter-lg font-label transition-colors ${
              lobbyMode === 'invite'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
              vpn_key
            </span>
            <span className="font-label text-label-lg">Sala por Convite</span>
          </button>
        </div>

        {lobbyMode === 'random' ? (
          /* PAINEL 1: MATCHMAKING ALEATÓRIO (ESTILO CALL OF DUTY) */
          <div
            role="tabpanel"
            className="p-gutter-xl grid grid-cols-1 lg:grid-cols-12 gap-gutter-xl items-start"
          >
            {/* Configuração da Fila (5 cols) */}
            <div className="lg:col-span-5 flex flex-col gap-gutter-md">
              <div>
                <h2 className="font-headline text-headline-md text-light-on-surface">Fila Rápida</h2>
                <p className="font-body text-body-sm text-light-on-surface-variant">
                  Escolha o regime econômico da mesa para buscar oponentes automaticamente.
                </p>
              </div>

              <div className="flex flex-col gap-gutter-sm">
                <button
                  type="button"
                  onClick={() => setRegime('ANTI_MONOPOLIST')}
                  className={`text-left rounded-md p-gutter-md transition-all ${
                    regime === 'ANTI_MONOPOLIST'
                      ? 'bg-light-secondary-container/40 border-2 border-light-secondary shadow-[0_2px_0_#006A61]'
                      : 'bg-light-surface-container-low border-[1.5px] border-light-outline-variant hover:border-light-on-surface'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 mb-1">
                    <span className="font-title text-title-md text-light-on-surface">Open-Source (Georgista)</span>
                    <span
                      className={`material-symbols-outlined text-[18px] ${
                        regime === 'ANTI_MONOPOLIST' ? 'text-light-secondary' : 'text-light-outline-variant'
                      }`}
                      aria-hidden="true"
                    >
                      {regime === 'ANTI_MONOPOLIST' ? 'check_circle' : 'radio_button_unchecked'}
                    </span>
                  </div>
                  <p className="font-body text-body-sm text-light-on-surface-variant">
                    Meta coletiva de $1.000 e serviços públicos gratuitos.
                  </p>
                </button>

                <button
                  type="button"
                  onClick={() => setRegime('MONOPOLIST')}
                  className={`text-left rounded-md p-gutter-md transition-all ${
                    regime === 'MONOPOLIST'
                      ? 'bg-light-secondary-container/40 border-2 border-light-secondary shadow-[0_2px_0_#006A61]'
                      : 'bg-light-surface-container-low border-[1.5px] border-light-outline-variant hover:border-light-on-surface'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 mb-1">
                    <span className="font-title text-title-md text-light-on-surface">Big Tech (Monopolista)</span>
                    <span
                      className={`material-symbols-outlined text-[18px] ${
                        regime === 'MONOPOLIST' ? 'text-light-secondary' : 'text-light-outline-variant'
                      }`}
                      aria-hidden="true"
                    >
                      {regime === 'MONOPOLIST' ? 'check_circle' : 'radio_button_unchecked'}
                    </span>
                  </div>
                  <p className="font-body text-body-sm text-light-on-surface-variant">
                    Acumulação privada até o último operador solvente.
                  </p>
                </button>
              </div>

              <button
                type="button"
                disabled={searching}
                onClick={handleJoinMatchmaking}
                className="w-full inline-flex items-center justify-center gap-gutter-sm px-gutter-xl py-gutter-md bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:bg-light-primary-container font-label text-label-lg disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                  play_arrow
                </span>
                <span>
                  {searching
                    ? 'Pareando na Fila...'
                    : queuedMatch
                    ? 'Atualizar Fila de Matchmaking'
                    : 'Buscar Partida Aleatória'}
                </span>
              </button>
            </div>

            {/* Lobby Squad (7 cols - Estilo Call of Duty) */}
            <div className="lg:col-span-7 bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col gap-gutter-md">
              <div className="flex items-center justify-between border-b border-light-outline-variant pb-gutter-sm">
                <div className="flex items-center gap-gutter-sm">
                  <span
                    className={`w-2.5 h-2.5 rounded-full ${
                      queuedMatch ? 'bg-light-primary animate-pulse' : 'bg-light-outline'
                    }`}
                    aria-hidden="true"
                  />
                  <span className="font-title text-title-md text-light-on-surface uppercase">
                    {queuedMatch
                      ? `${queuedMatch.name} • AGUARDANDO OPERADORES...`
                      : 'FILA PRONTA • CLIQUE EM BUSCAR PARTIDA'}
                  </span>
                </div>
                <span className="font-mono text-mono-md text-light-primary tabular-nums">
                  {queuedMatch ? `${squadPlayers.length} / ${maxSquadSlots}` : `1 / 4`}
                </span>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-gutter-sm">
                {Array.from({ length: maxSquadSlots }).map((_, idx) => {
                  const slotPlayer = queuedMatch
                    ? squadPlayers[idx]
                    : idx === 0
                    ? {
                        id: 'self-preview',
                        user_name: currentUser.handle,
                        color: currentUser.pawn_color,
                      }
                    : null;

                  if (slotPlayer) {
                    const isSelf = slotPlayer.user_name.toLowerCase() === currentUser.handle.toLowerCase();
                    return (
                      <div
                        key={slotPlayer.id || idx}
                        className={`p-gutter-md bg-light-surface-container-lowest rounded flex items-center justify-between gap-2 ${
                          isSelf ? 'border-[1.5px] border-light-primary' : 'border border-light-on-surface'
                        }`}
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <span
                            className="w-3 h-3 rounded-full shrink-0 border border-light-on-surface"
                            style={{ backgroundColor: slotPlayer.color }}
                          />
                          <div className="min-w-0">
                            <p className="font-title text-body-md font-semibold text-light-on-surface truncate">
                              {slotPlayer.user_name}
                            </p>
                            <p
                              className={`font-mono text-mono-sm ${
                                isSelf ? 'text-light-primary' : 'text-light-secondary'
                              }`}
                            >
                              {isSelf ? 'VOCÊ • PRONTO' : 'is_bot' in slotPlayer && slotPlayer.is_bot ? 'VIRTUAL • PRONTO' : 'CONECTADO • PRONTO'}
                            </p>
                          </div>
                        </div>
                        <span
                          className="material-symbols-outlined text-[18px] text-light-secondary"
                          aria-hidden="true"
                        >
                          check_circle
                        </span>
                      </div>
                    );
                  }

                  return (
                    <div
                      key={`empty-${idx}`}
                      className="p-gutter-md bg-light-surface-container border border-dashed border-light-outline rounded flex items-center justify-between gap-2"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        <span
                          className="material-symbols-outlined text-[18px] text-light-on-surface-variant"
                          aria-hidden="true"
                        >
                          radar
                        </span>
                        <div className="min-w-0">
                          <p className="font-title text-body-md text-light-on-surface-variant">
                            {queuedMatch ? 'Pareando jogador...' : 'Slot disponível'}
                          </p>
                          <p className="font-mono text-mono-sm text-light-on-surface-variant">Ping &lt; 40ms</p>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <p className="font-mono text-mono-sm text-light-on-surface-variant">
                  Início automático ao completar {maxSquadSlots} jogadores na sala.
                </p>

                {queuedMatch && (
                  <div className="flex flex-wrap items-center gap-gutter-sm">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={handleAddLocalGuestToQueue}
                      className="inline-flex items-center gap-1 px-gutter-sm py-1 bg-light-surface-container-lowest border border-light-on-surface rounded-sm font-label text-label-md hover:bg-light-surface-container"
                      title="Adiciona um jogador local para jogar em Mesa Local / Hot-seat"
                    >
                      <span className="material-symbols-outlined text-[16px]">person_add</span>
                      <span>+ Jogador Local</span>
                    </button>

                    <button
                      type="button"
                      disabled={busy}
                      onClick={handleAddBotToQueue}
                      className="inline-flex items-center gap-1 px-gutter-sm py-1 bg-light-surface-container-lowest border border-light-on-surface rounded-sm font-label text-label-md hover:bg-light-surface-container"
                    >
                      <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                        smart_toy
                      </span>
                      <span>+ Jogador Virtual</span>
                    </button>

                    {squadPlayers.length >= 2 && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={handleStartQueuedNow}
                        className="inline-flex items-center gap-1 px-gutter-md py-1 bg-light-secondary text-light-on-secondary border border-light-on-surface rounded-sm font-label text-label-md hover:opacity-90"
                      >
                        <span className="material-symbols-outlined text-[16px]">rocket_launch</span>
                        <span>Iniciar Agora ({squadPlayers.length})</span>
                      </button>
                    )}

                    <button
                      type="button"
                      onClick={() => onSelectMatch(queuedMatch.id, queuedPlayerId)}
                      className="inline-flex items-center gap-1 px-gutter-sm py-1 bg-light-surface-container-lowest border border-light-outline rounded-sm font-label text-label-md hover:border-light-on-surface"
                    >
                      <span>Abrir Sala</span>
                    </button>

                    <button
                      type="button"
                      disabled={busy}
                      onClick={handleLeaveQueue}
                      className="inline-flex items-center gap-1 px-gutter-sm py-1 text-light-error border border-light-error rounded-sm font-label text-label-md hover:bg-light-error-container"
                    >
                      <span>Sair da fila</span>
                    </button>
                  </div>
                )}
              </div>
            </div>
          </div>
        ) : (
          /* PAINEL 2: SALA POR CONVITE */
          <div role="tabpanel" className="p-gutter-xl flex flex-col gap-gutter-lg">
            <div className="flex flex-wrap items-center justify-between gap-gutter-md">
              <div>
                <h2 className="font-headline text-headline-md text-light-on-surface">Sala Fechada por Convite</h2>
                <p className="font-body text-body-sm text-light-on-surface-variant">
                  Crie uma mesa privada e compartilhe o código de convite com sua equipe, ou entre usando um código
                  recebido.
                </p>
              </div>

              <div className="inline-flex rounded border border-light-on-surface overflow-hidden">
                <button
                  type="button"
                  onClick={() => setRegime('ANTI_MONOPOLIST')}
                  className={`px-gutter-md py-1 font-label text-label-md ${
                    regime === 'ANTI_MONOPOLIST'
                      ? 'bg-light-secondary text-light-on-secondary'
                      : 'bg-light-surface-container-lowest text-light-on-surface'
                  }`}
                >
                  Open-Source (Georgista)
                </button>
                <button
                  type="button"
                  onClick={() => setRegime('MONOPOLIST')}
                  className={`px-gutter-md py-1 font-label text-label-md border-l border-light-on-surface ${
                    regime === 'MONOPOLIST'
                      ? 'bg-light-primary text-light-on-primary'
                      : 'bg-light-surface-container-lowest text-light-on-surface'
                  }`}
                >
                  Big Tech (Monopolista)
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-gutter-lg">
              {/* Criar Sala Privada */}
              <div className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col justify-between gap-gutter-md">
                <div className="flex flex-col gap-gutter-sm">
                  <h3 className="font-title text-title-lg text-light-on-surface">Criar Nova Sala Privada</h3>
                  <label className="flex flex-col gap-1">
                    <span className="font-label text-label-md text-light-on-surface">Nome da Sala</span>
                    <input
                      type="text"
                      value={privateRoomName}
                      onChange={(e) => setPrivateRoomName(e.target.value)}
                      className="w-full px-gutter-md py-gutter-xs bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded font-body text-body-md"
                    />
                  </label>
                  <div className="p-gutter-sm bg-light-surface-container-lowest border border-light-outline rounded flex items-center justify-between gap-2">
                    <div>
                      <span className="block font-label text-label-sm text-light-on-surface-variant uppercase">
                        Código de Convite
                      </span>
                      <span className="font-mono text-mono-md text-light-primary">{generatedCode}</span>
                    </div>
                    <button
                      type="button"
                      onClick={() => {
                        navigator.clipboard?.writeText(generatedCode);
                        setCopiedCode(true);
                        window.setTimeout(() => setCopiedCode(false), 1800);
                      }}
                      className="px-2 py-1 bg-light-surface-container border border-light-on-surface rounded-sm font-label text-label-md hover:bg-light-surface-container-high"
                    >
                      {copiedCode ? 'Copiado!' : 'Copiar'}
                    </button>
                  </div>
                </div>
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleCreatePrivateRoom}
                  className="w-full inline-flex items-center justify-center gap-gutter-xs px-gutter-md py-gutter-sm bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:bg-light-primary-container font-label text-label-md disabled:opacity-50"
                >
                  <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                    add_box
                  </span>
                  <span>Abrir Sala Privada</span>
                </button>
              </div>

              {/* Entrar por Convite */}
              <form
                onSubmit={handleJoinByInviteCode}
                className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col justify-between gap-gutter-md"
              >
                <div className="flex flex-col gap-gutter-sm">
                  <h3 className="font-title text-title-lg text-light-on-surface">Entrar com Código de Convite</h3>
                  <label className="flex flex-col gap-1">
                    <span className="font-label text-label-md text-light-on-surface">Código ou Link da Sala</span>
                    <input
                      type="text"
                      required
                      value={joinCodeInput}
                      onChange={(e) => setJoinCodeInput(e.target.value)}
                      placeholder="Ex.: SENHORIO-AI-9482"
                      className="w-full px-gutter-md py-gutter-xs bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded font-mono text-mono-md uppercase"
                    />
                  </label>
                  <p className="font-body text-body-sm text-light-on-surface-variant">
                    Apenas jogadores com o código ou link direto podem ingressar nesta mesa antes do início.
                  </p>
                </div>
                <button
                  type="submit"
                  disabled={busy}
                  className="w-full inline-flex items-center justify-center gap-gutter-xs px-gutter-md py-gutter-sm bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:opacity-90 font-label text-label-md disabled:opacity-50"
                >
                  <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                    login
                  </span>
                  <span>Entrar na Sala Convidada</span>
                </button>
              </form>
            </div>
          </div>
        )}
      </section>

      {/* Mesas Ativas / Recentes para Retorno Rápido */}
      {recentMatches.length > 0 && (
        <section className="bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md p-gutter-lg shadow-[0_2px_0_#1C1B1A] flex flex-col gap-gutter-sm">
          <div className="flex items-center justify-between">
            <h2 className="font-title text-title-md text-light-on-surface">Mesas em Andamento &amp; Recentes</h2>
            <button
              type="button"
              onClick={refreshStatsAndMatches}
              className="px-gutter-sm py-0.5 bg-light-surface-container-low border border-light-outline rounded-sm font-label text-label-sm hover:border-light-on-surface"
            >
              Atualizar
            </button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-gutter-sm">
            {recentMatches.slice(0, 6).map((m) => (
              <div
                key={m.id}
                className="p-gutter-sm bg-light-surface-container-low border border-light-outline-variant rounded flex items-center justify-between gap-2"
              >
                <div className="min-w-0">
                  <p className="font-title text-body-md font-semibold text-light-on-surface truncate">{m.name}</p>
                  <p className="font-mono text-mono-sm text-light-on-surface-variant">
                    {m.game_mode === 'ANTI_MONOPOLIST' ? 'Open-Source' : 'Big Tech'} • {m.players_count} op. • T#
                    {m.current_turn} ({m.status})
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => onSelectMatch(m.id)}
                  className="px-gutter-sm py-1 bg-light-surface-container-lowest border border-light-on-surface rounded-sm font-label text-label-md hover:bg-light-surface-container shrink-0"
                >
                  Abrir
                </button>
              </div>
            ))}
          </div>
        </section>
      )}
    </main>
  );
};
