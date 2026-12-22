export interface Point { x: number; y: number }
export const PAGE = { width: 1200, height: 1700 } as const;

function quad(...coords: [number, number, number, number, number, number, number, number]): Point[] {
  return [0, 2, 4, 6].map(i => ({ x: coords[i]!, y: coords[i + 1]! }));
}

export const pageTemplates = {
  ONE_FULL: [quad(0,0, 1200,0, 1200,1700, 0,1700)],
  TWO_STACK: [
    quad(30,30, 1170,30, 1170,843, 30,843),
    quad(30,857, 1170,857, 1170,1670, 30,1670),
  ],
  THREE_OPEN: [
    quad(0,0, 1200,0, 1200,960, 0,960),
    quad(30,974, 640,974, 540,1670, 30,1670),
    quad(654,974, 1170,974, 1170,1670, 554,1670),
  ],
  THREE_CLOSE: [
    quad(30,30, 540,30, 640,726, 30,726),
    quad(554,30, 1170,30, 1170,726, 654,726),
    quad(0,740, 1200,740, 1200,1700, 0,1700),
  ],
  FOUR_SLANT: [
    quad(30,30, 680,30, 580,843, 30,843),
    quad(694,30, 1170,30, 1170,843, 594,843),
    quad(30,857, 580,857, 480,1670, 30,1670),
    quad(594,857, 1170,857, 1170,1670, 494,1670),
  ],
  FOUR_TALL: [
    quad(30,30, 535,30, 535,1670, 30,1670),
    quad(549,30, 1170,30, 1170,520, 549,600),
    quad(549,614, 1170,534, 1170,1070, 549,1150),
    quad(549,1164, 1170,1084, 1170,1670, 549,1670),
  ],
  FIVE_SLANT: [
    quad(30,30, 1170,30, 1170,560, 30,640),
    quad(30,654, 700,607, 620,1090, 30,1130),
    quad(715,606, 1170,574, 1170,1052, 635,1089),
    quad(0,1146, 560,1108, 480,1700, 0,1700),
    quad(575,1107, 1200,1064, 1200,1700, 495,1700),
  ],
  FIVE_ACTION: [
    quad(30,30, 550,30, 640,500, 30,500),
    quad(564,30, 1170,30, 1170,500, 654,500),
    quad(0,514, 1200,514, 1200,1186, 0,1186),
    quad(30,1200, 640,1200, 550,1670, 30,1670),
    quad(654,1200, 1170,1200, 1170,1670, 564,1670),
  ],
};
export type PageTemplateId = keyof typeof pageTemplates;

export function validPageTemplates(ids: unknown): ids is PageTemplateId[] {
  if (!Array.isArray(ids) || ids.length > 8) return false;
  let count = 0;
  for (const id of ids) {
    if (typeof id !== 'string' || !Object.hasOwn(pageTemplates, id)) return false;
    count += pageTemplates[id as PageTemplateId].length;
  }
  return count === 8;
}

export function templatePolygons(id: PageTemplateId, rtl: boolean) {
  return pageTemplates[id].map(points => points.map(({ x, y }) => ({ x: rtl ? PAGE.width - x : x, y })));
}

export const defaultTemplates = ['FIVE_SLANT', 'THREE_CLOSE'] as const;
const fillers: PageTemplateId[] = ['FIVE_SLANT', 'FOUR_SLANT', 'THREE_CLOSE', 'TWO_STACK', 'ONE_FULL'];

export function remainingCells(ids: PageTemplateId[], index: number) {
  return ids.slice(0, index).reduce((left, id) => left - pageTemplates[id].length, 8);
}

export function replacePageTemplate(ids: PageTemplateId[], index: number, next: PageTemplateId) {
  let left = remainingCells(ids, index) - pageTemplates[next].length;
  if (!ids[index] || left < 0) return ids;
  const result = [...ids.slice(0, index), next];
  // Keep later pages in order, then fill the gap with the largest fitting layouts.
  for (const id of ids.slice(index + 1)) {
    if (pageTemplates[id].length > left) continue;
    result.push(id);
    left -= pageTemplates[id].length;
  }
  while (left) {
    const id = fillers.find(key => pageTemplates[key].length <= left)!;
    result.push(id);
    left -= pageTemplates[id].length;
  }
  return result;
}
