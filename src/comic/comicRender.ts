import { campusAssets } from './campusSample.ts';
import { NO_SAMPLE_SKETCH, panelArtIndex, type ComicDraft, type Panel } from './draft.ts';
import { defaultPanelArtRatio, estimateTextWidth } from './exportLayout.ts';
import type { LayoutBalloon, layoutTemplatePages } from './comicLayout.ts';

let probe: CanvasRenderingContext2D | null;
export function measureText(text: string, font: string) {
  if (typeof document === 'undefined') return estimateTextWidth(text, font);
  probe ??= document.createElement('canvas').getContext('2d');
  if (!probe) return estimateTextWidth(text, font);
  probe.font = font;
  return probe.measureText(text).width;
}

export function artSources(draft: ComicDraft, panel: Panel, accountId?: string) {
  const sources: { url: string; tile?: number }[] = [];
  if (panel.generatedImage && accountId) {
    sources.push({ url: `/api/panel-images/${accountId}/${panel.generatedImage.id}` });
  }
  const tile = panelArtIndex(panel);
  if (tile !== NO_SAMPLE_SKETCH) {
    sources.push({ tile, url: draft.samplePreset ? campusAssets[draft.samplePreset].atlas : '/assets/comic/demo-atlas.png' });
  }
  return sources;
}

export function artRegion(tile: number | undefined, width: number, height: number) {
  const n = tile === undefined ? 1 : 4;
  const sw = width / n, sh = height / n;
  return { sx: ((tile ?? 0) % n) * sw, sy: Math.floor((tile ?? 0) / n) * sh, sw, sh };
}

export function artSize(panel: Panel, region?: { sw: number; sh: number } | null) {
  return region ? { width: region.sw, height: region.sh } : { width: defaultPanelArtRatio(panel), height: 1 };
}

export function placeholder(panel: Panel) {
  return panel.generatedImage || panelArtIndex(panel) !== NO_SAMPLE_SKETCH ? '图片不可用' : '待绘制';
}

export type ComicLayoutPage = ReturnType<typeof layoutTemplatePages>[number];
export function cellBorder({ points, bleedEdges }: ComicLayoutPage['cells'][number]) {
  return points.map((p, i) => {
    const q = points[(i + 1) % points.length]!;
    return bleedEdges[i] ? '' : `M${p.x} ${p.y}L${q.x} ${q.y}`;
  }).join('');
}

export function baselineY(center: number, fontSize: number) {
  return center + 0.36 * fontSize;
}

export function lineY(b: LayoutBalloon, i: number) {
  return baselineY(b.y + (i - (b.lines.length - 1) / 2) * b.lineHeight, b.fontSize);
}

export function folio(page: ComicLayoutPage, number: number) {
  const labels = [{ text: String(number), x: 600, y: 1676 }];
  if (page.cells.some(c => c.panel.generatedImage?.source === 'ark')) {
    labels.push({ text: 'AI 生成', x: 1138, y: 1676 });
  }
  return labels;
}
