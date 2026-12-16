import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { BoardCatalog, BoardNodeSpec, DiceRoll, formatDollars, isOut, LaborSectorSpec, MatchState } from '../types';
import { buildingMaterial, dieMaterials, ownerTexture, sectorTexture, textSprite, tileTexture } from './textures';

const HALF = 5.2; // centro das casas até o centro do tabuleiro
const TILE_TOP = 0.2;
const INK = '#1C1B1A';

interface Callbacks {
  onSelectNode: (index: number) => void;
  onSelectSector: (sector: LaborSectorSpec) => void;
  /** Chamado quando a animação do lançamento e do movimento termina. */
  onSettled: (shown: MatchState) => void;
}

interface Pawn {
  group: THREE.Group;
  position: number;
  balance: number;
}

const ease = (t: number) => t * t * (3 - 2 * t);

/** Centro da casa e ângulo que aponta para fora do tabuleiro. */
function tilePlacement(index: number): { x: number; z: number; rot: number } {
  if (index === 40) return { x: HALF, z: HALF, rot: 0 };
  if (index < 10) return { x: 5 - index, z: HALF, rot: 0 };
  if (index === 10) return { x: -HALF, z: HALF, rot: 0 };
  if (index < 20) return { x: -HALF, z: 15 - index, rot: -Math.PI / 2 };
  if (index === 20) return { x: -HALF, z: -HALF, rot: -Math.PI / 2 };
  if (index < 30) return { x: index - 25, z: -HALF, rot: Math.PI };
  if (index === 30) return { x: HALF, z: -HALF, rot: Math.PI };
  return { x: HALF, z: index - 35, rot: Math.PI / 2 };
}

/** Pseudoaleatório fixo, para a cidade ser igual em todas as telas. */
function seeded(seed: number) {
  return () => {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  };
}

function building(w: number, h: number, d: number, color: string): THREE.Mesh {
  const geo = new THREE.BoxGeometry(w, h, d);
  geo.translate(0, h / 2, 0);
  // Repete a textura de janelas conforme o tamanho (cada ladrilho cobre 0,3 unidade)
  const uv = geo.attributes.uv;
  for (let i = 0; i < uv.count; i++) {
    const face = Math.floor(i / 4);
    const top = face === 2 || face === 3;
    const width = face < 2 ? d : w;
    if (top) uv.setXY(i, 0.02, 0.02);
    else uv.setXY(i, uv.getX(i) * Math.max(1, Math.round(width / 0.3)), uv.getY(i) * Math.max(1, Math.round(h / 0.3)));
  }
  const mesh = new THREE.Mesh(geo, buildingMaterial(color));
  mesh.castShadow = mesh.receiveShadow = true;
  return mesh;
}

export class BoardScene {
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private camera = new THREE.PerspectiveCamera(38, 1, 0.1, 120);
  private controls: OrbitControls;
  private observer: ResizeObserver;
  private frame = 0;
  private disposed = false;
  private dirty = true;
  private coveredRight = 0; // faixa da direita coberta pela carta da propriedade, em pixels
  private heldClose = false; // câmera parada na casa enquanto alguém decide a compra
  private tweens = new Set<{ start: number; ms: number; fn: (t: number) => void; done: () => void }>();

  private tiles = new Map<number, THREE.Mesh>();
  private clickable: THREE.Object3D[] = [];
  private assets = new Map<number, { key: string; group: THREE.Group }>();
  private pawns = new Map<string, Pawn>();
  private dice: THREE.Mesh[] = [];
  private turnRing: THREE.Mesh;
  private selection: THREE.Mesh;
  private vault = new THREE.Group();
  private vaultLevel = -1;

  private jobs: (() => Promise<void>)[] = [];
  private running = false;
  private pendingRolls = 0;
  private seenDice: DiceRoll | null;
  private downAt = { x: 0, y: 0 };
  private reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  followCamera = true;

  constructor(
    private host: HTMLElement,
    private catalog: BoardCatalog,
    initialDice: DiceRoll | null,
    private cb: Callbacks
  ) {
    this.seenDice = initialDice;
    this.renderer = new THREE.WebGLRenderer({ antialias: true });
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    this.renderer.shadowMap.enabled = true;
    this.renderer.domElement.style.cssText = 'display:block;width:100%;height:100%;touch-action:none';
    host.appendChild(this.renderer.domElement);

    this.scene.background = new THREE.Color('#CFE6E8');
    this.scene.fog = new THREE.Fog('#CFE6E8', 26, 60);
    this.scene.add(new THREE.HemisphereLight('#FFFFFF', '#C9B8A6', 2));
    const sun = new THREE.DirectionalLight('#FFF1DC', 2.4);
    sun.position.set(7, 13, 6);
    sun.castShadow = true;
    sun.shadow.mapSize.set(2048, 2048);
    sun.shadow.bias = -0.0005;
    sun.shadow.normalBias = 0.02;
    Object.assign(sun.shadow.camera, { left: -10, right: 10, top: 10, bottom: -10, near: 1, far: 35 });
    this.scene.add(sun);

    this.controls = new OrbitControls(this.camera, this.renderer.domElement);
    this.controls.screenSpacePanning = false; // desliza rente ao tabuleiro
    this.renderer.domElement.tabIndex = 0;
    this.controls.listenToKeyEvents(this.renderer.domElement); // setas do teclado
    this.controls.keyPanSpeed = 24;
    this.setDragMode('rotate');
    this.controls.minDistance = 4;
    this.controls.maxDistance = 30;
    this.controls.maxPolarAngle = 1.35;
    this.controls.addEventListener('change', () => {
      // Não deixa a câmera se perder fora do tabuleiro
      const t = this.controls.target;
      const dx = THREE.MathUtils.clamp(t.x, -HALF, HALF) - t.x;
      const dz = THREE.MathUtils.clamp(t.z, -HALF, HALF) - t.z;
      t.x += dx;
      t.z += dz;
      this.camera.position.x += dx;
      this.camera.position.z += dz;
      this.invalidate();
    });

    this.turnRing = new THREE.Mesh(
      new THREE.TorusGeometry(0.24, 0.035, 8, 32).rotateX(Math.PI / 2),
      new THREE.MeshBasicMaterial({ color: '#FFB300' })
    );
    this.turnRing.visible = false;
    this.selection = new THREE.Mesh(
      new THREE.BoxGeometry(1, 0.05, 1),
      new THREE.MeshBasicMaterial({ color: '#FFB300', transparent: true, opacity: 0.45 })
    );
    this.selection.visible = false;
    this.scene.add(this.turnRing, this.selection, this.vault);

    this.buildBoard();
    this.buildCity();
    this.buildDice();

    this.renderer.domElement.addEventListener('pointerdown', this.onDown);
    this.renderer.domElement.addEventListener('pointerup', this.onUp);
    this.observer = new ResizeObserver(this.resize);
    this.observer.observe(host);
    this.resize();
    const home = this.overview();
    this.camera.position.copy(home.pos);
    this.controls.target.copy(home.target);
    this.controls.update();

    // Os textos são desenhados em canvas: refaz quando as fontes da página chegarem
    Promise.all(
      ['600 20px Outfit', '700 20px "Space Mono"', '400 20px "Material Symbols Outlined"'].map((f) =>
        document.fonts.load(f, 'A')
      )
    ).then(() => !this.disposed && this.paintTiles(), () => undefined);

    this.loop(performance.now());
  }

  // --------------------------------------------------------------- montagem

  private buildBoard() {
    const ground = new THREE.Mesh(
      new THREE.CircleGeometry(60, 48).rotateX(-Math.PI / 2),
      new THREE.MeshStandardMaterial({ color: '#A9CDA4', roughness: 1 })
    );
    ground.position.y = -0.2;
    ground.receiveShadow = true;

    const base = new THREE.Mesh(
      new THREE.BoxGeometry(12.3, 0.3, 12.3),
      new THREE.MeshStandardMaterial({ color: INK, roughness: 0.8 })
    );
    base.position.y = -0.04;
    base.castShadow = base.receiveShadow = true;

    const inner = new THREE.Mesh(
      new THREE.BoxGeometry(9, 0.06, 9),
      new THREE.MeshStandardMaterial({ color: '#E9E1D8', roughness: 0.95 })
    );
    inner.position.y = 0.13;
    inner.receiveShadow = true;
    this.scene.add(ground, base, inner);

    for (const node of this.catalog.nodes) {
      const corner = node.index % 10 === 0;
      const { x, z, rot } = tilePlacement(node.index);
      const side = new THREE.MeshStandardMaterial({ color: '#E5DDD4' });
      const top = new THREE.MeshStandardMaterial({ roughness: 0.85 });
      const mesh = new THREE.Mesh(new THREE.BoxGeometry(corner ? 1.37 : 0.97, 0.12, 1.37), [
        side, side, top, side, side, side,
      ]);
      mesh.position.set(x, TILE_TOP - 0.06, z);
      mesh.rotation.y = rot;
      mesh.receiveShadow = true;
      mesh.userData.node = node;
      this.tiles.set(node.index, mesh);
      this.clickable.push(mesh);
      this.scene.add(mesh);
    }

    const placement = {
      BOTTOM: [0, 4.02, 0],
      LEFT: [-4.02, 0, -Math.PI / 2],
      TOP: [0, -4.02, Math.PI],
      RIGHT: [4.02, 0, Math.PI / 2],
    } as const;
    for (const sector of this.catalog.labor_sectors) {
      const [x, z, rot] = placement[sector.side];
      const mesh = new THREE.Mesh(
        new THREE.BoxGeometry(6.9, 0.06, 0.7),
        new THREE.MeshStandardMaterial({ roughness: 0.85 })
      );
      mesh.position.set(x, 0.18, z);
      mesh.rotation.y = rot;
      mesh.receiveShadow = true;
      mesh.userData.sector = sector;
      this.clickable.push(mesh);
      this.scene.add(mesh);
    }
    this.paintTiles();
  }

  private paintTiles() {
    const aniso = this.renderer.capabilities.getMaxAnisotropy();
    const apply = (mat: THREE.MeshStandardMaterial, tex: THREE.Texture) => {
      mat.map?.dispose();
      tex.anisotropy = aniso;
      mat.map = tex;
      mat.needsUpdate = true;
    };
    for (const mesh of this.tiles.values()) {
      const node = mesh.userData.node as BoardNodeSpec;
      apply((mesh.material as THREE.MeshStandardMaterial[])[2], tileTexture(node));
    }
    for (const obj of this.clickable) {
      const sector = obj.userData.sector as LaborSectorSpec | undefined;
      if (sector) apply((obj as THREE.Mesh).material as THREE.MeshStandardMaterial, sectorTexture(sector));
      const owner = obj.userData.owner as { name: string; color: string } | undefined;
      if (owner) apply(((obj as THREE.Mesh).material as THREE.MeshStandardMaterial[])[2], ownerTexture(owner.name, owner.color));
    }
    this.invalidate();
  }

  /** Cidade decorativa: quatro bairros em volta da praça central, onde caem os dados. */
  private buildCity() {
    const rnd = seeded(1904);
    const palettes = {
      BOTTOM: ['#86D9CC', '#F4D9A8', '#F2B8A0'],
      LEFT: ['#F0A868', '#F6D186', '#E88D67'],
      TOP: ['#8FB8DE', '#B8D4E8', '#7FA6C9'],
      RIGHT: ['#B79CE0', '#8C9EE8', '#D3C1EE'],
    };
    for (let gx = -3; gx <= 3; gx++) {
      for (let gz = -3; gz <= 3; gz++) {
        if (Math.abs(gx) < 2 && Math.abs(gz) < 2) continue;
        const side =
          Math.abs(gx) > Math.abs(gz) ? (gx < 0 ? 'LEFT' : 'RIGHT') : gz < 0 ? 'TOP' : 'BOTTOM';
        const colors = palettes[side];
        // Mais baixo na frente para não esconder a praça
        const max = gz > 0 ? 0.5 : gz === 0 ? 0.9 : 1.5;
        const x = gx * 0.98;
        const z = gz * 0.98;
        if (rnd() < 0.18) {
          this.tree(x - 0.18, z, rnd);
          this.tree(x + 0.2, z + 0.12, rnd);
          continue;
        }
        const b = building(0.46 + rnd() * 0.2, 0.3 + rnd() * max, 0.46 + rnd() * 0.2, colors[Math.floor(rnd() * 3)]);
        b.position.set(x, 0.16, z);
        this.scene.add(b);
      }
    }
    const plaza = new THREE.Mesh(
      new THREE.CylinderGeometry(1.42, 1.42, 0.05, 48),
      new THREE.MeshStandardMaterial({ color: '#86D9CC', roughness: 0.9 })
    );
    plaza.position.y = 0.18;
    plaza.receiveShadow = true;
    this.scene.add(plaza);

    // Árvores ao redor da mesa
    for (let i = 0; i < 46; i++) {
      const a = rnd() * Math.PI * 2;
      const r = 10.5 + rnd() * 12;
      this.tree(Math.cos(a) * r, Math.sin(a) * r, rnd, 2.2, -0.2);
    }
  }

  private treeGeo = new THREE.IcosahedronGeometry(0.16, 1);
  private trunkGeo = new THREE.CylinderGeometry(0.025, 0.035, 0.16, 6);
  private treeMat = new THREE.MeshStandardMaterial({ color: '#4F9A5B', roughness: 1, flatShading: true });
  private trunkMat = new THREE.MeshStandardMaterial({ color: '#7A5640', roughness: 1 });

  private tree(x: number, z: number, rnd: () => number, scale = 1, y = 0.16) {
    const g = new THREE.Group();
    const trunk = new THREE.Mesh(this.trunkGeo, this.trunkMat);
    trunk.position.y = 0.08;
    const crown = new THREE.Mesh(this.treeGeo, this.treeMat);
    crown.position.y = 0.27;
    crown.castShadow = true;
    g.add(trunk, crown);
    g.position.set(x, y, z);
    g.scale.setScalar(scale * (0.8 + rnd() * 0.5));
    this.scene.add(g);
  }

  private buildDice() {
    const geo = new THREE.BoxGeometry(0.42, 0.42, 0.42);
    const mats = dieMaterials();
    for (let i = 0; i < 2; i++) {
      const die = new THREE.Mesh(geo, mats);
      die.castShadow = true;
      die.position.set(i ? 0.35 : -0.35, 0.42, 0.75);
      this.dice.push(die);
      this.scene.add(die);
    }
  }

  // --------------------------------------------------------------- estado

  /** Recebe o estado autoritativo. Lançamentos e movimentos entram em fila e são animados em ordem. */
  update(match: MatchState, dice: DiceRoll | null, selected: number | null) {
    this.showSelection(selected);
    const fresh = dice !== this.seenDice ? dice : null;
    this.seenDice = dice;

    const firstTime = this.pawns.size === 0;
    const canAnimate = !firstTime && !this.reduced && !document.hidden;
    if (fresh) this.pendingRolls++;
    this.jobs.push(async () => {
      if (fresh) this.pendingRolls--;
      // Se já há um lançamento mais novo na fila, mostra só o resultado para não ficar atrasado
      const animate = canAnimate && this.pendingRolls === 0;
      const roller = fresh ? this.pawns.get(fresh.playerId) : undefined;
      let moved = false;
      if (fresh && animate) {
        await this.throwDice(fresh.die1, fresh.die2);
        if (roller && fresh.toPosition) {
          moved = true;
          await this.walk(roller, fresh.toPosition);
        }
      } else if (fresh) {
        this.restDice(fresh.die1, fresh.die2);
      }
      moved = (await this.syncPawns(match, animate)) || moved;
      this.syncAssets(match, animate);
      this.syncVault(match);
      this.invalidate();
      if (fresh || moved) this.cb.onSettled(match);
      const deciding = Boolean(match.pending_asset_index);
      const release = this.heldClose && !deciding;
      this.heldClose = deciding && (this.heldClose || (moved && animate));
      if (((moved && animate) || release) && !deciding) {
        if (this.jobs.length === 0) await this.wait(1100);
        if (this.jobs.length === 0) await this.moveCamera(this.overview(), 900);
      }
    });
    void this.drain();
  }

  private async drain() {
    if (this.running) return;
    this.running = true;
    while (this.jobs.length && !this.disposed) await this.jobs.shift()!();
    this.running = false;
  }

  private async syncPawns(match: MatchState, animate: boolean): Promise<boolean> {
    let moved = false;
    for (const [id, pawn] of this.pawns) {
      // Quem saiu da sala antes do início não faz mais parte da partida
      if (match.players.some((p) => p.id === id)) continue;
      this.scene.remove(pawn.group);
      this.pawns.delete(id);
    }
    for (const p of match.players) {
      let pawn = this.pawns.get(p.id);
      if (!pawn) {
        pawn = { group: this.makePawn(p.color, p.user_name), position: p.position, balance: p.balance };
        this.pawns.set(p.id, pawn);
        this.scene.add(pawn.group);
      }
      pawn.group.visible = !isOut(p);
      if (pawn.position !== p.position) {
        // Mudança que não veio dos dados: prisão, carta, apoio social
        if (animate) {
          moved = true;
          await this.hop(pawn, p.position, 800, 2.2);
        }
        pawn.position = p.position;
      }
      const delta = p.balance - pawn.balance;
      pawn.balance = p.balance;
      if (delta && animate) this.floatText(pawn, delta);
    }
    this.arrangePawns();
    const current = match.players.find((p) => p.turn_order === match.current_player_order);
    const pawn = current && match.status === 'IN_PROGRESS' ? this.pawns.get(current.id) : undefined;
    this.turnRing.visible = Boolean(pawn);
    if (pawn) this.turnRing.position.copy(pawn.group.position).setY(TILE_TOP + 0.03);
    return moved;
  }

  private slot(index: number, order: number, count: number): THREE.Vector3 {
    const { x, z, rot } = tilePlacement(index);
    const local = count === 1 ? [0, -0.12] : [((order % 3) - 1) * 0.28, order < 3 ? -0.2 : 0.08];
    return new THREE.Vector3(local[0], 0, local[1])
      .applyAxisAngle(new THREE.Vector3(0, 1, 0), rot)
      .add(new THREE.Vector3(x, TILE_TOP, z));
  }

  private arrangePawns() {
    const byTile = new Map<number, Pawn[]>();
    for (const p of this.pawns.values()) {
      if (p.group.visible) byTile.set(p.position, [...(byTile.get(p.position) || []), p]);
    }
    for (const [index, list] of byTile) {
      list.forEach((p, i) => p.group.position.copy(this.slot(index, i, list.length)));
    }
  }

  private makePawn(color: string, name: string): THREE.Group {
    const profile = [
      [0, 0], [0.19, 0], [0.19, 0.05], [0.14, 0.09], [0.075, 0.2], [0.065, 0.32], [0.11, 0.35], [0.06, 0.39], [0, 0.39],
    ].map(([x, y]) => new THREE.Vector2(x, y));
    const mat = new THREE.MeshStandardMaterial({ color, roughness: 0.3, metalness: 0.1 });
    const body = new THREE.Mesh(new THREE.LatheGeometry(profile, 28), mat);
    const head = new THREE.Mesh(new THREE.SphereGeometry(0.12, 24, 16), mat);
    head.position.y = 0.48;
    body.castShadow = head.castShadow = true;
    const tag = textSprite(name.slice(0, 12), { color: '#FFFFFF', background: color, height: 0.2 });
    tag.position.y = 0.8;
    const g = new THREE.Group();
    g.add(body, head, tag);
    return g;
  }

  /** Dono, hipoteca e prédios de cada casa; só refaz o que mudou. */
  private syncAssets(match: MatchState, animate: boolean) {
    const players = new Map(match.players.map((p) => [p.id, { name: p.user_name, color: p.color }]));
    for (const a of match.assets) {
      const owner = a.is_publicly_owned
        ? { name: 'Pública', color: '#006A61' }
        : a.owner_player_id
        ? players.get(a.owner_player_id)
        : undefined;
      const key = `${owner?.name}|${owner?.color}|${a.improvements_count}|${a.is_mortgaged}`;
      const old = this.assets.get(a.board_index);
      if (old?.key === key) continue;
      if (old) {
        this.scene.remove(old.group);
        this.clickable = this.clickable.filter((o) => o.parent !== old.group);
        old.group.traverse((o) => {
          if (!(o instanceof THREE.Mesh)) return;
          o.geometry.dispose();
          for (const m of new Set<THREE.MeshStandardMaterial>([o.material].flat())) {
            m.map?.dispose();
            m.dispose();
          }
        });
      }
      const group = new THREE.Group();
      const { x, z, rot } = tilePlacement(a.board_index);
      group.position.set(x, TILE_TOP, z);
      group.rotation.y = rot;
      const tile = this.tiles.get(a.board_index);
      if (tile) (tile.material as THREE.MeshStandardMaterial[])[2].color.set(a.is_mortgaged ? '#9A948E' : '#FFFFFF');
      if (owner) {
        // Fica na beirada, sem passar da altura da casa, para não cobrir o nome da propriedade
        const plain = new THREE.MeshStandardMaterial({ color: owner.color, roughness: 0.5 });
        const named = new THREE.MeshStandardMaterial({ map: ownerTexture(owner.name, owner.color), roughness: 0.5 });
        const flag = new THREE.Mesh(new THREE.BoxGeometry(0.97, 0.28, 0.28), [plain, plain, named, plain, named, plain]);
        flag.position.set(0, -0.14, 0.84);
        flag.castShadow = true;
        flag.userData = { node: tile?.userData.node, owner };
        this.clickable.push(flag);
        group.add(flag);
      }
      const n = a.improvements_count;
      if (n > 0 && tile) {
        const node = tile.userData.node as BoardNodeSpec;
        // Níveis 1 a 4: um prédio por nível. Nível 5: uma torre.
        const count = n === 5 ? 1 : n;
        for (let i = 0; i < count; i++) {
          const b = n === 5 ? building(0.44, 1.35, 0.34, node.color_hex) : building(0.19, 0.3 + i * 0.1, 0.22, node.color_hex);
          b.position.set(n === 5 ? 0 : (i - (count - 1) / 2) * 0.23, 0, -0.5);
          group.add(b);
          if (animate) {
            b.scale.y = 0.01;
            void this.tween(700, (t) => b.scale.setY(Math.max(0.01, ease(t))));
          }
        }
      }
      this.scene.add(group);
      this.assets.set(a.board_index, { key, group });
    }
  }

  /** Pilha de moedas na praça, proporcional ao cofre público. */
  private syncVault(match: MatchState) {
    const level = Math.min(12, Math.ceil(match.treasury.fund_balance_dollars / 25));
    if (level === this.vaultLevel) return;
    this.vaultLevel = level;
    this.vault.clear();
    for (let i = 0; i < level; i++) {
      const coin = new THREE.Mesh(this.coinGeo, this.coinMat);
      coin.position.set(Math.sin(i * 2.1) * 0.02, 0.24 + i * 0.075, -0.75);
      coin.castShadow = true;
      this.vault.add(coin);
    }
  }
  private coinGeo = new THREE.CylinderGeometry(0.26, 0.26, 0.065, 28);
  private coinMat = new THREE.MeshStandardMaterial({ color: '#F0B429', roughness: 0.35, metalness: 0.5 });

  private showSelection(index: number | null) {
    this.selection.visible = index !== null;
    if (index === null) return;
    const { x, z, rot } = tilePlacement(index);
    this.selection.position.set(x, TILE_TOP - 0.005, z);
    this.selection.rotation.y = rot;
    this.selection.scale.set(index % 10 === 0 ? 1.4 : 1, 1, 1.4);
    this.invalidate();
  }

  // --------------------------------------------------------------- animação

  private async throwDice(d1: number, d2: number) {
    await this.moveCamera(
      { pos: new THREE.Vector3(0, 6.2, 5.6), target: new THREE.Vector3(0, 0.2, 0.2) },
      500
    );
    const throws = [d1, d2].map((value, i) => {
      const die = this.dice[i];
      const end = this.faceUp(value, Math.random() * Math.PI * 2);
      const axis = new THREE.Vector3(Math.random() - 0.5, Math.random() - 0.5, Math.random() - 0.5).normalize();
      const from = new THREE.Vector3(i ? 2.6 : 1.9, 3.2, 3.6);
      const to = new THREE.Vector3(i ? 0.5 : -0.35, 0.42, 0.15 + Math.random() * 0.5);
      return this.tween(1150 + i * 130, (t) => {
        const k = 1 - (1 - t) * (1 - t);
        die.position.lerpVectors(from, to, k);
        // Queda seguida de dois quiques menores
        const y = t < 0.45 ? 1 - (t / 0.45) ** 2 : t < 0.75 ? 0.28 * (1 - ((t - 0.6) / 0.15) ** 2) : 0.08 * (1 - ((t - 0.875) / 0.125) ** 2);
        die.position.y = 0.42 + Math.max(0, y) * 2.8;
        die.quaternion.setFromAxisAngle(axis, (1 - k) * 16).multiply(end);
      });
    });
    await Promise.all(throws);
    await this.wait(550);
  }

  private restDice(d1: number, d2: number) {
    [d1, d2].forEach((v, i) => this.dice[i].quaternion.copy(this.faceUp(v, i * 0.6)));
  }

  private faceUp(value: number, yaw: number): THREE.Quaternion {
    // Ordem das faces em dieMaterials(): +x=1, -x=6, +y=2, -y=5, +z=3, -z=4
    const normal = new THREE.Vector3(
      ...({ 1: [1, 0, 0], 6: [-1, 0, 0], 2: [0, 1, 0], 5: [0, -1, 0], 3: [0, 0, 1], 4: [0, 0, -1] }[value] as [number, number, number])
    );
    const up = new THREE.Vector3(0, 1, 0);
    return new THREE.Quaternion()
      .setFromAxisAngle(up, yaw)
      .multiply(new THREE.Quaternion().setFromUnitVectors(normal, up));
  }

  private async walk(pawn: Pawn, to: number) {
    this.turnRing.visible = false;
    await this.moveCamera(this.closeUp(pawn.position), 650);
    while (pawn.position !== to && !this.disposed) {
      await this.hop(pawn, (pawn.position % 40) + 1, 250, 0.4);
    }
  }

  private async hop(pawn: Pawn, to: number, ms: number, height: number) {
    this.turnRing.visible = false;
    const from = pawn.group.position.clone();
    const dest = this.slot(to, 0, 1);
    const cam = this.followCamera ? this.closeUp(to) : null;
    const camFrom = this.camera.position.clone();
    const targetFrom = this.controls.target.clone();
    await this.tween(ms, (t) => {
      pawn.group.position.lerpVectors(from, dest, ease(t));
      pawn.group.position.y = TILE_TOP + Math.sin(t * Math.PI) * height;
      if (cam) {
        this.camera.position.lerpVectors(camFrom, cam.pos, t);
        this.controls.target.lerpVectors(targetFrom, cam.target, t);
      }
    });
    pawn.position = to;
  }

  private floatText(pawn: Pawn, cents: number) {
    const sprite = textSprite(`${cents > 0 ? '+' : ''}${formatDollars(cents / 100)}`, {
      color: '#FFFFFF',
      background: cents > 0 ? '#006A61' : '#B3261E',
      height: 0.34,
    });
    this.scene.add(sprite);
    void this.tween(1700, (t) => {
      sprite.position.copy(pawn.group.position);
      sprite.position.y += 1.1 + t * 0.7;
      sprite.material.opacity = t < 0.7 ? 1 : (1 - t) / 0.3;
    }).then(() => {
      this.scene.remove(sprite);
      sprite.material.map?.dispose();
      sprite.material.dispose();
    });
  }

  // --------------------------------------------------------------- câmera

  private overview() {
    // Afasta em telas estreitas para o tabuleiro caber na largura
    const k = Math.max(1, 1.25 / this.camera.aspect);
    return { pos: new THREE.Vector3(0, 13.8 * k, 11.6 * k), target: new THREE.Vector3(0, 0, 0.95) };
  }

  private closeUp(index: number) {
    const { x, z, rot } = tilePlacement(index);
    const out = new THREE.Vector3(Math.sin(rot), 0, Math.cos(rot));
    const at = new THREE.Vector3(x, 0, z);
    return {
      pos: at.clone().addScaledVector(out, 3.8).setY(3.15),
      target: at.clone().addScaledVector(out, -0.7).setY(0.4),
    };
  }

  /** O que arrastar com um dedo ou com o botão esquerdo faz. O botão direito faz o contrário. */
  setDragMode(mode: 'rotate' | 'move') {
    const move = mode === 'move';
    this.controls.mouseButtons.LEFT = move ? THREE.MOUSE.PAN : THREE.MOUSE.ROTATE;
    this.controls.mouseButtons.RIGHT = move ? THREE.MOUSE.ROTATE : THREE.MOUSE.PAN;
    this.controls.touches.ONE = move ? THREE.TOUCH.PAN : THREE.TOUCH.ROTATE;
    this.controls.touches.TWO = move ? THREE.TOUCH.DOLLY_ROTATE : THREE.TOUCH.DOLLY_PAN;
  }

  resetCamera() {
    void this.moveCamera(this.overview(), 600, true);
  }

  private async moveCamera(to: { pos: THREE.Vector3; target: THREE.Vector3 }, ms: number, force = false) {
    if (!this.followCamera && !force) return;
    const pos = this.camera.position.clone();
    const target = this.controls.target.clone();
    await this.tween(ms, (t) => {
      this.camera.position.lerpVectors(pos, to.pos, ease(t));
      this.controls.target.lerpVectors(target, to.target, ease(t));
    });
  }

  // --------------------------------------------------------------- infraestrutura

  private tween(ms: number, fn: (t: number) => void): Promise<void> {
    if (this.disposed) return Promise.resolve();
    return new Promise((done) => this.tweens.add({ start: performance.now(), ms, fn, done }));
  }

  private wait(ms: number) {
    return this.tween(ms, () => undefined);
  }

  private invalidate = () => {
    this.dirty = true;
  };

  private loop = (now: number) => {
    if (this.disposed) return;
    this.frame = requestAnimationFrame(this.loop);
    if (this.tweens.size) {
      for (const tw of [...this.tweens]) {
        const t = Math.min(1, Math.max(0, (now - tw.start) / tw.ms));
        tw.fn(t);
        if (t === 1) {
          this.tweens.delete(tw);
          tw.done();
        }
      }
      this.controls.update();
      this.dirty = true;
    }
    // Parado não desenha: poupa bateria
    if (this.dirty) {
      this.dirty = false;
      this.renderer.render(this.scene, this.camera);
    }
  };

  private resize = () => {
    const { clientWidth: w, clientHeight: h } = this.host;
    if (!w || !h) return;
    this.renderer.setSize(w, h, false);
    this.camera.aspect = w / h;
    // Centraliza a cena na parte que a carta deixa livre; em tela estreita a carta cobre tudo e não há o que deslocar
    if (this.coveredRight && w - this.coveredRight > 300) {
      this.camera.setViewOffset(w, h, this.coveredRight / 2, 0, w, h);
    } else {
      this.camera.clearViewOffset();
    }
    this.camera.updateProjectionMatrix();
    this.invalidate();
  };

  setCoveredRight(px: number) {
    if (px === this.coveredRight) return;
    this.coveredRight = px;
    this.resize();
  }

  private onDown = (e: PointerEvent) => {
    this.downAt = { x: e.clientX, y: e.clientY };
    this.renderer.domElement.focus({ preventScroll: true });
  };

  private onUp = (e: PointerEvent) => {
    if (Math.hypot(e.clientX - this.downAt.x, e.clientY - this.downAt.y) > 6) return; // arrastou a câmera
    const r = this.renderer.domElement.getBoundingClientRect();
    const ray = new THREE.Raycaster();
    ray.setFromCamera(
      new THREE.Vector2(((e.clientX - r.left) / r.width) * 2 - 1, 1 - ((e.clientY - r.top) / r.height) * 2),
      this.camera
    );
    const hit = ray.intersectObjects(this.clickable, false)[0]?.object.userData;
    if (hit?.node) this.cb.onSelectNode(hit.node.index);
    if (hit?.sector) this.cb.onSelectSector(hit.sector);
  };

  dispose() {
    this.disposed = true;
    cancelAnimationFrame(this.frame);
    for (const tw of this.tweens) tw.done();
    this.tweens.clear();
    this.observer.disconnect();
    this.controls.dispose();
    this.scene.traverse((o) => {
      if (!(o instanceof THREE.Mesh || o instanceof THREE.Sprite)) return;
      o.geometry.dispose();
      for (const m of [o.material].flat()) {
        (m as THREE.MeshStandardMaterial).map?.dispose();
        m.dispose();
      }
    });
    this.renderer.dispose();
    this.renderer.domElement.remove();
  }
}
