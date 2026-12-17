import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useDraggable } from '../useDraggable';
import { helpTopics, whatNow } from '../help';
import { BoardCatalog, MatchState, Player } from '../types';

interface HelpDialogProps {
  catalog: BoardCatalog;
  match: MatchState | null;
  actingPlayer: Player | null;
  currentUserId: string | undefined;
  onClose: () => void;
}

const normalize = (s: string) =>
  s
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase();

export const HelpDialog: React.FC<HelpDialogProps> = ({ catalog, match, actingPlayer, currentUserId, onClose }) => {
  const ref = useRef<HTMLDialogElement>(null);
  const handle = useDraggable(ref, 'help');
  const [query, setQuery] = useState('');

  useEffect(() => {
    ref.current?.showModal();
  }, []);

  const now = whatNow(catalog, match, actingPlayer, currentUserId);
  const mode = match?.game_mode ?? null;
  const topics = useMemo(() => helpTopics(catalog, mode), [catalog, mode]);

  const words = normalize(query).split(/\s+/).filter(Boolean);
  const found = topics.filter((t) => {
    const text = normalize([t.section, t.question, ...t.answer].join(' '));
    return words.every((w) => text.includes(w));
  });
  const sections = [...new Set(found.map((t) => t.section))];

  return (
    <dialog
      ref={ref}
      aria-labelledby="help-title"
      onClose={onClose}
      onClick={(e) => e.target === ref.current && ref.current?.close()}
      className="app-dialog w-[min(640px,calc(100vw-16px))]"
    >
      <div className="flex flex-col max-h-[calc(100dvh-24px)]">
        <header
          {...handle}
          className="flex items-center justify-between gap-2 px-gutter-lg py-gutter-sm border-b-[1.5px] border-light-on-surface">
          <h2 id="help-title" className="font-headline text-title-lg text-light-on-surface">
            Ajuda
          </h2>
          <button
            type="button"
            aria-label="Fechar ajuda"
            onClick={() => ref.current?.close()}
            className="w-10 h-10 inline-flex items-center justify-center rounded hover:bg-light-surface-container"
          >
            <span className="material-symbols-outlined text-[22px]" aria-hidden="true">
              close
            </span>
          </button>
        </header>

        <div className="overflow-y-auto overscroll-contain p-gutter-lg flex flex-col gap-gutter-lg">
          <section className="p-gutter-md bg-light-secondary-container/50 border-[1.5px] border-light-secondary rounded">
            <p className="font-label text-label-md text-light-on-surface-variant">O que faço agora?</p>
            <h3 className="font-title text-title-md text-light-on-surface">{now.title}</h3>
            <ul className="mt-1 pl-5 list-disc flex flex-col gap-1 font-body text-body-md text-light-on-surface">
              {now.steps.map((s) => (
                <li key={s}>{s}</li>
              ))}
            </ul>
          </section>

          <label className="flex flex-col gap-1">
            <span className="font-label text-label-md text-light-on-surface">Procurar nas regras</span>
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Ex.: hipoteca, leilão, desistir"
              className="px-gutter-sm py-2 bg-light-surface-container-lowest border border-light-on-surface rounded text-body-md"
            />
          </label>

          {sections.map((section) => (
            <section key={section} className="flex flex-col gap-1">
              <h3 className="font-title text-title-md text-light-primary">{section}</h3>
              {found
                .filter((t) => t.section === section)
                .map((t) => (
                  <details
                    key={t.question + words.join(' ')}
                    open={words.length > 0 && found.length <= 3}
                    className="border border-light-outline-variant rounded bg-light-surface-container-lowest"
                  >
                    <summary className="cursor-pointer px-gutter-sm py-2 font-label text-label-lg text-light-on-surface">
                      {t.question}
                    </summary>
                    <div className="px-gutter-sm pb-gutter-sm flex flex-col gap-1.5 font-body text-body-md text-light-on-surface-variant">
                      {t.answer.map((a) => (
                        <p key={a}>{a}</p>
                      ))}
                    </div>
                  </details>
                ))}
            </section>
          ))}
          {found.length === 0 && (
            <p role="status" className="font-body text-body-md text-light-on-surface-variant">
              Nada encontrado para “{query.trim()}”. Tente outra palavra.
            </p>
          )}
        </div>
      </div>
    </dialog>
  );
};
