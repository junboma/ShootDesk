import fs from 'node:fs';
import { deflateSync } from 'node:zlib';

// Small original lens mark. PNG encoder uses only Node's standard library.
function crc32(buffer) {
  let crc = 0xffffffff;
  for (const byte of buffer) {
    crc ^= byte;
    for (let i = 0; i < 8; i++) crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
  }
  return (crc ^ 0xffffffff) >>> 0;
}
function chunk(kind, bytes) {
  const type = Buffer.from(kind), size = Buffer.alloc(4), check = Buffer.alloc(4);
  size.writeUInt32BE(bytes.length); check.writeUInt32BE(crc32(Buffer.concat([type, bytes])));
  return Buffer.concat([size, type, bytes, check]);
}
function icon(size) {
  const pixels = Buffer.alloc((size * 4 + 1) * size);
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) {
    const nx = (x + 0.5) / size, ny = (y + 0.5) / size;
    const radius = Math.hypot(nx - .5, ny - .5);
    const rx = Math.max(.19 - nx, nx - .81, 0), ry = Math.max(.19 - ny, ny - .81, 0);
    const inside = Math.hypot(rx, ry) < .17;
    let rgb = [23, 126, 117];
    if (radius > .285 && radius < .32 || radius > .205 && radius < .222) rgb = [245, 252, 242];
    if (Math.hypot(nx - .44, ny - .41) < .065) rgb = [176, 215, 191];
    if (Math.hypot(nx - .76, ny - .24) < .035) rgb = [233, 215, 161];
    const offset = y * (size * 4 + 1) + 1 + x * 4;
    pixels.set([...rgb, inside ? 255 : 0], offset);
  }
  const header = Buffer.alloc(13); header.writeUInt32BE(size); header.writeUInt32BE(size, 4); header[8] = 8; header[9] = 6;
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', header), chunk('IDAT', deflateSync(pixels)), chunk('IEND', Buffer.alloc(0))]);
}
for (const [size, names] of [[64, ['../package/ICON.PNG', '../package/app/ui/images/icon_64.png']], [256, ['../package/ICON_256.PNG', '../package/app/ui/images/icon_256.png']]]) {
  const image = icon(size);
  for (const name of names) fs.writeFileSync(new URL(name, import.meta.url), image);
}
