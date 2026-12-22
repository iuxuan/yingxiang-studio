import { PAGE } from './pageTemplates.ts';
import {
  dialogueLabel,
  NO_SAMPLE_SKETCH,
  panelLetteringPlacement,
  type Character,
  type ComicDraft,
  type LetteringPlacement,
  type Panel,
} from './draft.ts';
import { composeReadingPages, stripSpacing, type ReadingPreset } from './reading.ts';

export type ExportPreset = ReadingPreset;
export type TextMeasurer = (text: string, font: string) => number;

export interface ExportBalloonLayout {
  id: string;
  kind: 'SPEECH' | 'NARRATION' | 'SFX';
  label: string;
  lines: string[];
  x: number;
  y: number;
  width: number;
  height: number;
  paddingX: number;
  paddingY: number;
  labelFont: string;
  labelLineHeight: number;
  bodyFont: string;
  bodyLineHeight: number;
}

export interface ExportPanelLayout {
  panel: Panel;
  index: number;
  x: number;
  y: number;
  width: number;
  height: number;
  borderWidth: number;
  preferredPlacement: LetteringPlacement;
  effectivePlacement: LetteringPlacement;
  fellBack: boolean;
  artBox: { x: number; y: number; width: number; height: number };
  letteringBox: { x: number; y: number; width: number; height: number } | null;
  balloons: ExportBalloonLayout[];
}

export interface ExportDocumentLayout {
  preset: ExportPreset;
  pageNumber: number;
  pageCount: number;
  width: number;
  height: number;
  scale: number;
  background: string;
  rtl: boolean;
  manga: boolean;
  header: {
    kicker: string;
    titleLines: string[];
    subtitle: string;
    height: number;
  };
  footer: {
    primary: string;
    secondary: string;
    y: number;
    height: number;
  };
  panels: ExportPanelLayout[];
  fallbackCount: number;
}

export const STRIP_LOGICAL_WIDTH = 760;
export const PAGE_LOGICAL_WIDTH = 780;
export const PAGE_MIN_HEIGHT = Math.round(PAGE_LOGICAL_WIDTH / 0.707);
export const MAX_EXPORT_CANVAS_HEIGHT = 14000;
export const MAX_EXPORT_CANVAS_AREA = 36_000_000;

export const EXPORT_BODY_FONT_FAMILY =
  "'PingFang SC', 'Hiragino Sans GB', 'Noto Sans CJK SC', 'Microsoft YaHei', system-ui, -apple-system, sans-serif";
export const EXPORT_SERIF_FONT_FAMILY =
  "'Songti SC', 'STSong', 'Noto Serif CJK SC', serif";

export function clampArtRatio(width: number, height: number): number {
  if (!(width > 0) || !(height > 0)) return 1;
  const clamped = Math.min(2.5, Math.max(0.5, width / height));
  return Math.round(clamped * 1000) / 1000;
}

export function defaultPanelArtRatio(panel: Pick<Panel, 'generatedImage' | 'sketchIndex'>): number {
  return panel.generatedImage || panel.sketchIndex === NO_SAMPLE_SKETCH ? 4 / 3 : 1;
}

export function computeExportScale(width: number, height: number, preferred = 2): number {
  if (!(width > 0) || !(height > 0)) return 1;
  const maxByHeight = MAX_EXPORT_CANVAS_HEIGHT / height;
  const maxByArea = Math.sqrt(MAX_EXPORT_CANVAS_AREA / (width * height));
  const allowed = Math.min(preferred, maxByHeight, maxByArea);
  if (allowed >= preferred) return preferred;
  const stepped = Math.floor(allowed * 10) / 10;
  return Math.max(1, Math.min(preferred, stepped));
}

export function normalizeDialogueKind(kind: string): 'SPEECH' | 'NARRATION' | 'SFX' {
  if (kind === 'NARRATION') return 'NARRATION';
  if (kind === 'SFX') return 'SFX';
  return 'SPEECH';
}

/** Wrap text without dropping characters or using ellipses, preserving explicit newlines and emoji pairs. */
export function wrapTextLines(text: string, maxWidth: number, measure: (segment: string) => number): string[] {
  const safeMax = Math.max(24, maxWidth);
  const paragraphs = text.replace(/\r\n?/g, '\n').split('\n');
  const result: string[] = [];

  for (const paragraph of paragraphs) {
    if (!paragraph.length) {
      result.push('');
      continue;
    }
    if (measure(paragraph) <= safeMax) {
      result.push(paragraph);
      continue;
    }

    const chars = Array.from(paragraph);
    let current = '';
    let i = 0;

    while (i < chars.length) {
      // Keep ASCII word runs together when they fit on a fresh line; split character-by-character if oversized.
      const ch = chars[i]!;
      let token = ch;
      if (/[A-Za-z0-9_-]/.test(ch)) {
        let j = i + 1;
        while (j < chars.length && /[A-Za-z0-9_'-]/.test(chars[j]!)) j++;
        token = chars.slice(i, j).join('');
        i = j;
      } else {
        i++;
      }

      const candidate = current + token;
      if (measure(candidate) <= safeMax) {
        current = candidate;
        continue;
      }

      if (current.length > 0) {
        result.push(current.trimEnd());
        current = '';
        if (/^\s+$/.test(token)) continue;
      }

      if (measure(token) <= safeMax) {
        current = token;
      } else {
        // Hard-break oversized unbroken words (e.g. long URLs or continuous English strings).
        for (const unit of Array.from(token)) {
          if (current.length > 0 && measure(current + unit) > safeMax) {
            result.push(current);
            current = unit;
          } else {
            current += unit;
          }
        }
      }
    }

    if (current.length > 0) {
      result.push(current.trimEnd());
    }
  }

  return result;
}

/** Deterministic fallback measurer for Node unit tests without a browser Canvas2D context. */
export function estimateTextWidth(text: string, font: string): number {
  const match = /(\d+(?:\.\d+)?)px/.exec(font);
  const fontSize = match ? Number(match[1]) : 16;
  const boldBoost = /\b700\b|\bbold\b/i.test(font) ? 1.06 : 1;
  let width = 0;
  for (const ch of Array.from(text)) {
    if (ch === ' ') width += fontSize * 0.34;
    else if (/[\u0021-\u007e]/.test(ch)) width += fontSize * 0.58;
    else width += fontSize * 1.0;
  }
  return width * boldBoost;
}

export function layoutExportPanel(options: {
  panel: Panel;
  index: number;
  characters: readonly Character[];
  x: number;
  y: number;
  width: number;
  artRatio: number;
  variant: 'strip' | 'page';
  compactPageColumn?: boolean;
  borderWidth: number;
  measureText: TextMeasurer;
}): ExportPanelLayout {
  const {
    panel,
    index,
    characters,
    x,
    y,
    width,
    artRatio,
    variant,
    compactPageColumn = false,
    borderWidth,
    measureText,
  } = options;

  const innerWidth = Math.max(40, width - borderWidth * 2);

  const preferredPlacement = panelLetteringPlacement(panel);
  const inArt = preferredPlacement === 'BALLOON';
  const artHeight = inArt ? innerWidth / artRatio : Math.round(innerWidth / clampArtRatio(artRatio, 1));
  const visibleLines = inArt ? [] : panel.dialogues.filter(line => line.text.trim().length > 0);

  const letteringPadX = variant === 'strip' ? 14 : 11;
  const letteringPadY = variant === 'strip' ? 12 : 9;
  const balloonGap = variant === 'strip' ? 10 : 8;
  const balloonPadX = variant === 'strip' ? 14 : 10;
  const balloonPadY = variant === 'strip' ? 10 : 8;
  const bodySize = variant === 'strip' ? 17 : compactPageColumn ? 15 : 16;
  const bodyLineHeight = Math.round(bodySize * (variant === 'strip' ? 1.65 : 1.55));
  const labelSize = 12;
  const labelLineHeight = 16;
  const labelGap = 4;
  const availableLetteringWidth = Math.max(48, innerWidth - letteringPadX * 2);
  const maxBalloonWidth = Math.floor(
    availableLetteringWidth * (variant === 'strip' ? 0.92 : 1),
  );

  const measuredBalloons: Omit<ExportBalloonLayout, 'x' | 'y'>[] = [];
  let maxBalloonOuterWidth = 0;

  for (const line of visibleLines) {
    const kind = normalizeDialogueKind(line.kind);
    const label = dialogueLabel(line, characters);
    const labelFont = `600 ${labelSize}px ${EXPORT_BODY_FONT_FAMILY}`;
    const bodyFont = `${kind === 'SFX' ? '700' : '400'} ${bodySize}px ${EXPORT_BODY_FONT_FAMILY}`;
    const maxTextWidth = Math.max(24, maxBalloonWidth - balloonPadX * 2);
    const wrapped = wrapTextLines(line.text, maxTextWidth, seg => measureText(seg, bodyFont));
    const widestBody = wrapped.reduce((max, row) => Math.max(max, measureText(row, bodyFont)), 0);
    const labelWidth = measureText(label, labelFont);
    const desiredWidth = Math.ceil(Math.max(widestBody, labelWidth) + balloonPadX * 2 + 4);
    const balloonWidth = Math.min(maxBalloonWidth, Math.max(72, desiredWidth));
    const balloonHeight = balloonPadY * 2 + labelLineHeight + labelGap + wrapped.length * bodyLineHeight;
    maxBalloonOuterWidth = Math.max(maxBalloonOuterWidth, balloonWidth);
    measuredBalloons.push({
      id: line.id,
      kind,
      label,
      lines: wrapped,
      width: balloonWidth,
      height: balloonHeight,
      paddingX: balloonPadX,
      paddingY: balloonPadY,
      labelFont,
      labelLineHeight,
      bodyFont,
      bodyLineHeight,
    });
  }

  const hasLines = measuredBalloons.length > 0;
  const letteringHeight = hasLines
    ? letteringPadY * 2 +
      measuredBalloons.reduce((sum, item) => sum + item.height, 0) +
      balloonGap * Math.max(0, measuredBalloons.length - 1)
    : 0;

  const isOverlayPreferred = preferredPlacement === 'OVERLAY_TOP' || preferredPlacement === 'OVERLAY_BOTTOM';
  const exceedsThird = hasLines && letteringHeight > artHeight / 3 + 0.5;
  const exceedsWidth = hasLines && maxBalloonOuterWidth > availableLetteringWidth + 1;
  const fellBack = isOverlayPreferred && (exceedsThird || exceedsWidth);
  const effectivePlacement: LetteringPlacement = fellBack ? 'BELOW' : preferredPlacement;
  const isOverlayEffective =
    hasLines && (effectivePlacement === 'OVERLAY_TOP' || effectivePlacement === 'OVERLAY_BOTTOM');

  const artYOffset = hasLines && effectivePlacement === 'ABOVE' ? borderWidth + letteringHeight : borderWidth;
  const artBox = {
    x: x + borderWidth,
    y: y + artYOffset,
    width: innerWidth,
    height: artHeight,
  };

  let letteringBox: { x: number; y: number; width: number; height: number } | null = null;
  const balloons: ExportBalloonLayout[] = [];

  if (hasLines) {
    let letteringY = y + borderWidth + artHeight;
    if (effectivePlacement === 'ABOVE') {
      letteringY = y + borderWidth;
    } else if (effectivePlacement === 'OVERLAY_TOP') {
      letteringY = artBox.y;
    } else if (effectivePlacement === 'OVERLAY_BOTTOM') {
      letteringY = artBox.y + artBox.height - letteringHeight;
    }

    letteringBox = {
      x: x + borderWidth,
      y: letteringY,
      width: innerWidth,
      height: letteringHeight,
    };

    let cursorY = letteringY + letteringPadY;
    for (const item of measuredBalloons) {
      const balloonX =
        item.kind === 'SPEECH'
          ? letteringBox.x + letteringBox.width - letteringPadX - item.width
          : letteringBox.x + letteringPadX;
      balloons.push({
        ...item,
        x: balloonX,
        y: cursorY,
      });
      cursorY += item.height + balloonGap;
    }
  }

  const totalHeight =
    borderWidth * 2 + artHeight + (hasLines && !isOverlayEffective ? letteringHeight : 0);

  return {
    panel,
    index,
    x,
    y,
    width,
    height: totalHeight,
    borderWidth,
    preferredPlacement,
    effectivePlacement,
    fellBack,
    artBox,
    letteringBox,
    balloons,
  };
}

export function layoutStripDocument(
  draft: ComicDraft,
  artRatios: ReadonlyMap<string, number>,
  measureText: TextMeasurer = estimateTextWidth,
): ExportDocumentLayout {
  const width = STRIP_LOGICAL_WIDTH;
  const padX = 24;
  const contentWidth = width - padX * 2;
  const titleFont = `600 30px ${EXPORT_SERIF_FONT_FAMILY}`;
  const titleLines = wrapTextLines(draft.title.trim() || '未命名漫画', contentWidth - 36, seg =>
    measureText(seg, titleFont),
  );
  const subtitle = draft.characters.map(person => person.name.trim() || '未命名角色').join(' · ');
  const headerHeight = 36 + 20 + titleLines.length * 44 + 8 + 22 + 34;

  const panels: ExportPanelLayout[] = [];
  let cursorY = headerHeight;
  let fallbackCount = 0;

  draft.panels.forEach((panel, index) => {
    const isDetail = panel.shot === 'EXTREME_CLOSE_UP';
    const panelWidth = isDetail ? Math.round(contentWidth * 0.8) : contentWidth;
    const panelX = Math.round((width - panelWidth) / 2);
    const ratio = artRatios.get(panel.id) ?? defaultPanelArtRatio(panel);
    const laidOut = layoutExportPanel({
      panel,
      index,
      characters: draft.characters,
      x: panelX,
      y: cursorY,
      width: panelWidth,
      artRatio: ratio,
      variant: 'strip',
      borderWidth: 1,
      measureText,
    });
    if (laidOut.fellBack) fallbackCount++;
    panels.push(laidOut);
    const spacingKind = stripSpacing(panel, draft.panels[index + 1]);
    const gap = spacingKind === 'scene' ? 150 : spacingKind === 'pause' ? 110 : 52;
    cursorY += laidOut.height + gap;
  });

  const footerHeight = 96;
  const totalHeight = cursorY + footerHeight;

  return {
    preset: 'KR_STRIP',
    pageNumber: 1,
    pageCount: 1,
    width,
    height: totalHeight,
    scale: computeExportScale(width, totalHeight, 2),
    background: '#fffefa',
    rtl: false,
    manga: false,
    header: {
      kicker: '第 01 话',
      titleLines,
      subtitle,
      height: headerHeight,
    },
    footer: {
      primary: '本话完',
      secondary: '每一次相遇，都有下一帧。',
      y: cursorY,
      height: footerHeight,
    },
    panels,
    fallbackCount,
  };
}

export function layoutPagedDocuments(
  draft: ComicDraft,
  preset: 'CN_PAGE' | 'JP_PAGE',
  artRatios: ReadonlyMap<string, number>,
  measureText: TextMeasurer = estimateTextWidth,
): ExportDocumentLayout[] {
  const rtl = preset === 'JP_PAGE';
  const manga = rtl;
  if (draft.pageTemplates) {
    return draft.pageTemplates.map((_, index, ids) => ({
      preset, rtl, manga, pageNumber: index + 1, pageCount: ids.length,
      ...PAGE, scale: computeExportScale(PAGE.width, PAGE.height), background: '#fff',
      header: { kicker: '', titleLines: [], subtitle: '', height: 0 },
      footer: { primary: '', secondary: '', y: PAGE.height, height: 0 },
      panels: [], fallbackCount: 0,
    }));
  }
  const pages = composeReadingPages(draft.panels);
  const width = PAGE_LOGICAL_WIDTH;
  const pad = 18;
  const innerWidth = width - pad * 2;
  const gridGap = manga ? 8 : 12;
  const borderWidth = manga ? 2 : 1;
  const headerHeight = 32;
  const footerHeight = 30;
  const indexById = new Map(draft.panels.map((panel, index) => [panel.id, index]));

  return pages.map((page, pageIndex) => {
    const panels: ExportPanelLayout[] = [];
    let cursorY = pad + headerHeight + 12;
    let fallbackCount = 0;

    const placeFullRow = (panel: Panel) => {
      const ratio = artRatios.get(panel.id) ?? defaultPanelArtRatio(panel);
      const laidOut = layoutExportPanel({
        panel,
        index: indexById.get(panel.id) ?? 0,
        characters: draft.characters,
        x: pad,
        y: cursorY,
        width: innerWidth,
        artRatio: ratio,
        variant: 'page',
        compactPageColumn: false,
        borderWidth,
        measureText,
      });
      if (laidOut.fellBack) fallbackCount++;
      panels.push(laidOut);
      cursorY += laidOut.height + gridGap;
    };

    const placePairRow = (first: Panel, second: Panel) => {
      const colWidth = Math.floor((innerWidth - gridGap) / 2);
      const leftX = pad;
      const rightX = pad + innerWidth - colWidth;
      const firstX = rtl ? rightX : leftX;
      const secondX = rtl ? leftX : rightX;

      const firstLaidOut = layoutExportPanel({
        panel: first,
        index: indexById.get(first.id) ?? 0,
        characters: draft.characters,
        x: firstX,
        y: cursorY,
        width: colWidth,
        artRatio: artRatios.get(first.id) ?? defaultPanelArtRatio(first),
        variant: 'page',
        compactPageColumn: true,
        borderWidth,
        measureText,
      });
      const secondLaidOut = layoutExportPanel({
        panel: second,
        index: indexById.get(second.id) ?? 0,
        characters: draft.characters,
        x: secondX,
        y: cursorY,
        width: colWidth,
        artRatio: artRatios.get(second.id) ?? defaultPanelArtRatio(second),
        variant: 'page',
        compactPageColumn: true,
        borderWidth,
        measureText,
      });
      if (firstLaidOut.fellBack) fallbackCount++;
      if (secondLaidOut.fellBack) fallbackCount++;
      panels.push(firstLaidOut, secondLaidOut);
      cursorY += Math.max(firstLaidOut.height, secondLaidOut.height) + gridGap;
    };

    if (page.layout === 'opening' && page.panels.length === 3) {
      placeFullRow(page.panels[0]!);
      placePairRow(page.panels[1]!, page.panels[2]!);
    } else if (page.layout === 'closing' && page.panels.length === 3) {
      placePairRow(page.panels[0]!, page.panels[1]!);
      placeFullRow(page.panels[2]!);
    } else {
      for (const panel of page.panels) {
        placeFullRow(panel);
      }
    }

    const contentBottom = Math.max(pad + headerHeight + 12, cursorY - gridGap);
    const totalHeight = Math.max(PAGE_MIN_HEIGHT, contentBottom + footerHeight + pad);
    const footerY = totalHeight - pad - footerHeight;

    return {
      preset,
      pageNumber: pageIndex + 1,
      pageCount: pages.length,
      width,
      height: totalHeight,
      scale: computeExportScale(width, totalHeight, 2),
      background: '#fffefb',
      rtl,
      manga,
      header: {
        kicker: '第 01 话',
        titleLines: [draft.title.trim() || '未命名漫画'],
        subtitle: '',
        height: headerHeight,
      },
      footer: {
        primary: String(pageIndex + 1).padStart(2, '0'),
        secondary: '',
        y: footerY,
        height: footerHeight,
      },
      panels,
      fallbackCount,
    };
  });
}

function sanitizeExportTitle(title: string): string {
  return (title.trim() || '未命名漫画')
    .replace(/[\\/:*?"<>|\u0000-\u001f]+/g, '-')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 40) || '未命名漫画';
}

export function exportFilename(draft: Pick<ComicDraft, 'title'>, preset: ExportPreset, pageNumber = 1, pageCount = 1): string {
  const safeTitle = sanitizeExportTitle(draft.title);
  if (preset === 'KR_STRIP') {
    return `映想漫画-${safeTitle}-长条.png`;
  }
  const modeLabel = preset === 'JP_PAGE' ? '日漫' : '国漫';
  const suffix = pageCount > 1 ? `第${String(pageNumber).padStart(2, '0')}页` : '整页';
  return `映想漫画-${safeTitle}-${modeLabel}${suffix}.png`;
}

export function exportPdfFilename(draft: Pick<ComicDraft, 'title'>, preset: ExportPreset): string {
  const safeTitle = sanitizeExportTitle(draft.title);
  if (preset === 'KR_STRIP') {
    return `映想漫画-${safeTitle}-长条.pdf`;
  }
  const modeLabel = preset === 'JP_PAGE' ? '日漫分页' : '国漫分页';
  return `映想漫画-${safeTitle}-${modeLabel}.pdf`;
}
