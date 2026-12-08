import * as THREE from 'three';

export function applyThemeScene(theme: string, scene: THREE.Scene) {
  document.documentElement.setAttribute('data-theme', theme);
  localStorage.setItem('galaxie-theme', theme);
  const bgMap: Record<string, number> = { light: 0xffffff, dark: 0x0c0d10, bowiz: 0x0b222a, clever: 0x14171d };
  scene.background = new THREE.Color(bgMap[theme] ?? 0x0b222a);
}
