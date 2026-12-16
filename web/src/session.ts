import { isOut, MatchState, Player, UserAccount } from './types';

const TOKEN_KEY = 'senhorio_auth_token';
const USER_KEY = 'senhorio_auth_user';

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function loadSessionUser(): UserAccount | null {
  try {
    const raw = localStorage.getItem(USER_KEY);
    return raw && getToken() ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export function saveSession(user: UserAccount, token?: string) {
  if (token) localStorage.setItem(TOKEN_KEY, token);
  localStorage.setItem(USER_KEY, JSON.stringify(user));
}

export function clearSession() {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(USER_KEY);
}

/** POST autenticado com a sessão atual. */
export function apiPost(path: string, body?: unknown): Promise<Response> {
  return fetch(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${getToken() || ''}`,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

/**
 * Peão que esta conta está operando agora. Em 'AUTO' segue o turno enquanto ele for de um
 * peão da conta; senão, fica no primeiro peão dela. Retorna null para quem só assiste,
 * inclusive quem faliu ou desistiu.
 */
export function resolveActingPlayer(
  match: MatchState,
  controlPlayerId: string,
  userId: string | undefined
): Player | null {
  const mine = match.players.filter((p) => userId && p.user_id === userId && !isOut(p));
  return (
    mine.find((p) => p.id === controlPlayerId) ||
    mine.find((p) => p.turn_order === match.current_player_order) ||
    mine[0] ||
    null
  );
}
