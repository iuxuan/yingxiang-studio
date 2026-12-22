import { pageTemplates } from './pageTemplates.ts';
import type { ComicDraft, Panel } from './draft.ts';

export const readingPresets = [
  { id: 'CN_PAGE', name: '国漫彩页', note: '整页构图 · 左 → 右', format: 'PAGED', direction: 'LEFT_TO_RIGHT' },
  { id: 'KR_STRIP', name: '韩漫条漫', note: '连续下滑 · 留白叙事', format: 'VERTICAL_STRIP', direction: 'TOP_TO_BOTTOM' },
  { id: 'JP_PAGE', name: '日漫页漫', note: '整页构图 · 右 → 左', format: 'PAGED', direction: 'RIGHT_TO_LEFT' },
] as const;
export type ReadingPreset = typeof readingPresets[number]['id'];

export function currentReadingPreset(draft: Pick<ComicDraft, 'format' | 'direction'>): ReadingPreset {
  return draft.format === 'VERTICAL_STRIP' ? 'KR_STRIP' : draft.direction === 'RIGHT_TO_LEFT' ? 'JP_PAGE' : 'CN_PAGE';
}

/** Format and order already belong to the saved draft. Art style is independent. */
export function applyReadingPreset(draft: ComicDraft, id: ReadingPreset) {
  const preset = readingPresets.find(item => item.id === id)!;
  draft.format = preset.format;
  draft.direction = preset.direction;
}

export interface ReadingPage { id: string; panels: Panel[]; layout: 'opening' | 'closing' | 'pair' | 'solo' }

/** Scene descriptions are free text, not scene IDs. A wording change is not a page break. */
export function composeReadingPages(panels: Panel[]): ReadingPage[] {
  const pages: ReadingPage[] = [];
  let group: Panel[] = [];
  function flush() {
    if (!group.length) return;
    const layout = group.length === 1 ? 'solo' : group.length === 2 ? 'pair' : pages.length % 2 ? 'closing' : 'opening';
    pages.push({ id: group[0]!.id, panels: group, layout });
    group = [];
  }
  for (const panel of panels) {
    const visible = panel.dialogues.filter(line => line.text.trim());
    const chars = visible.reduce((count, line) => count + line.text.trim().length, 0);
    const breaks = visible.reduce((count, line) => count + (line.text.match(/\n/g)?.length ?? 0), 0);
    const long = chars > 100 || visible.length >= 4 || breaks >= 4;
    if (long || group.length === 3) flush();
    group.push(panel);
    if (long) flush();
  }
  flush();
  return pages;
}

export function groupReadingSpreads(pages: ReadingPage[], spread: boolean): ReadingPage[][] {
  const step = spread ? 2 : 1;
  return Array.from({ length: Math.ceil(pages.length / step) }, (_, index) => pages.slice(index * step, (index + 1) * step));
}

export function stripSpacing(panel: Panel, next?: Panel): 'beat' | 'pause' | 'scene' {
  if (!next || (panel.scene.includes(' · ') && next.scene.split(' · ')[0] !== panel.scene.split(' · ')[0])) return 'scene';
  return panel.shot === 'EXTREME_CLOSE_UP' || !panel.dialogues.some(line => line.text.trim()) ? 'pause' : 'beat';
}

export function pagedReadingPages(draft: ComicDraft): ReadingPage[] {
  const { panels, pageTemplates: ids } = draft;
  if (!ids) return composeReadingPages(panels);
  let offset = 0;
  return ids.map(id => {
    const group = panels.slice(offset, offset + pageTemplates[id].length);
    offset += group.length;
    return { id: group[0]!.id, panels: group, layout: 'solo' as const };
  });
}
