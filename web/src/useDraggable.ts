import { PointerEvent as ReactPointerEvent, RefObject, useLayoutEffect, useRef } from 'react';

interface Offset {
  x: number;
  y: number;
}

const EDGE = 4; // respiro entre a janela e a borda da tela
const REACHABLE = 64; // altura que sempre fica à vista, para dar para puxar de volta

/** Onde cada tipo de janela foi deixado; vale até recarregar a página. */
const saved = new Map<string, Offset>();

/** Desloca o elemento sem deixá-lo sair da tela. Devolve o deslocamento aplicado. */
function place(el: HTMLElement, want: Offset): Offset {
  el.style.translate = 'none';
  const base = el.getBoundingClientRect();
  const clamp = (v: number, min: number, max: number) => Math.max(min, Math.min(v, Math.max(min, max)));
  const at = {
    x: clamp(want.x, EDGE - base.left, window.innerWidth - EDGE - base.right),
    y: clamp(want.y, EDGE - base.top, window.innerHeight - REACHABLE - base.top),
  };
  el.style.translate = `${at.x}px ${at.y}px`;
  return at;
}

/**
 * Deixa arrastar uma janela pelo cabeçalho. Espalhe o retorno no cabeçalho.
 * `active` diz se a janela está na tela; `onDrop` avisa quando ela é solta.
 */
export function useDraggable(ref: RefObject<HTMLElement | null>, id: string, active = true, onDrop?: (el: HTMLElement) => void) {
  const drag = useRef<{ px: number; py: number; from: Offset } | null>(null);
  const now = useRef<Offset>({ x: 0, y: 0 });

  useLayoutEffect(() => {
    if (!active) return;
    const restore = () => {
      const last = saved.get(id);
      if (last && ref.current) now.current = place(ref.current, last);
    };
    restore();
    window.addEventListener('resize', restore);
    return () => window.removeEventListener('resize', restore);
  }, [active, id]);

  const end = () => {
    if (!drag.current) return;
    drag.current = null;
    if (ref.current) onDrop?.(ref.current);
  };

  return {
    'data-drag-handle': '',
    onPointerDown: (e: ReactPointerEvent<HTMLElement>) => {
      if (e.button !== 0 || (e.target as HTMLElement).closest('button')) return;
      e.currentTarget.setPointerCapture(e.pointerId);
      drag.current = { px: e.clientX, py: e.clientY, from: saved.has(id) ? now.current : { x: 0, y: 0 } };
    },
    onPointerMove: (e: ReactPointerEvent<HTMLElement>) => {
      const d = drag.current;
      if (!d || !ref.current) return;
      now.current = place(ref.current, { x: d.from.x + e.clientX - d.px, y: d.from.y + e.clientY - d.py });
      saved.set(id, now.current);
    },
    onPointerUp: end,
    onPointerCancel: end,
  };
}

export function wasDragged(id: string): boolean {
  return saved.has(id);
}
