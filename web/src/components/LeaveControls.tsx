import React, { useRef, useState } from 'react';
import { GameCommand, isOut, MatchState } from '../types';

interface LeaveControlsProps {
  match: MatchState;
  currentUserId: string;
  onLeaveRoom: () => void;
  onSendCommand: (cmd: GameCommand) => void;
}

/** "Sair da mesa" na sala de espera e "Desistir da partida" depois que ela começa. */
export const LeaveControls: React.FC<LeaveControlsProps> = ({ match, currentUserId, onLeaveRoom, onSendCommand }) => {
  const ref = useRef<HTMLDialogElement>(null);
  const [chosenId, setChosenId] = useState('');

  const seats = match.players.filter((p) => p.user_id === currentUserId && !isOut(p));
  if (seats.length === 0 || match.status === 'FINISHED') return null;

  const waiting = match.status === 'WAITING';
  const chosen = seats.find((p) => p.id === chosenId) || seats[0];
  const others = match.players.filter((p) => !isOut(p) && p.id !== chosen.id);
  const onlyBots = others.length > 1 && others.every((p) => p.is_bot);
  const georgist = match.game_mode === 'ANTI_MONOPOLIST';
  const label = waiting ? 'Sair da mesa' : 'Desistir da partida';

  const confirm = () => {
    ref.current?.close();
    if (waiting) onLeaveRoom();
    else onSendCommand({ type: 'CMD_RESIGN', player_id: chosen.id });
  };

  return (
    <>
      <button
        type="button"
        onClick={() => ref.current?.showModal()}
        className="w-full inline-flex items-center justify-center gap-1.5 px-gutter-md py-1.5 text-light-error border border-light-error rounded hover:bg-light-error-container font-label text-label-md"
      >
        <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
          {waiting ? 'logout' : 'flag'}
        </span>
        <span>{label}</span>
      </button>

      <dialog ref={ref} aria-labelledby="leave-title" className="app-dialog w-[min(440px,calc(100vw-16px))]">
        <div className="p-gutter-lg flex flex-col gap-gutter-md max-h-[calc(100dvh-24px)] overflow-y-auto">
          <h2 id="leave-title" className="font-headline text-title-lg text-light-on-surface">
            {waiting ? 'Sair da mesa?' : 'Desistir da partida?'}
          </h2>

          {!waiting && seats.length > 1 && (
            <label className="flex flex-col gap-1">
              <span className="font-label text-label-md text-light-on-surface">Quem vai desistir?</span>
              <select
                value={chosen.id}
                onChange={(e) => setChosenId(e.target.value)}
                className="px-gutter-sm py-2 bg-light-surface-container-lowest border border-light-on-surface rounded text-body-md"
              >
                {seats.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.user_name}
                  </option>
                ))}
              </select>
            </label>
          )}

          <div className="flex flex-col gap-1.5 font-body text-body-md text-light-on-surface-variant">
            {waiting ? (
              <p>
                {seats.length > 1
                  ? 'Sua vaga e as dos jogadores locais que você adicionou ficam livres.'
                  : 'Sua vaga fica livre para outra pessoa.'}
              </p>
            ) : (
              <>
                <p>
                  As propriedades de {chosen.user_name} voltam ao Banco e o dinheiro vai para o{' '}
                  {georgist ? 'Tesouro Público' : 'Banco'}. Não dá para voltar a jogar nesta partida, só assistir.
                </p>
                {onlyBots && (
                  <p className="font-semibold text-light-on-surface">
                    Só vão sobrar jogadores virtuais, então a partida será encerrada.
                  </p>
                )}
                {others.length === 1 && (
                  <p className="font-semibold text-light-on-surface">
                    {georgist
                      ? 'Só vai sobrar um jogador, então a mesa será encerrada sem vencedor.'
                      : 'Só vai sobrar um jogador, então ele vence a partida.'}
                  </p>
                )}
              </>
            )}
          </div>

          <div className="flex flex-wrap justify-end gap-gutter-sm">
            <button
              type="button"
              autoFocus
              onClick={() => ref.current?.close()}
              className="px-gutter-md py-gutter-sm border-[1.5px] border-light-on-surface rounded hover:bg-light-surface-container font-label text-label-lg"
            >
              {waiting ? 'Ficar na mesa' : 'Continuar jogando'}
            </button>
            <button
              type="button"
              onClick={confirm}
              className="px-gutter-md py-gutter-sm bg-light-error text-light-on-error border-[1.5px] border-light-on-surface rounded font-label text-label-lg"
            >
              {waiting ? 'Sair da mesa' : 'Desistir'}
            </button>
          </div>
        </div>
      </dialog>
    </>
  );
};
