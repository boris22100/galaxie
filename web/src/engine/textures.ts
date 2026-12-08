import * as THREE from 'three';
import type { Album } from '../types';
import { mediaUrl } from '../remote';

export const texLoader = new THREE.TextureLoader();

export function createCircleAlphaMap(): THREE.CanvasTexture {
  const c = document.createElement('canvas');
  c.width = 256; c.height = 256;
  const ctx = c.getContext('2d')!;
  ctx.fillStyle = '#000000';
  ctx.fillRect(0, 0, 256, 256);
  ctx.beginPath();
  ctx.arc(128, 128, 122, 0, Math.PI * 2);
  ctx.fillStyle = '#ffffff';
  ctx.fill();
  return new THREE.CanvasTexture(c);
}

export function fallbackTexture(title: string, sub: string, bg = '#133542'): THREE.CanvasTexture {
  const c = document.createElement('canvas');
  c.width = 256; c.height = 256;
  const ctx = c.getContext('2d')!;
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, 256, 256);
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillStyle = '#ffffff';
  ctx.font = 'bold 20px monospace';
  ctx.fillText(title.slice(0, 16), 128, 114);
  ctx.font = '14px monospace';
  ctx.fillStyle = 'rgba(255,255,255,0.82)';
  ctx.fillText(sub.slice(0, 20), 128, 146);
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

export function getCoverTexture(album: Album, idx: number): THREE.Texture {
  const palette = ['#133542', '#1d4452', '#0f766e', '#115e59', '#1e3a5f', '#155e75'];
  const hash = album.cover_hash || album.artist_image_hash;
  if (hash) {
    const tex = texLoader.load(mediaUrl(`/api/v1/covers/${hash}`));
    tex.colorSpace = THREE.SRGBColorSpace;
    return tex;
  }
  return fallbackTexture(album.title, album.artist, palette[idx % palette.length]);
}
