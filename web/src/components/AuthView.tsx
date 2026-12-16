import React, { useState } from 'react';
import { UserAccount } from '../types';

interface AuthViewProps {
  onAuthenticated: (user: UserAccount, token: string) => void;
}

const PAWN_COLORS = [
  { label: 'Terracota', hex: '#9B2F00', dotClass: 'bg-light-primary' },
  { label: 'Jade', hex: '#006A61', dotClass: 'bg-light-secondary' },
  { label: 'Cobalto', hex: '#0051AF', dotClass: 'bg-light-tertiary' },
  { label: 'Âmbar', hex: '#D97706', dotClass: 'bg-accent' },
];

export const AuthView: React.FC<AuthViewProps> = ({ onAuthenticated }) => {
  const [tab, setTab] = useState<'register' | 'login'>('register');

  // Register form state
  const [handle, setHandle] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [pawnColor, setPawnColor] = useState('#9B2F00');

  // Login form state
  const [identifier, setIdentifier] = useState('');
  const [loginPassword, setLoginPassword] = useState('');

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const resp = await fetch('/api/auth/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          handle: handle.trim(),
          email: email.trim(),
          password,
          pawn_color: pawnColor,
        }),
      });
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Falha ao realizar pré-cadastro');
        setLoading(false);
        return;
      }
      onAuthenticated(data.user, data.token);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const resp = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          identifier: identifier.trim(),
          password: loginPassword,
        }),
      });
      const data = await resp.json();
      if (!resp.ok) {
        setError(data?.error || 'Credenciais inválidas');
        setLoading(false);
        return;
      }
      onAuthenticated(data.user, data.token);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <main className="flex-1 w-full max-w-[1600px] mx-auto px-page-margin py-section grid grid-cols-1 lg:grid-cols-12 gap-gutter-xl items-center">
      {/* COLUNA ESQUERDA (7 cols): APRESENTAÇÃO DO JOGO */}
      <section className="lg:col-span-7 flex flex-col gap-gutter-xl">
        <div className="flex flex-col gap-gutter-md">
          <span className="font-mono text-mono-sm text-light-primary uppercase tracking-wider">
            JOGO DE ESTRATÉGIA ECONÔMICA EM TEMPO REAL
          </span>
          <h1 className="font-headline text-display-lg-mobile md:text-display-lg text-light-on-surface text-balance">
            Economia Compartilhada ou Monopólio Digital?
          </h1>
          <p className="font-body text-body-lg text-light-on-surface-variant text-pretty max-w-prose">
            Dispute o controle da energia solar, redes 5G e 6G, cripto, delivery e inteligência artificial do dia a
            dia. Escolha entre construir uma economia colaborativa ou dominar o mercado como um monopólio.
          </p>
        </div>

        {/* 3 Pilares do Jogo */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-gutter-md">
          <article className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col gap-gutter-xs">
            <span className="material-symbols-outlined text-[24px] text-light-secondary" aria-hidden="true">
              balance
            </span>
            <h2 className="font-title text-title-md text-light-on-surface">Dualidade de Regras</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant">
              Jogue no modo Economia Colaborativa (Imposto Único) ou Monopolista Clássico.
            </p>
          </article>

          <article className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col gap-gutter-xs">
            <span className="material-symbols-outlined text-[24px] text-light-primary" aria-hidden="true">
              memory
            </span>
            <h2 className="font-title text-title-md text-light-on-surface">Economia do Dia a Dia</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant">
              Trabalhe e invista em 5G, 6G, Energia Solar, Home Office e IA.
            </p>
          </article>

          <article className="bg-light-surface-container-low border-[1.5px] border-light-on-surface rounded-md p-gutter-lg flex flex-col gap-gutter-xs">
            <span className="material-symbols-outlined text-[24px] text-light-tertiary" aria-hidden="true">
              groups
            </span>
            <h2 className="font-title text-title-md text-light-on-surface">Salas Online</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant">
              Entre na fila aleatória ou convide amigos para uma mesa privada.
            </p>
          </article>
        </div>

        {/* Barra de Telemetria */}
        <div className="flex flex-wrap items-center gap-gutter-lg pt-gutter-sm border-t border-light-outline-variant font-mono text-mono-sm text-light-on-surface-variant">
          <span>2 a 6 jogadores por mesa</span>
          <span>•</span>
          <span>Livro-Razão contábil em tempo real</span>
          <span>•</span>
          <span>Sincronização WebSocket</span>
        </div>
      </section>

      {/* COLUNA DIREITA (5 cols): CARTÃO DE PRÉ-CADASTRO / LOGIN */}
      <section className="lg:col-span-5 bg-light-surface-container-lowest border-[1.5px] border-light-on-surface rounded-md overflow-hidden shadow-[0_4px_0_#1C1B1A]">
        {/* Abas Login / Pré-cadastro */}
        <div
          role="tablist"
          aria-label="Autenticação do jogador"
          className="grid grid-cols-2 border-b-[1.5px] border-light-on-surface bg-light-surface-container-low"
        >
          <button
            role="tab"
            type="button"
            aria-selected={tab === 'register'}
            onClick={() => {
              setTab('register');
              setError(null);
            }}
            className={`flex items-center justify-center gap-gutter-xs py-gutter-md px-gutter-lg border-r-[1.5px] border-light-on-surface font-label transition-colors ${
              tab === 'register'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              person_add
            </span>
            <span className="font-label text-label-lg">Pré-cadastro</span>
          </button>

          <button
            role="tab"
            type="button"
            aria-selected={tab === 'login'}
            onClick={() => {
              setTab('login');
              setError(null);
            }}
            className={`flex items-center justify-center gap-gutter-xs py-gutter-md px-gutter-lg font-label transition-colors ${
              tab === 'login'
                ? 'bg-light-surface-container-lowest text-light-primary'
                : 'text-light-on-surface-variant hover:bg-light-surface-container'
            }`}
          >
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              login
            </span>
            <span className="font-label text-label-lg">Já tenho conta</span>
          </button>
        </div>

        {tab === 'register' ? (
          <div role="tabpanel" className="p-gutter-xl flex flex-col gap-gutter-md">
            <header className="flex flex-col gap-gutter-xs">
              <h2 className="font-headline text-headline-md text-light-on-surface">Crie seu perfil para jogar</h2>
              <p className="font-body text-body-sm text-light-on-surface-variant">
                Após o pré-cadastro, você escolherá entre partida aleatória ou sala por convite.
              </p>
            </header>

            <form className="flex flex-col gap-gutter-md" onSubmit={handleRegister}>
              <label className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">Codinome na Rede *</span>
                <div className="relative flex items-center">
                  <span
                    className="material-symbols-outlined text-[18px] text-light-on-surface-variant absolute left-3 pointer-events-none"
                    aria-hidden="true"
                  >
                    alternate_email
                  </span>
                  <input
                    type="text"
                    required
                    value={handle}
                    onChange={(e) => setHandle(e.target.value)}
                    placeholder="Ex.: Ada_Lovelace"
                    className="w-full pl-10 pr-gutter-md py-gutter-sm bg-light-surface-container-lowest text-light-on-surface placeholder:text-light-on-surface-variant border-[1.5px] border-light-on-surface rounded focus:outline-none focus:ring-2 focus:ring-light-primary focus:border-light-primary font-body text-body-md"
                  />
                </div>
              </label>

              <label className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">E-mail *</span>
                <div className="relative flex items-center">
                  <span
                    className="material-symbols-outlined text-[18px] text-light-on-surface-variant absolute left-3 pointer-events-none"
                    aria-hidden="true"
                  >
                    mail
                  </span>
                  <input
                    type="email"
                    required
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="voce@dominio.com"
                    className="w-full pl-10 pr-gutter-md py-gutter-sm bg-light-surface-container-lowest text-light-on-surface placeholder:text-light-on-surface-variant border-[1.5px] border-light-on-surface rounded focus:outline-none focus:ring-2 focus:ring-light-primary focus:border-light-primary font-body text-body-md"
                  />
                </div>
              </label>

              <label className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">Senha *</span>
                <div className="relative flex items-center">
                  <span
                    className="material-symbols-outlined text-[18px] text-light-on-surface-variant absolute left-3 pointer-events-none"
                    aria-hidden="true"
                  >
                    lock
                  </span>
                  <input
                    type="password"
                    required
                    minLength={4}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="Mínimo 4 caracteres"
                    className="w-full pl-10 pr-gutter-md py-gutter-sm bg-light-surface-container-lowest text-light-on-surface placeholder:text-light-on-surface-variant border-[1.5px] border-light-on-surface rounded focus:outline-none focus:ring-2 focus:ring-light-primary focus:border-light-primary font-body text-body-md"
                  />
                </div>
              </label>

              <div className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">Cor do Peão 3D</span>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-gutter-xs">
                  {PAWN_COLORS.map((opt) => {
                    const selected = pawnColor === opt.hex;
                    return (
                      <button
                        key={opt.hex}
                        type="button"
                        onClick={() => setPawnColor(opt.hex)}
                        className={`p-gutter-xs rounded flex items-center justify-center gap-1 font-label text-label-md text-light-on-surface transition-colors ${
                          selected
                            ? 'bg-light-surface-variant border-2 border-light-primary'
                            : 'bg-light-surface-container-low border border-light-outline-variant hover:border-light-on-surface'
                        }`}
                      >
                        <span className={`w-2.5 h-2.5 rounded-full ${opt.dotClass} border border-light-on-surface`} />
                        <span>{opt.label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>

              {error && (
                <div className="p-gutter-sm bg-light-error-container text-light-on-error-container border border-light-error rounded font-label text-label-md">
                  ⚠ {error}
                </div>
              )}

              <button
                type="submit"
                disabled={loading}
                className="mt-gutter-xs w-full inline-flex items-center justify-center gap-gutter-sm px-gutter-xl py-gutter-md bg-light-primary text-light-on-primary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:bg-light-primary-container font-label text-label-lg disabled:opacity-50"
              >
                <span className="font-label text-label-lg">
                  {loading ? 'Registrando...' : 'Avançar para Seleção de Sala'}
                </span>
                <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                  arrow_forward
                </span>
              </button>
            </form>
          </div>
        ) : (
          <div role="tabpanel" className="p-gutter-xl flex flex-col gap-gutter-md">
            <header className="flex flex-col gap-gutter-xs">
              <h2 className="font-headline text-headline-md text-light-on-surface">Entrar na sua conta</h2>
              <p className="font-body text-body-sm text-light-on-surface-variant">
                Acesse com seu e-mail ou codinome cadastrado para ir direto às salas.
              </p>
            </header>

            <form className="flex flex-col gap-gutter-md" onSubmit={handleLogin}>
              <label className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">E-mail ou Codinome</span>
                <input
                  type="text"
                  required
                  value={identifier}
                  onChange={(e) => setIdentifier(e.target.value)}
                  placeholder="ada@opencommons.org ou Ada_Lovelace"
                  className="w-full px-gutter-md py-gutter-sm bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded focus:outline-none focus:ring-2 focus:ring-light-primary font-body text-body-md"
                />
              </label>

              <label className="flex flex-col gap-gutter-xs">
                <span className="font-label text-label-md text-light-on-surface">Senha</span>
                <input
                  type="password"
                  required
                  value={loginPassword}
                  onChange={(e) => setLoginPassword(e.target.value)}
                  placeholder="••••••••"
                  className="w-full px-gutter-md py-gutter-sm bg-light-surface-container-lowest text-light-on-surface border-[1.5px] border-light-on-surface rounded focus:outline-none focus:ring-2 focus:ring-light-primary font-body text-body-md"
                />
              </label>

              {error && (
                <div className="p-gutter-sm bg-light-error-container text-light-on-error-container border border-light-error rounded font-label text-label-md">
                  ⚠ {error}
                </div>
              )}

              <button
                type="submit"
                disabled={loading}
                className="mt-gutter-xs w-full inline-flex items-center justify-center gap-gutter-sm px-gutter-xl py-gutter-md bg-light-secondary text-light-on-secondary border-[1.5px] border-light-on-surface rounded shadow-[0_2px_0_#1C1B1A] hover:opacity-90 font-label text-label-lg disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-[20px]" aria-hidden="true">
                  login
                </span>
                <span>{loading ? 'Autenticando...' : 'Entrar e Selecionar Sala'}</span>
              </button>
            </form>
          </div>
        )}
      </section>
    </main>
  );
};
