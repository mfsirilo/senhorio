import * as THREE from 'three';
import { BoardNodeSpec, formatMoneyCents, LaborSectorSpec } from '../types';

const INK = '#1C1B1A';

function canvas(w: number, h: number): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const el = document.createElement('canvas');
  el.width = w;
  el.height = h;
  const ctx = el.getContext('2d')!;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  return [el, ctx];
}

function toTexture(el: HTMLCanvasElement): THREE.CanvasTexture {
  const tex = new THREE.CanvasTexture(el);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

/** Quebra o texto em linhas que caibam em maxWidth. */
function wrap(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string[] {
  const lines: string[] = [];
  for (const word of text.split(' ')) {
    const last = lines[lines.length - 1];
    if (last !== undefined && ctx.measureText(`${last} ${word}`).width <= maxWidth) {
      lines[lines.length - 1] = `${last} ${word}`;
    } else lines.push(word);
  }
  return lines;
}

export function tileTexture(node: BoardNodeSpec): THREE.CanvasTexture {
  const corner = node.index % 10 === 0;
  const w = corner ? 360 : 256;
  const h = 360;
  const [el, ctx] = canvas(w, h);
  ctx.fillStyle = node.type === 'GO_TO_JAIL' ? '#FBE0DC' : '#FFFFFF';
  ctx.fillRect(0, 0, w, h);

  const lot = node.type === 'LAND_LOT';
  if (lot) {
    ctx.fillStyle = node.color_hex;
    ctx.fillRect(0, 0, w, 84);
    ctx.fillStyle = INK;
    ctx.fillRect(0, 84, w, 5);
  }

  // O peão para no meio da casa: preço e nome ficam embaixo dele, sempre à vista
  if (node.icon && !lot) {
    ctx.fillStyle = node.color_hex === '#FDF9F6' ? '#9B2F00' : node.color_hex;
    ctx.font = '400 110px "Material Symbols Outlined"';
    ctx.fillText(node.icon, w / 2, 112);
  }

  ctx.fillStyle = INK;
  ctx.font = '600 40px Outfit, sans-serif';
  const lines = wrap(ctx, node.name_pt, w - 16);
  const top = 328 - (lines.length - 1) * 42;
  lines.forEach((l, i) => ctx.fillText(l, w / 2, top + i * 42, w - 12));

  const price = node.purchasable
    ? formatMoneyCents(node.purchase_price)
    : node.base_rent_or_fee > 0 && !corner
    ? `Taxa ${formatMoneyCents(node.base_rent_or_fee)}`
    : '';
  ctx.font = '700 36px "Space Mono", monospace';
  if (price) ctx.fillText(price, w / 2, top - 46, w - 16);
  return toTexture(el);
}

/** Faixa na cor do dono com o nome dele, usada em cima e na lateral da marca de propriedade. */
export function ownerTexture(name: string, color: string): THREE.CanvasTexture {
  const w = 388;
  const h = 112;
  const [el, ctx] = canvas(w, h);
  ctx.fillStyle = color;
  ctx.fillRect(0, 0, w, h);
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
  ctx.fillStyle = 0.299 * r + 0.587 * g + 0.114 * b > 150 ? INK : '#FFFFFF';
  ctx.font = '600 68px Outfit, sans-serif';
  let text = name;
  // Comprime um pouco antes de cortar
  while (text.length > 1 && ctx.measureText(text).width > (w - 24) * 1.25) text = `${text.replace(/…$/, '').slice(0, -1).trimEnd()}…`;
  ctx.fillText(text, w / 2, h / 2 + 4, w - 24);
  const tex = toTexture(el);
  tex.anisotropy = 8;
  return tex;
}

export function sectorTexture(sector: LaborSectorSpec): THREE.CanvasTexture {
  const [el, ctx] = canvas(1380, 140);
  ctx.fillStyle = sector.purchasable ? '#F5DDB0' : '#A8E8DE';
  ctx.fillRect(0, 0, 1380, 140);
  ctx.strokeStyle = INK;
  ctx.lineWidth = 8;
  ctx.strokeRect(4, 4, 1372, 132);
  ctx.fillStyle = INK;
  ctx.font = '600 58px Outfit, sans-serif';
  ctx.fillText(`${sector.name_pt}  •  Salário ${formatMoneyCents(sector.wages)}`, 690, 74, 1330);
  return toTexture(el);
}

export function textSprite(
  text: string,
  { color, background, height }: { color: string; background: string; height: number }
): THREE.Sprite {
  const font = '600 44px Outfit, sans-serif';
  const [probe, pctx] = canvas(8, 8);
  pctx.font = font;
  const w = Math.ceil(pctx.measureText(text).width) + 44;
  probe.width = 0;
  const [el, ctx] = canvas(w, 68);
  ctx.fillStyle = background;
  ctx.beginPath();
  ctx.roundRect(2, 2, w - 4, 64, 18);
  ctx.fill();
  ctx.lineWidth = 4;
  ctx.strokeStyle = '#FFFFFF';
  ctx.stroke();
  ctx.fillStyle = color;
  ctx.font = font;
  ctx.fillText(text, w / 2, 37);
  const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: toTexture(el), depthTest: false, transparent: true }));
  sprite.scale.set((height * w) / 68, height, 1);
  sprite.renderOrder = 10;
  return sprite;
}

/** Materiais das faces do dado, na ordem +x, -x, +y, -y, +z, -z. Opostos somam 7. */
export function dieMaterials(): THREE.MeshStandardMaterial[] {
  const pips: Record<number, [number, number][]> = {
    1: [[1, 1]],
    2: [[0, 0], [2, 2]],
    3: [[0, 0], [1, 1], [2, 2]],
    4: [[0, 0], [0, 2], [2, 0], [2, 2]],
    5: [[0, 0], [0, 2], [1, 1], [2, 0], [2, 2]],
    6: [[0, 0], [0, 1], [0, 2], [2, 0], [2, 1], [2, 2]],
  };
  return [1, 6, 2, 5, 3, 4].map((value) => {
    const [el, ctx] = canvas(128, 128);
    ctx.fillStyle = '#9B2F00';
    ctx.fillRect(0, 0, 128, 128);
    ctx.fillStyle = '#FFFFFF';
    for (const [x, y] of pips[value]) {
      ctx.beginPath();
      ctx.arc(32 + x * 32, 32 + y * 32, 12, 0, Math.PI * 2);
      ctx.fill();
    }
    return new THREE.MeshStandardMaterial({ map: toTexture(el), roughness: 0.35 });
  });
}

/** Fachada com uma janela por ladrilho, na cor pedida. */
export function buildingMaterial(color: string): THREE.MeshStandardMaterial {
  const [el, ctx] = canvas(64, 64);
  ctx.fillStyle = color;
  ctx.fillRect(0, 0, 64, 64);
  ctx.fillStyle = 'rgba(255,255,255,.75)';
  ctx.fillRect(17, 14, 30, 34);
  ctx.fillStyle = 'rgba(28,27,26,.28)';
  ctx.fillRect(17, 31, 30, 17);
  const tex = toTexture(el);
  tex.wrapS = tex.wrapT = THREE.RepeatWrapping;
  return new THREE.MeshStandardMaterial({ map: tex, roughness: 0.7 });
}
