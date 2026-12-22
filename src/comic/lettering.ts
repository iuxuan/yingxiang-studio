import type { Balloon, ComicDraft, Panel } from './draft.ts';
import { pageToImage, type Rect } from './comicLayout.ts';
import type { Point } from './pageTemplates.ts';

export function usesCells(draft: ComicDraft) {
  return draft.format !== 'VERTICAL_STRIP' && !!draft.pageTemplates;
}

export function useBalloons(draft: ComicDraft) {
  for (const panel of draft.panels) panel.letteringPlacement = 'BALLOON';
}

export function resetBalloons(panel: Panel, id?: string) {
  return panel.dialogues.map(line => {
    if (!line.balloon || (id !== undefined && line.id !== id)) return line;
    const { balloon, ...automatic } = line;
    return automatic;
  });
}

function bounded(value: number, min: number, max: number) {
  return Math.round(Math.min(max, Math.max(min, value)) * 10000) / 10000;
}

export function moveBalloon(saved: Balloon | undefined, origin: Point, delta: Point, image: Rect, tail = false): Balloon {
  const point = pageToImage({ x: origin.x + delta.x, y: origin.y + delta.y }, image);
  const x = bounded(point.x, -0.5, 1.5), y = bounded(point.y, -0.5, 1.5);
  return tail && saved ? { ...saved, tailX: x, tailY: y } : { ...saved, x, y };
}

// Discard excess pointer travel at the edge so reversing direction works immediately.
export function cropTravel(box: Rect, image: Rect, delta: Point): Point {
  return {
    x: Math.max(box.x + box.width - image.x - image.width, Math.min(delta.x, box.x - image.x)),
    y: Math.max(box.y + box.height - image.y - image.height, Math.min(delta.y, box.y - image.y)),
  };
}

export function moveCrop(box: Rect, image: Rect, currentZoom: number, delta: Point, nextZoom = currentZoom) {
  const zoom = bounded(nextZoom, 1, 4);
  const center = pageToImage({
    x: box.x + box.width / 2 - delta.x,
    y: box.y + box.height / 2 - delta.y,
  }, image);
  const halfX = box.width * currentZoom / (2 * image.width * zoom);
  const halfY = box.height * currentZoom / (2 * image.height * zoom);
  return { x: bounded(center.x, halfX, 1 - halfX), y: bounded(center.y, halfY, 1 - halfY), zoom };
}
