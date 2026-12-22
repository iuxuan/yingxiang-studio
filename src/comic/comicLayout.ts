import type { BalloonShape, ComicDraft, Dialogue, Panel } from './draft.ts';
import { estimateTextWidth, wrapTextLines, type TextMeasurer } from './exportLayout.ts';
import { PAGE, templatePolygons, type Point } from './pageTemplates.ts';
import type { ReadingPreset } from './reading.ts';

export const COMIC_FONT_FAMILY = '"Yuanti SC","PingFang SC","Noto Sans CJK SC",sans-serif';
export interface Size { width: number; height: number }
export interface Rect extends Size, Point {}
export interface LayoutBalloon extends Point {
  tail?: Point;
  dialogueId: string; panelId: string; shape: BalloonShape;
  rx: number; ry: number; lines: string[]; fontSize: number; lineHeight: number; path: string;
}

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));

export function imageToPage(p: Point, image: Rect): Point {
  return { x: image.x + p.x * image.width, y: image.y + p.y * image.height };
}

export function pageToImage(p: Point, image: Rect): Point {
  return { x: (p.x - image.x) / image.width, y: (p.y - image.y) / image.height };
}

function cover(box: Rect, art: Size, crop = { x: 0.5, y: 0.3, zoom: 1 }): Rect {
  const scale = Math.max(box.width / art.width, box.height / art.height) * crop.zoom;
  const width = art.width * scale, height = art.height * scale;
  return {
    width, height,
    x: box.x + clamp(box.width / 2 - crop.x * width, box.width - width, 0),
    y: box.y + clamp(box.height / 2 - crop.y * height, box.height - height, 0),
  };
}

function outline({ x, y, rx, ry, shape, fontSize }: LayoutBalloon, tail?: Point) {
  const at = (angle: number, radius = 1) =>
    `${x + rx * radius * Math.cos(angle)} ${y + ry * radius * Math.sin(angle)}`;
  if (shape === 'SHOUT') {
    return 'M' + Array.from({ length: 32 }, (_, i) => at(i * Math.PI / 16, i % 2 ? 0.82 : 1)).join(' L') + ' Z';
  }
  if (shape !== 'ELLIPSE') return `M${x-rx} ${y-ry} H${x+rx} V${y+ry} H${x-rx} Z`;
  const arc = `A${rx} ${ry} 0`;
  if (tail) {
    const dx = (tail.x - x) / rx, dy = (tail.y - y) / ry;
    const distance = Math.hypot(dx, dy);
    if (distance > 1) {
      const angle = Math.atan2(dy, dx);
      const u = rx * Math.cos(angle), v = ry * Math.sin(angle);
      const length = Math.hypot(u, v) * (distance - 1);
      const tangent = Math.hypot(rx * Math.sin(angle), ry * Math.cos(angle));
      const half = Math.asin(Math.min(fontSize * 0.55, length * 0.7, tangent * 0.8) / tangent);
      const bend = Math.min(fontSize * 0.38, length * 0.14) / Math.hypot(u, v);
      const control = (t: number) => {
        const cx = (x + rx * Math.cos(t) + tail.x) / 2 - v * bend;
        const cy = (y + ry * Math.sin(t) + tail.y) / 2 + u * bend;
        return `${cx} ${cy}`;
      };
      const start = angle + half, end = angle - half;
      return `M${at(start)} ${arc} 1 1 ${at(end)} Q${control(end)} ${tail.x} ${tail.y} Q${control(start)} ${at(start)} Z`;
    }
  }
  return `M${x-rx} ${y} ${arc} 0 1 ${x+rx} ${y} ${arc} 0 1 ${x-rx} ${y} Z`;
}

const forbidden = /^[，。！？、：；」』）…]/u;
function breakLines(text: string, width: number, measure: (s: string) => number) {
  return text.replace(/\r\n?/g, '\n').split('\n').flatMap(paragraph => {
    const lines = wrapTextLines(paragraph, width, measure);
    // Legacy wrapping trims spaces. Restore their original positions for lettering.
    if (lines.join('') !== paragraph) {
      lines.length = 0;
      let row = '';
      for (const ch of paragraph) {
        if (row && measure(row + ch) > width) {
          lines.push(row);
          row = '';
        }
        row += ch;
      }
      lines.push(row);
    }
    const rows: string[] = [];
    for (let line of lines) {
      while (rows.length && forbidden.test(line)) {
        rows[rows.length - 1] += line[0]!;
        line = line.slice(1);
      }
      if (line || !rows.length) rows.push(line);
    }
    const last = rows.length - 1;
    if (last > 0 && Array.from(rows[last]!).length === 1) {
      const prev = Array.from(rows[last - 1]!);
      let cut = prev.length - 1;
      while (cut > 1 && forbidden.test(prev[cut]!)) cut--;
      if (cut > 1) {
        rows[last] = prev.slice(cut).join('') + rows[last];
        rows[last - 1] = prev.slice(0, cut).join('');
      }
    }
    return rows;
  });
}

// Score in em so the same breaks work on a page and in a strip.
function shortRows(text: string, width: (s: string) => number, round: boolean, ratio: (rows: string[]) => number) {
  const words = typeof Intl.Segmenter === 'function'
    ? new Set(Array.from(new Intl.Segmenter('zh', { granularity: 'word' }).segment(text), part => part.index))
    : undefined;
  const chars = Array.from(text);
  const cuts = [0];
  for (const ch of chars) cuts.push(cuts[cuts.length - 1]! + ch.length);
  let best = [text], minimum = Infinity;
  const rows: string[] = [];
  function visit(start: number, penalty: number) {
    const last = text.slice(cuts[start]);
    if (start && Array.from(last.replace(/[\p{P}\s]/gu, '')).length < 2) return;
    const lines = [...rows, last];
    const widths = lines.map(width);
    const mean = widths.reduce((a, b) => a + b, 0) / lines.length;
    // Prefer a single compact line, then clauses of up to about nine full-width characters.
    let score = penalty + 5 * rows.length + 1000 * Math.max(0, ratio(lines) - 1);
    widths.forEach((w, i) => {
      if (/[。！？]./u.test(lines[i]!)) score += 10;
      const middle = round && i > 0 && i < rows.length;
      score += 0.25 * (w - mean - (middle ? 0.6 : 0)) ** 2 + 12 * Math.max(0, w - 9.6) ** 2;
    });
    if (score < minimum) {
      minimum = score;
      best = lines;
    }
    if (rows.length === 3) return;
    for (let i = start + 1; i < chars.length; i++) {
      if (forbidden.test(chars[i]!)) continue;
      const row = text.slice(cuts[start], cuts[i]);
      // Keep short connecting words with their following phrase.
      const cost = /[，。！？、：；」』）…,.!?;:]$/u.test(row) ? 0 : /[跟把将向从对和与在的]$/u.test(row) ? 16 : 9;
      rows.push(row);
      visit(i, penalty + cost + (words && !words.has(cuts[i]!) ? 12 : 0));
      rows.pop();
    }
  }
  visit(0, 0);
  return best;
}

function typeset(line: Dialogue, fontSize: number, limit: Size, available: Size, measureText: TextMeasurer) {
  const shape = line.balloon?.shape ?? (line.kind === 'SFX' ? 'SHOUT' : line.kind === 'NARRATION' ? 'BOX' : 'ELLIPSE');
  const font = `700 ${fontSize}px ${COMIC_FONT_FAMILY}`;
  const measure = (s: string) => measureText(s, font);
  const lineHeight = fontSize * 1.28;
  const round = shape === 'SHOUT' || shape === 'ELLIPSE';
  const scale = shape === 'SHOUT' ? 1.25 : 1;
  const total = measure(line.text);
  const target = Math.max(5 * fontSize, total / 3, Math.sqrt(total * lineHeight * 1.8));
  const widths = new Map<string, number>();
  function widthOf(s: string) {
    if (!widths.has(s)) widths.set(s, measure(s));
    return widths.get(s)!;
  }
  function sizeOf(lines: string[]) {
    const ry = lines.length * lineHeight * (round ? 0.69 : 0.5) + fontSize * 0.38;
    // Each line's outer corners must lie inside the ellipse (inside the valleys for SHOUT).
    const rx = Math.max(...lines.map((s, i) => {
      const dy = (Math.abs(i - (lines.length - 1) / 2) + 0.5) * lineHeight;
      const chord = round ? Math.sqrt(1 - (dy / ry) ** 2) : 1;
      return (widthOf(s) / 2 + fontSize * 0.48) / chord;
    }));
    const ratio = Math.max(rx * 2 * scale / limit.width, ry * 2 * scale / limit.height);
    return { lines, rx: rx * scale, ry: ry * scale, ratio };
  }
  const candidate = (width: number) => sizeOf(breakLines(line.text, width, measure));
  const paragraphs = line.text.replace(/\r\n?/g, '\n').split('\n');
  const short = Array.from(line.text).length <= 40;
  let best: ReturnType<typeof sizeOf>;
  if (short) {
    const rows = paragraphs.flatMap(text => shortRows(text, s => widthOf(s) / fontSize, round,
      lines => sizeOf(lines).ratio));
    best = sizeOf(rows);
  } else best = candidate(target);
  if (best.ratio > 1 && (!short || best.rx * 2 > available.width || best.ry * 2 > available.height)) {
    for (const factor of [0.72, 0.6, 0.5, 0.4, 0.85]) {
      const other = candidate(limit.width * factor / scale);
      if (other.ratio < best.ratio) best = other;
      if (best.ratio <= 1) break;
    }
  }
  // For dense text, use the wider middle rows before allowing overflow.
  if (best.rx * 2 > available.width || best.ry * 2 > available.height) {
    const rx = available.width / 2, ry = available.height / 2;
    const count = Math.floor((ry * 2 / scale - fontSize * 0.5) / lineHeight);
    const rows: string[] = [];
    const paragraphs = line.text.replace(/\r\n?/g, '\n').split('\n');
    for (let i = 0; i < count && paragraphs.length; i++) {
      const dy = (Math.abs(i - (count - 1) / 2) + 0.5) * lineHeight;
      const chord = round ? Math.sqrt(1 - (dy * scale / ry) ** 2) : 1;
      const width = 2 * rx * chord / scale - fontSize;
      const chars = Array.from(paragraphs[0]!);
      let end = 0;
      while (end < chars.length && measure(chars.slice(0, end + 1).join('')) <= width) end++;
      while (end && forbidden.test(chars[end] ?? '')) end--;
      rows.push(chars.slice(0, end).join(''));
      if (end === chars.length) paragraphs.shift();
      else paragraphs[0] = chars.slice(end).join('');
    }
    if (!paragraphs.length) {
      while (rows.length < count) rows.push('');
      best = { lines: rows, rx, ry, ratio: 2 };
    }
  }
  return { ...best, shape, lineHeight, fontSize };
}

function balloons(panel: Panel, box: Rect, image: Rect, page: Size, rtl: boolean, base: number, measure: TextMeasurer, scales = [1, 0.9, 0.8, 0.7]) {
  const lines = panel.dialogues.filter(d => d.text.trim());
  // Reserve manual positions first, then restore dialogue order for rendering.
  const indexed = lines.map((line, index) => ({ line, index }));
  const automatic = indexed.filter(({ line }) => !line.balloon);
  const firstSpeech = lines.findIndex(line => line.kind !== 'NARRATION');
  const split = firstSpeech < 0 ? lines.length : firstSpeech;
  const order = [
    ...indexed.filter(({ line }) => line.balloon),
    ...automatic.filter(item => item.index < split),
    ...automatic.filter(item => item.index >= split).reverse(),
  ];
  const gap = base * 0.2;
  // Largest centered shape that intersects both allowed center intervals.
  function extent(origin: number, size: number, span: number) {
    return Math.min(span, 2 * (origin + size * 1.08), 2 * (span - origin + size * 0.08));
  }
  const available = {
    width: extent(box.x, box.width, page.width),
    height: extent(box.y, box.height, page.height),
  };
  function arrange(factor: number, compact = false) {
    const placed: LayoutBalloon[] = [];
    let fits = true;
    let upperY = -Infinity, lowerY = Infinity;
    const result: LayoutBalloon[] = [];
    for (const { line, index } of order) {
      const fromTop = index < split;
      const i = automatic.findIndex(item => item.index === index);
      const direction = fromTop ? 1 : -1;
      const { ratio, ...type } = typeset(line, base * factor, box, available, measure);
      const { rx, ry } = type;
      if (ratio > 1) fits = false;
      const left = Math.max(rx, box.x - box.width * 0.08);
      const right = Math.min(page.width - rx, box.x + box.width * 1.08);
      const top = Math.max(ry, box.y - box.height * 0.08);
      const bottom = Math.min(page.height - ry, box.y + box.height * 1.08);
      const b = line.balloon;
      const startRight = rtl !== (i % 2 === 1);
      const inset = Math.min(box.width * 0.38, rx + base);
      const preferred = b ? imageToPage(b, image) : {
        x: box.x + (startRight ? box.width - inset : inset),
        y: fromTop ? box.y + ry + base * 0.65 : box.y + box.height - ry - base * 0.65,
      };
      let x = clamp(preferred.x, left, right), y = clamp(preferred.y, top, bottom);
      if (!b) {
        const free = (cx: number, cy: number) => placed.every(p =>
          Math.abs(cx - p.x) >= rx + p.rx + gap || Math.abs(cy - p.y) >= ry + p.ry + gap);
        const xs = [x, startRight ? right : left, startRight ? left : right];
        if (compact) {
          for (const p of placed) {
            const offset = p.rx + rx + gap + 0.01;
            xs.push(clamp(p.x - offset, left, right), clamp(p.x + offset, left, right));
          }
        }
        const step = compact ? gap : Math.max(gap, box.height * 0.085);
        y = fromTop ? Math.max(y, upperY + step) : Math.min(y, lowerY - step);
        const ys = [y, ...placed.map(p => p.y + direction * (p.ry + ry + gap + 0.01))]
          .sort((a, b) => direction * (a - b));
        const spot = ys.filter(v => direction * (v - y) >= 0 && v >= top && v <= bottom && v > upperY && v < lowerY)
          .flatMap(cy => xs.map(cx => ({ cx, cy }))).find(p => free(p.cx, p.cy));
        if (spot) {
          x = spot.cx;
          y = spot.cy;
        } else fits = false;
        if (fromTop) upperY = y;
        else lowerY = y;
      }
      const tail = type.shape === 'ELLIPSE' && b?.tailX !== undefined && b.tailY !== undefined ? imageToPage({ x: b.tailX, y: b.tailY }, image) : undefined;
      const item: LayoutBalloon = { ...type, x, y, panelId: panel.id, dialogueId: line.id, path: '' };
      if (tail) item.tail = { x: clamp(tail.x, 0, page.width), y: clamp(tail.y, 0, page.height) };
      item.path = outline(item, item.tail);
      placed.push(item);
      result[index] = item;
    }
    return { fits, placed: result };
  }
  const smallest = scales[scales.length - 1]!;
  for (const factor of scales.slice(0, -1)) {
    const result = arrange(factor);
    if (result.fits) return result.placed;
  }
  const minimum = arrange(smallest);
  return minimum.fits ? minimum.placed : arrange(smallest, true).placed;
}

export function layoutStripBalloons(panel: Panel, art: Size, width: number, measureText: TextMeasurer = estimateTextWidth) {
  const image = { x: 0, y: 0, width, height: width * art.height / art.width };
  // Readable on phones; only dense text shrinks past the page minimum.
  return balloons(panel, image, image, image, false, 32 * width / 760, measureText, [1, 0.9, 0.8, 0.7, 0.6, 0.4813]);
}

// Sizes follow draft panel order. Without templates the caller keeps composeReadingPages.
export function layoutTemplatePages(draft: ComicDraft, preset: ReadingPreset, artSizes: readonly Size[], measureText: TextMeasurer = estimateTextWidth) {
  const rtl = preset === 'JP_PAGE';
  let index = 0;
  return (draft.pageTemplates ?? []).map(id => {
    const cells = templatePolygons(id, rtl).map(points => {
      const panel = draft.panels[index]!;
      const art = artSizes[index++]!;
      const xs = points.map(p => p.x), ys = points.map(p => p.y);
      const x = Math.min(...xs), y = Math.min(...ys);
      const box = { x, y, width: Math.max(...xs) - x, height: Math.max(...ys) - y };
      const image = cover(box, art, panel.crop);
      // Index i describes the edge from vertex i to the next vertex.
      const bleedEdges = points.map((p, i) => {
        const q = points[(i + 1) % points.length]!;
        return (p.x === q.x && (p.x === 0 || p.x === PAGE.width))
          || (p.y === q.y && (p.y === 0 || p.y === PAGE.height));
      });
      return { panel, points, bleedEdges, box, image };
    });
    return { id, cells, balloons: cells.flatMap(c => balloons(c.panel, c.box, c.image, PAGE, rtl, 32, measureText)) };
  });
}
