import { existsSync, writeFileSync } from 'node:fs';
import { deflateSync } from 'node:zlib';

const crcTable = new Uint32Array(256);
for (let n = 0; n < 256; n++) {
  let c = n;
  for (let k = 0; k < 8; k++) c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
  crcTable[n] = c >>> 0;
}
function crc32(buf) {
  let c = 0xffffffff;
  for (let i = 0; i < buf.length; i++) c = crcTable[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}
function chunk(type, data) {
  const len = Buffer.alloc(4); len.writeUInt32BE(data.length, 0);
  const t = Buffer.from(type, 'ascii');
  const crc = Buffer.alloc(4); crc.writeUInt32BE(crc32(Buffer.concat([t, data])), 0);
  return Buffer.concat([len, t, data, crc]);
}

function makeIcon(size, outPath) {
  const raw = Buffer.alloc(size * (1 + size * 4));
  const cx = size / 2, cy = size / 2;
  const angle = -24 * Math.PI / 180;
  const cosA = Math.cos(angle), sinA = Math.sin(angle);
  const planetR = size * 0.23;
  const holeR = size * 0.062;
  const a = size * 0.40, b = size * 0.14;
  const satX = cx + a * 0.68 * cosA - b * 0.35 * sinA;
  const satY = cy + a * 0.68 * sinA + b * 0.35 * cosA;
  const satR = size * 0.036;

  for (let y = 0; y < size; y++) {
    const row = y * (1 + size * 4);
    raw[row] = 0;
    for (let x = 0; x < size; x++) {
      const dx = x - cx, dy = y - cy;
      const dist = Math.hypot(dx, dy);

      // Fond dégradé BoWiz
      const tBg = Math.min(1, dist / (size * 0.72));
      let r = 19 + (11 - 19) * tBg;
      let g = 53 + (34 - 53) * tBg;
      let bl = 66 + (42 - 66) * tBg;

      // Coordonnées dans le repère de l'anneau incliné
      const rx = dx * cosA + dy * sinA;
      const ry = -dx * sinA + dy * cosA;
      const ell = Math.hypot(rx / a, ry / b);
      const onRing = Math.abs(ell - 1.0) < 0.085;

      // Arrière de l'anneau (ry < 0)
      if (onRing && ry < 0) { r = 36; g = 168; bl = 158; }

      // Planète / Disque central
      if (dist <= planetR) {
        if (dist <= holeR) {
          r = 11; g = 34; bl = 42;
        } else {
          const grad = (dx + dy + planetR * 2) / (planetR * 4);
          r = 52 + (15 - 52) * grad;
          g = 211 + (118 - 211) * grad;
          bl = 153 + (110 - 153) * grad;
        }
      }

      // Avant de l'anneau (ry >= 0)
      if (onRing && ry >= 0) { r = 45; g = 212; bl = 191; }

      // Satellite en orbite
      if (Math.hypot(x - satX, y - satY) <= satR) { r = 230; g = 244; bl = 241; }

      const idx = row + 1 + x * 4;
      raw[idx] = Math.round(r);
      raw[idx + 1] = Math.round(g);
      raw[idx + 2] = Math.round(bl);
      raw[idx + 3] = 255;
    }
  }

  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0); ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; ihdr[9] = 6;
  const sig = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);
  const png = Buffer.concat([sig, chunk('IHDR', ihdr), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))]);
  writeFileSync(outPath, png);
}

makeIcon(192, 'public/icon-192.png');
makeIcon(512, 'public/icon-512.png');
if (existsSync('../desktop/src-tauri/icons')) {
  makeIcon(1024, '../desktop/src-tauri/icons/app-icon.png');
}
