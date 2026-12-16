import { useCallback, useEffect, useRef, useState } from 'react';
import { apiPost, getToken } from '../session';
import { ActionCardDraw, DiceRoll, GameCommand, GameEvent, MatchState } from '../types';

interface WsEnvelope {
  kind: 'INITIAL_SNAPSHOT' | 'STATE_UPDATE' | 'COMMAND_ERROR' | 'PONG';
  match?: MatchState;
  events?: GameEvent[];
  error?: string;
  command?: string;
}

export function useMatchSocket(matchId: string | null) {
  const [match, setMatch] = useState<MatchState | null>(null);
  const [events, setEvents] = useState<GameEvent[]>([]);
  const [connected, setConnected] = useState(false);
  const [lastError, setLastError] = useState<string | null>(null);
  const [lastDice, setLastDice] = useState<DiceRoll | null>(null);
  const [lastCard, setLastCard] = useState<ActionCardDraw | null>(null);

  const wsRef = useRef<WebSocket | null>(null);

  const clearError = useCallback(() => setLastError(null), []);

  const applyIncomingEvents = useCallback((incoming: GameEvent[]) => {
    if (!incoming || incoming.length === 0) return;
    setEvents((prev) => {
      const existingSeqs = new Set(prev.map((e) => e.sequence_id).filter(Boolean));
      const fresh = incoming.filter((e) => !e.sequence_id || !existingSeqs.has(e.sequence_id));
      return [...prev, ...fresh].slice(-120);
    });
    for (const ev of incoming) {
      if (ev.type === 'EVT_DICE_ROLLED' && typeof ev.payload?.die1 === 'number') {
        setLastDice({
          die1: Number(ev.payload.die1),
          die2: Number(ev.payload.die2),
          sum: Number(ev.payload.sum),
          playerId: String(ev.payload.player_id || ''),
          playerName: String(ev.payload.player_name || ''),
          toPosition: ev.payload.to_position ? Number(ev.payload.to_position) : undefined,
        });
      }
      if (ev.type === 'EVT_CARD_DRAWN' && ev.payload?.card_text) {
        setLastCard({
          id: String(ev.payload.card_id || ''),
          text: String(ev.payload.card_text || ''),
          playerName: String(ev.payload.player_name || ''),
        });
      }
    }
  }, []);

  const fetchSnapshotHttp = useCallback(async (id: string) => {
    try {
      const [mResp, eResp] = await Promise.all([
        fetch(`/api/matches/${id}`),
        fetch(`/api/matches/${id}/events`),
      ]);
      if (mResp.ok) {
        const mData = await mResp.json();
        if (mData?.match) {
          setMatch((prev) => (!prev || mData.match.version >= prev.version ? mData.match : prev));
        }
      }
      if (eResp.ok) {
        const eData = await eResp.json();
        if (eData?.events) {
          setEvents(eData.events.slice(-120));
        }
      }
    } catch {
      // ignore transient network error while server restarts
    }
  }, []);

  useEffect(() => {
    if (!matchId) {
      setMatch(null);
      setEvents([]);
      setConnected(false);
      return;
    }

    let cancelled = false;
    let reconnectTimer: number | null = null;
    let pingTimer: number | null = null;
    let fallbackPollTimer: number | null = null;
    let attempt = 0;

    fetchSnapshotHttp(matchId);

    const connectWs = () => {
      if (cancelled) return;

      const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      const wsUrl = `${protocol}//${window.location.host}/ws/matches/${matchId}`;
      const ws = new WebSocket(wsUrl);
      wsRef.current = ws;

      ws.onopen = () => {
        if (cancelled) {
          ws.close();
          return;
        }
        attempt = 0;
        ws.send(JSON.stringify({ type: 'AUTH', token: getToken() || '' }));
        setConnected(true);
        // Refresh full event history on (re)connect
        fetchSnapshotHttp(matchId);

        if (pingTimer) window.clearInterval(pingTimer);
        pingTimer = window.setInterval(() => {
          if (ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'PING' }));
          }
        }, 18000);
      };

      ws.onmessage = (msg) => {
        if (cancelled) return;
        try {
          const env: WsEnvelope = JSON.parse(msg.data);
          if (env.kind === 'PONG') {
            return;
          }
          if (env.kind === 'COMMAND_ERROR') {
            setLastError(env.error || 'Erro ao executar comando');
            return;
          }
          if (env.match) {
            setMatch(env.match);
            setLastError(null);
          }
          if (env.events && env.events.length > 0) {
            applyIncomingEvents(env.events);
          }
        } catch {
          // ignore malformed frame
        }
      };

      ws.onerror = () => {
        ws.close();
      };

      ws.onclose = () => {
        if (pingTimer) {
          window.clearInterval(pingTimer);
          pingTimer = null;
        }
        if (cancelled) return;
        setConnected(false);
        const delay = Math.min(3000, 400 * Math.pow(1.6, attempt));
        attempt += 1;
        reconnectTimer = window.setTimeout(connectWs, delay);
      };
    };

    connectWs();

    // Safety net: while disconnected OR when browser tab regains focus, keep state fresh
    fallbackPollTimer = window.setInterval(() => {
      if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
        fetchSnapshotHttp(matchId);
      }
    }, 1500);

    const handleVisibility = () => {
      if (document.visibilityState === 'visible') {
        fetchSnapshotHttp(matchId);
        if (!wsRef.current || wsRef.current.readyState === WebSocket.CLOSED) {
          if (reconnectTimer) window.clearTimeout(reconnectTimer);
          connectWs();
        }
      }
    };
    document.addEventListener('visibilitychange', handleVisibility);
    window.addEventListener('focus', handleVisibility);

    return () => {
      cancelled = true;
      if (reconnectTimer) window.clearTimeout(reconnectTimer);
      if (pingTimer) window.clearInterval(pingTimer);
      if (fallbackPollTimer) window.clearInterval(fallbackPollTimer);
      document.removeEventListener('visibilitychange', handleVisibility);
      window.removeEventListener('focus', handleVisibility);
      if (wsRef.current) {
        wsRef.current.close();
        wsRef.current = null;
      }
    };
  }, [matchId, applyIncomingEvents, fetchSnapshotHttp]);

  const sendCommand = useCallback(
    async (cmd: GameCommand) => {
      if (!matchId) return;
      setLastError(null);
      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.send(JSON.stringify(cmd));
        return;
      }
      // HTTP fallback (still goes through Actor on backend, broadcasting to all WS tabs!)
      const resp = await apiPost(`/api/matches/${matchId}/commands`, cmd);
      const data = await resp.json();
      if (!resp.ok) {
        setLastError(data?.error || 'Falha ao enviar comando');
        // Refresh snapshot so local tab never stays on stale turn state
        fetchSnapshotHttp(matchId);
        return;
      }
      if (data.match) setMatch(data.match);
      if (data.events) applyIncomingEvents(data.events);
    },
    [matchId, applyIncomingEvents, fetchSnapshotHttp]
  );

  return {
    match,
    setMatch,
    events,
    connected,
    lastError,
    setLastError,
    clearError,
    lastDice,
    lastCard,
    setLastCard,
    sendCommand,
  };
}
