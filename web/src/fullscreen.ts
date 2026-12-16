type LockableOrientation = ScreenOrientation & { lock?: (o: 'landscape') => Promise<void> };

/** Safari do iPhone não oferece tela cheia a páginas: lá o caminho é instalar na Tela de Início. */
export const canFullscreen = Boolean(document.fullscreenEnabled);

export const isInstalled =
  window.matchMedia('(display-mode: standalone), (display-mode: fullscreen)').matches ||
  (navigator as Navigator & { standalone?: boolean }).standalone === true;

/** Maximiza e gira a tela. Só funciona em resposta a um toque, e o giro só é aceito em tela cheia. */
export async function enterLandscapeFullscreen(): Promise<void> {
  if (!document.fullscreenElement) {
    await document.documentElement.requestFullscreen({ navigationUI: 'hide' });
  }
  try {
    await (screen.orientation as LockableOrientation).lock?.('landscape');
  } catch {
    // Sem permissão para girar: a tela fica cheia e a pessoa deita o aparelho
  }
}

/** Sair da tela cheia também solta a trava de orientação. */
export function leaveFullscreen() {
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
}
