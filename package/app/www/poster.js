const SERIF = '"Songti SC", "STSong", "SimSun", "Noto Serif CJK SC", serif';
const LATIN = '"Bodoni MT", "Times New Roman", serif';
const INK = '#554e43', MUTED = '#827869', LINE = '#b9ae9c';
const price = cents => (cents / 100).toFixed(2).replace(/\.00$/, '');
const duration = minutes => minutes % 60 === 0 ? `${minutes / 60} 小时` : `${minutes} 分钟`;

function wrap(g, value, width, font) {
  g.font = font;
  const lines = [];
  for (const paragraph of String(value || '').split('\n')) {
    let line = '';
    for (const char of paragraph) {
      if (line && g.measureText(line + char).width > width) { lines.push(line); line = char; }
      else line += char;
    }
    lines.push(line);
  }
  return lines;
}
function tracked(g, value, x, y, font, spacing, color = INK) {
  g.font = font; g.fillStyle = color; g.textAlign = 'left';
  const chars = [...value], width = chars.reduce((sum, c) => sum + g.measureText(c).width, 0) + Math.max(0, chars.length - 1) * spacing;
  let left = x - width / 2;
  for (const c of chars) { g.fillText(c, left, y); left += g.measureText(c).width + spacing; }
}
function rule(g, x, y, width, alpha = 1) {
  g.save(); g.globalAlpha = alpha; g.strokeStyle = LINE; g.lineWidth = 1; g.beginPath(); g.moveTo(x, y); g.lineTo(x + width, y); g.stroke(); g.restore();
}
function paper(g, width, height) {
  const gradient = g.createRadialGradient(width * .45, height * .35, 30, width * .5, height * .45, height * .85);
  gradient.addColorStop(0, '#faf7ee'); gradient.addColorStop(.65, '#f4eee2'); gradient.addColorStop(1, '#eae0ce');
  g.fillStyle = gradient; g.fillRect(0, 0, width, height);
  const grain = document.createElement('canvas'); grain.width = 256; grain.height = 256;
  const cg = grain.getContext('2d'), data = cg.createImageData(256, 256);
  let seed = 271828;
  for (let i = 0; i < data.data.length; i += 4) {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    const v = seed % 2 ? 255 : 88;
    data.data[i] = v; data.data[i + 1] = v; data.data[i + 2] = v; data.data[i + 3] = (seed >>> 24) % 13;
  }
  cg.putImageData(data, 0, 0); g.fillStyle = g.createPattern(grain, 'repeat'); g.fillRect(0, 0, width, height);
  g.strokeStyle = '#c9bda6'; g.globalAlpha = .3; g.strokeRect(27.5, 27.5, width - 55, height - 55); g.globalAlpha = 1;
}

// Every package receives its own spacious poster. Long copy flows onto continuation
// pages rather than shrinking the text or silently truncating customer-facing terms.
export async function renderPackagePosters(pkg, { loadCover } = {}) {
  await document.fonts?.ready;
  const canvas = document.createElement('canvas'); canvas.width = 1080;
  const g = canvas.getContext('2d'), bodyFont = `30px ${SERIF}`, notesFont = `27px ${SERIF}`;
  const titles = wrap(g, pkg.name, 860, `34px ${SERIF}`);
  const sections = [];
  if (pkg.description) sections.push({ title: '套餐内容', lines: wrap(g, pkg.description, 848, bodyFont), font: bodyFont, step: 49 });
  const services = [pkg.billing === 'package' && pkg.extraPhotoPriceCents ? `加修 ${price(pkg.extraPhotoPriceCents)} 元 / 张` : '', pkg.serviceNotes].filter(Boolean).join('\n');
  if (services) sections.push({ title: '补充说明', lines: wrap(g, services, 848, bodyFont), font: bodyFont, step: 49 });
  if (pkg.notices) sections.push({ title: '注意事项', lines: wrap(g, pkg.notices, 848, notesFont), font: notesFont, step: 45 });
  let cover;
  const outputs = [];
  try {
    if (pkg.cover) cover = await loadCover(pkg);
    const titleExtra = Math.max(0, titles.length - 1) * 46;
    const firstTop = 784 + titleExtra + (cover ? 418 : 0), maxBottom = 2160;
    const pages = [{ top: firstTop, blocks: [], bottom: firstTop }];
    for (const section of sections) {
      let left = [...section.lines];
      while (left.length) {
        let page = pages.at(-1);
        let capacity = Math.floor((maxBottom - page.bottom - 100) / section.step);
        if (capacity < 1) { page = { top: 320, blocks: [], bottom: 320 }; pages.push(page); capacity = Math.floor((maxBottom - page.bottom - 100) / section.step); }
        const lines = left.splice(0, capacity);
        page.blocks.push({ ...section, lines, y: page.bottom });
        page.bottom += 100 + lines.length * section.step;
      }
    }
    for (const [index, page] of pages.entries()) {
      canvas.height = Math.max(1440, page.bottom + 215);
      paper(g, 1080, canvas.height);
      tracked(g, '拍摄档期  /  LUMOTION FLOW', 540, 95, `18px ${LATIN}`, 4, MUTED);
      if (index === 0) {
        tracked(g, '约拍价目', 540, 210, `54px ${SERIF}`, 19);
        rule(g, 454, 266, 172);
        g.fillStyle = MUTED; g.font = `34px ${SERIF}`; g.textAlign = 'center';
        titles.forEach((line, i) => g.fillText(line, 540, 338 + i * 46));
        const amount = price(pkg.priceCents), unit = pkg.billing === 'per_photo' ? '/ 张' : '/ 套';
        let size = 218; g.font = `${size}px ${LATIN}`;
        while (g.measureText(amount).width > 650 && size > 80) { size -= 2; g.font = `${size}px ${LATIN}`; }
        const amountWidth = g.measureText(amount).width;
        g.font = `44px ${SERIF}`; const unitWidth = g.measureText(unit).width;
        const left = (1080 - amountWidth - 28 - unitWidth) / 2;
        g.textAlign = 'left'; g.fillStyle = INK; g.font = `${size}px ${LATIN}`; g.fillText(amount, left, 565 + titleExtra);
        g.font = `44px ${SERIF}`; g.fillText(unit, left + amountWidth + 28, 565 + titleExtra);
        tracked(g, '人民币 · CNY', 540, 608 + titleExtra, `18px ${SERIF}`, 4, MUTED);
        rule(g, 108, 665 + titleExtra, 864);
        const metrics = [{ label: '拍摄时长', value: duration(pkg.durationMinutes) }];
        if (pkg.billing === 'package') metrics.push({ label: '精修照片', value: `${pkg.includedPhotos} 张` });
        if (pkg.originalPhotos != null) metrics.push({ label: '交付底片', value: `${pkg.originalPhotos} 张` });
        const w = 864 / metrics.length;
        metrics.forEach((m, i) => {
          const x = 108 + w * (i + .5);
          tracked(g, m.label, x, 708 + titleExtra, `20px ${SERIF}`, 3, MUTED);
          g.font = `35px ${SERIF}`; g.textAlign = 'center'; g.fillStyle = INK; g.fillText(m.value, x, 758 + titleExtra);
          if (i) { g.strokeStyle = LINE; g.beginPath(); g.moveTo(108 + w * i, 699 + titleExtra); g.lineTo(108 + w * i, 756 + titleExtra); g.stroke(); }
        });
        rule(g, 108, 800 + titleExtra, 864);
        if (cover) {
          const scale = Math.min(864 / cover.width, 350 / cover.height), w = cover.width * scale, h = cover.height * scale;
          g.drawImage(cover, (1080 - w) / 2, 841 + titleExtra + (350 - h) / 2, w, h);
        }
      } else {
        tracked(g, '套餐说明 · 续页', 540, 204, `42px ${SERIF}`, 7);
        g.fillStyle = MUTED; g.font = `27px ${SERIF}`; g.textAlign = 'center';
        const title = wrap(g, pkg.name, 864, `27px ${SERIF}`);
        // A long name is repeated as a small header without displacing the copy.
        title.slice(0, 2).forEach((line, i) => g.fillText(line, 540, 265 + i * 34));
      }
      for (const block of page.blocks) {
        const y = block.y + 65;
        tracked(g, block.title, 540, y, `22px ${SERIF}`, 6, MUTED);
        rule(g, 108, y - 8, 255, .45); rule(g, 717, y - 8, 255, .45);
        g.textAlign = 'left'; g.font = block.font; g.fillStyle = INK;
        block.lines.forEach((line, i) => g.fillText(line, 116, y + 62 + i * block.step));
      }
      rule(g, 508, canvas.height - 148, 64);
      tracked(g, '拍摄档期', 540, canvas.height - 100, `27px ${SERIF}`, 9);
      tracked(g, `${new Date().toLocaleDateString('zh-CN')}  ·  具体安排以预约确认为准${pages.length > 1 ? `  ·  ${index + 1}/${pages.length}` : ''}`, 540, canvas.height - 56, `17px ${SERIF}`, 1, MUTED);
      const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
      if (!blob) throw new Error('图片生成失败');
      outputs.push(blob);
    }
    return outputs;
  } finally { cover?.close(); }
}
