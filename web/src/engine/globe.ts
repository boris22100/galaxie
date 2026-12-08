import * as THREE from 'three';
import type { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import type { Album } from '../types';

export interface OrbitSceneItem {
  title: string;
  sub: string;
  coverHash?: string;
  onClick: () => void;
}

export interface OrbitNodeItem {
  obj: THREE.Object3D;
  radius: number;
  angle: number;
  speed: number;
  onClick: () => void;
}

export interface GlobeSpriteItem {
  sprite: THREE.Sprite;
  album: Album;
}

export interface GlobeSceneDeps {
  setMode: (m: 'globe' | 'orbit') => void;
  panel: HTMLElement;
  drawer: HTMLElement;
  brandTitle: HTMLElement;
  statusLabel: HTMLElement;
  globeGroup: THREE.Group;
  orbitGroup: THREE.Group;
  setGlobeSprites: (sprites: GlobeSpriteItem[]) => void;
  pushGlobeSprite: (item: GlobeSpriteItem) => void;
  setOrbitNodes: (nodes: OrbitNodeItem[]) => void;
  pushOrbitNode: (node: OrbitNodeItem) => void;
  getCoverTexture: (album: Album, index: number) => THREE.Texture;
  circleAlphaMap: THREE.Texture | null;
  texLoader: THREE.TextureLoader;
  mediaUrl: (path: string) => string;
  fallbackTexture: (title: string, sub: string, bg: string) => THREE.Texture;
  camera: THREE.PerspectiveCamera;
  controls: OrbitControls;
}

export async function showGlobeScene(deps: GlobeSceneDeps) {
  deps.setMode('globe');
  deps.panel.classList.add('hidden');
  deps.drawer.classList.add('hidden');
  deps.orbitGroup.clear();
  deps.setOrbitNodes([]);
  deps.globeGroup.visible = true;
  deps.brandTitle.textContent = 'Galaxie';
  deps.statusLabel.textContent = 'TON UNIVERS MUSICAL';

  const albums: Album[] = await fetch('/api/v1/globe').then(r => r.json()).catch(() => []);
  deps.globeGroup.clear();
  deps.setGlobeSprites([]);

  const N = albums.length;
  const radius = 4.6;
  const phi = Math.PI * (3 - Math.sqrt(5));

  albums.forEach((album, i) => {
    const y = 1 - (i / Math.max(N - 1, 1)) * 2;
    const r = Math.sqrt(Math.max(0, 1 - y * y));
    const theta = phi * i;

    const sprite = new THREE.Sprite(
      new THREE.SpriteMaterial({
        map: deps.getCoverTexture(album, i),
        alphaMap: deps.circleAlphaMap,
        transparent: true,
      }),
    );
    sprite.position.set(Math.cos(theta) * r * radius, y * radius, Math.sin(theta) * r * radius);
    sprite.scale.set(1.45, 1.45, 1);
    sprite.userData = { album };
    deps.globeGroup.add(sprite);
    deps.pushGlobeSprite({ sprite, album });
  });

  deps.camera.position.set(0, 0, 14);
  deps.controls.update();
}

export function showOrbitSceneView(
  deps: GlobeSceneDeps,
  centerLabel: string,
  subLabel: string,
  items: OrbitSceneItem[],
  centerImageHash?: string,
) {
  deps.setMode('orbit');
  deps.panel.classList.add('hidden');
  deps.drawer.classList.add('hidden');
  deps.globeGroup.visible = false;
  deps.orbitGroup.clear();
  deps.setOrbitNodes([]);

  deps.brandTitle.textContent = centerLabel.toUpperCase();
  deps.statusLabel.textContent = subLabel.toUpperCase();

  const centerTex = centerImageHash
    ? Object.assign(deps.texLoader.load(deps.mediaUrl(`/api/v1/covers/${centerImageHash}`)), {
        colorSpace: THREE.SRGBColorSpace,
      })
    : deps.fallbackTexture(centerLabel, `${items.length} éléments`, '#102e39');

  const centerSprite = new THREE.Sprite(
    new THREE.SpriteMaterial({
      map: centerTex,
      alphaMap: deps.circleAlphaMap,
      transparent: true,
    }),
  );
  centerSprite.scale.set(2.4, 2.4, 1);
  deps.orbitGroup.add(centerSprite);

  const count = Math.max(items.length, 1);
  items.forEach((item, idx) => {
    const angle = (idx / count) * Math.PI * 2;
    const orbitRadius = 4.5 + (idx % 2) * 1.4;
    const tex = item.coverHash
      ? Object.assign(deps.texLoader.load(deps.mediaUrl(`/api/v1/covers/${item.coverHash}`)), {
          colorSpace: THREE.SRGBColorSpace,
        })
      : deps.fallbackTexture(item.title, item.sub, '#163d4b');

    const sprite = new THREE.Sprite(
      new THREE.SpriteMaterial({
        map: tex,
        alphaMap: deps.circleAlphaMap,
        transparent: true,
      }),
    );
    sprite.position.set(Math.cos(angle) * orbitRadius, Math.sin(angle) * orbitRadius * 0.65, 0);
    sprite.scale.set(1.5, 1.5, 1);
    deps.orbitGroup.add(sprite);

    deps.pushOrbitNode({
      obj: sprite,
      radius: orbitRadius,
      angle,
      speed: (idx % 2 === 0 ? 1 : -1) * 0.003,
      onClick: item.onClick,
    });
  });

  deps.camera.position.set(0, 0, 14);
  deps.controls.update();
}
