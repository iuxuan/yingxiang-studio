import { COMIC_FONT_FAMILY, layoutStripBalloons, layoutTemplatePages, type LayoutBalloon } from './comicLayout.ts';
import { artSources, artRegion, artSize, baselineY, cellBorder, folio, lineY, measureText, placeholder, type ComicLayoutPage } from './comicRender.ts';
import { panelLetteringPlacement, type ComicDraft } from './draft.ts';
import {
  clampArtRatio,
  defaultPanelArtRatio,
  EXPORT_BODY_FONT_FAMILY,
  EXPORT_SERIF_FONT_FAMILY,
  exportFilename,
  layoutPagedDocuments,
  layoutStripDocument,
  type ExportBalloonLayout,
  type ExportDocumentLayout,
  type ExportPanelLayout,
  type ExportPreset,
} from './exportLayout.ts';

export interface ExportedPngPage {
  id: string;
  pageNumber: number;
  pageCount: number;
  filename: string;
  width: number;
  height: number;
  logicalWidth: number;
  logicalHeight: number;
  scale: number;
  size: number;
  blob: Blob;
  url: string;
  fallbackCount: number;
}

export interface ComicPngExportResult {
  preset: ExportPreset;
  pages: ExportedPngPage[];
  fallbackCount: number;
  missingImageCount: number;
}

interface LoadedArtwork {
  image: HTMLImageElement;
  sx: number;
  sy: number;
  sw: number;
  sh: number;
}

function loadImageFromURL(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.decoding = 'async';
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(`Unable to load image: ${url}`));
    img.src = url;
  });
}

async function fetchImageFromAPI(url: string): Promise<HTMLImageElement> {
  const response = await fetch(url, { credentials: 'same-origin' });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const blob = await response.blob();
  const objectUrl = URL.createObjectURL(blob);
  try {
    return await loadImageFromURL(objectUrl);
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

async function loadPanelArtworks(
  draft: ComicDraft,
  accountId?: string,
): Promise<{ artworks: Map<string, LoadedArtwork | null>; ratios: Map<string, number>; missingImageCount: number }> {
  const artworks = new Map<string, LoadedArtwork | null>();
  const ratios = new Map<string, number>();
  let atlasPromise: Promise<HTMLImageElement> | null = null;
  let missingImageCount = 0;

  await Promise.all(draft.panels.map(async panel => {
    const sources = artSources(draft, panel, accountId);
    for (const { url, tile } of sources) {
      try {
        const image = tile === undefined
          ? await fetchImageFromAPI(url)
          : await (atlasPromise ??= loadImageFromURL(url));
        const region = artRegion(tile, image.naturalWidth, image.naturalHeight);
        artworks.set(panel.id, { image, ...region });
        const legacyRatio = tile === undefined ? clampArtRatio(region.sw, region.sh) : 1;
        ratios.set(panel.id, panelLetteringPlacement(panel) === 'BALLOON' ? region.sw / region.sh : legacyRatio);
        return;
      } catch {
        missingImageCount++;
      }
    }
    artworks.set(panel.id, null);
    const legacyAtlas = panelLetteringPlacement(panel) !== 'BALLOON' && sources.some(s => s.tile !== undefined);
    ratios.set(panel.id, legacyAtlas ? 1 : defaultPanelArtRatio(panel));
  }));

  return { artworks, ratios, missingImageCount };
}

function drawRoundedRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  radius: number,
) {
  const r = Math.max(0, Math.min(radius, w / 2, h / 2));
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function paintBalloon(ctx: CanvasRenderingContext2D, balloon: ExportBalloonLayout) {
  const { x, y, width, height, kind } = balloon;
  ctx.save();

  // Subtle elevation shadow matching reader.css
  ctx.shadowColor = 'rgba(0, 0, 0, 0.09)';
  ctx.shadowBlur = 4;
  ctx.shadowOffsetX = 0;
  ctx.shadowOffsetY = 1;

  if (kind === 'NARRATION') {
    drawRoundedRect(ctx, x, y, width, height, 3);
    ctx.fillStyle = 'rgba(255, 250, 240, 0.98)';
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.lineWidth = 1;
    ctx.strokeStyle = '#756c60';
    ctx.stroke();
    // Left warm-amber accent bar
    ctx.fillStyle = '#aa5b2c';
    ctx.fillRect(x, y, 3, height);
  } else if (kind === 'SFX') {
    drawRoundedRect(ctx, x, y, width, height, 6);
    ctx.fillStyle = 'rgba(255, 242, 228, 0.98)';
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.lineWidth = 1.5;
    ctx.strokeStyle = '#b95322';
    ctx.setLineDash([5, 3]);
    ctx.stroke();
    ctx.setLineDash([]);
  } else {
    drawRoundedRect(ctx, x, y, width, height, 14);
    ctx.fillStyle = 'rgba(255, 255, 255, 0.98)';
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.lineWidth = 1.5;
    ctx.strokeStyle = '#2f333a';
    ctx.stroke();
  }

  ctx.textAlign = 'left';
  ctx.textBaseline = 'top';
  ctx.font = balloon.labelFont;
  ctx.fillStyle = kind === 'NARRATION' ? '#8a4920' : kind === 'SFX' ? '#a64415' : '#6b5c4d';
  const textX = x + balloon.paddingX;
  const labelY = y + balloon.paddingY;
  ctx.fillText(balloon.label, textX, labelY);

  ctx.font = balloon.bodyFont;
  ctx.fillStyle = kind === 'SFX' ? '#5b260c' : '#252930';
  let lineY = labelY + balloon.labelLineHeight + 4;
  for (const row of balloon.lines) {
    if (row.length > 0) {
      ctx.fillText(row, textX, lineY);
    }
    lineY += balloon.bodyLineHeight;
  }

  ctx.restore();
}

function paintBalloons(ctx: CanvasRenderingContext2D, balloons: LayoutBalloon[]) {
  ctx.save();
  ctx.textAlign = 'center';
  ctx.textBaseline = 'alphabetic';
  ctx.lineWidth = 4.5;
  ctx.strokeStyle = 'black';
  for (const b of balloons) {
    const path = new Path2D(b.path);
    const inner = b.shape === 'INNER';
    ctx.fillStyle = inner ? 'black' : 'white';
    ctx.fill(path);
    ctx.stroke(path);
    ctx.fillStyle = inner ? 'white' : 'black';
    ctx.font = `700 ${b.fontSize}px ${COMIC_FONT_FAMILY}`;
    b.lines.forEach((line, i) => ctx.fillText(line, b.x, lineY(b, i)));
  }
  ctx.restore();
}

function paintTemplate(ctx: CanvasRenderingContext2D, page: ComicLayoutPage, number: number,
  artworks: ReadonlyMap<string, LoadedArtwork | null>) {
  ctx.textAlign = 'center';
  ctx.strokeStyle = '#111';
  for (const cell of page.cells) {
    const { panel, points, image, box } = cell;
    const art = artworks.get(panel.id);
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(points[0]!.x, points[0]!.y);
    for (const p of points.slice(1)) ctx.lineTo(p.x, p.y);
    ctx.closePath();
    ctx.clip();
    if (art) {
      ctx.drawImage(art.image, art.sx, art.sy, art.sw, art.sh, image.x, image.y, image.width, image.height);
    } else {
      ctx.fillStyle = '#f0eeeb';
      ctx.fillRect(box.x, box.y, box.width, box.height);
      ctx.fillStyle = '#55514c';
      ctx.font = `30px ${COMIC_FONT_FAMILY}`;
      ctx.textBaseline = 'alphabetic';
      ctx.fillText(placeholder(panel), box.x + box.width / 2, baselineY(box.y + box.height / 2, 30));
    }
    ctx.restore();
    ctx.lineWidth = 5;
    const border = cellBorder(cell);
    if (border) ctx.stroke(new Path2D(border));
  }
  ctx.lineWidth = 2;
  ctx.font = `20px ${COMIC_FONT_FAMILY}`;
  ctx.fillStyle = 'white';
  for (const { text, x, y } of folio(page, number)) {
    ctx.strokeText(text, x, y);
    ctx.fillText(text, x, y);
  }
  paintBalloons(ctx, page.balloons);
}

function paintPanel(
  ctx: CanvasRenderingContext2D,
  layout: ExportPanelLayout,
  artwork: LoadedArtwork | null,
  manga: boolean,
) {
  ctx.save();
  // Panel surface
  ctx.fillStyle = '#ffffff';
  ctx.fillRect(layout.x, layout.y, layout.width, layout.height);

  // Artwork area (contain — never crops or stretches)
  const { artBox } = layout;
  ctx.save();
  ctx.beginPath();
  ctx.rect(artBox.x, artBox.y, artBox.width, artBox.height);
  ctx.clip();

  if (artwork) {
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(artBox.x, artBox.y, artBox.width, artBox.height);
    const scale = Math.min(artBox.width / artwork.sw, artBox.height / artwork.sh);
    const drawW = artwork.sw * scale;
    const drawH = artwork.sh * scale;
    const drawX = artBox.x + (artBox.width - drawW) / 2;
    const drawY = artBox.y + (artBox.height - drawH) / 2;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(artwork.image, artwork.sx, artwork.sy, artwork.sw, artwork.sh, drawX, drawY, drawW, drawH);
  } else {
    ctx.fillStyle = '#f0eeeb';
    ctx.fillRect(artBox.x, artBox.y, artBox.width, artBox.height);
    ctx.fillStyle = '#55514c';
    ctx.font = layout.effectivePlacement === 'BALLOON'
      ? `${30 * artBox.width / 760}px ${COMIC_FONT_FAMILY}`
      : `400 15px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.textAlign = 'center';
    ctx.textBaseline = layout.effectivePlacement === 'BALLOON' ? 'alphabetic' : 'middle';
    const center = artBox.y + artBox.height / 2;
    ctx.fillText(
      layout.effectivePlacement === 'BALLOON' ? placeholder(layout.panel) : (layout.panel.generatedImage ? '图片不可用' : '待绘制'),
      artBox.x + artBox.width / 2,
      layout.effectivePlacement === 'BALLOON' ? baselineY(center, 30 * artBox.width / 760) : center,
    );
  }
  ctx.restore();

  if (layout.effectivePlacement === 'BALLOON') {
    const size = artSize(layout.panel, artwork);
    ctx.save();
    ctx.translate(artBox.x, artBox.y);
    ctx.scale(artBox.width / 760, artBox.width / 760);
    paintBalloons(ctx, layoutStripBalloons(layout.panel, size, 760, measureText));
    ctx.restore();
  }

  // Lettering container & balloons
  if (layout.letteringBox && layout.balloons.length > 0) {
    const isOverlay =
      layout.effectivePlacement === 'OVERLAY_TOP' || layout.effectivePlacement === 'OVERLAY_BOTTOM';
    if (!isOverlay) {
      ctx.fillStyle = '#fffdf9';
      ctx.fillRect(
        layout.letteringBox.x,
        layout.letteringBox.y,
        layout.letteringBox.width,
        layout.letteringBox.height,
      );
      ctx.fillStyle = '#e3ddd3';
      const separatorY =
        layout.effectivePlacement === 'ABOVE'
          ? layout.letteringBox.y + layout.letteringBox.height - 1
          : layout.letteringBox.y;
      ctx.fillRect(layout.letteringBox.x, separatorY, layout.letteringBox.width, 1);
    }

    for (const balloon of layout.balloons) {
      paintBalloon(ctx, balloon);
    }
  }

  // Crisp outer panel border
  const bw = layout.borderWidth;
  ctx.lineWidth = bw;
  ctx.strokeStyle = manga ? '#151515' : '#282828';
  ctx.strokeRect(layout.x + bw / 2, layout.y + bw / 2, layout.width - bw, layout.height - bw);
  ctx.restore();
}

function paintDocument(
  canvas: HTMLCanvasElement,
  doc: ExportDocumentLayout,
  artworks: ReadonlyMap<string, LoadedArtwork | null>,
  template?: ComicLayoutPage,
) {
  canvas.width = Math.round(doc.width * doc.scale);
  canvas.height = Math.round(doc.height * doc.scale);
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('浏览器当前不支持 Canvas 2D 导出。');

  ctx.save();
  ctx.scale(doc.scale, doc.scale);

  // Page paper background
  ctx.fillStyle = doc.background;
  ctx.fillRect(0, 0, doc.width, doc.height);

  if (template) {
    paintTemplate(ctx, template, doc.pageNumber, artworks);
    ctx.restore();
    return;
  }

  // Header
  if (doc.preset === 'KR_STRIP') {
    ctx.textAlign = 'center';
    ctx.textBaseline = 'top';
    ctx.fillStyle = '#90887b';
    ctx.font = `400 12px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.header.kicker, doc.width / 2, 36);

    ctx.fillStyle = '#252930';
    ctx.font = `600 30px ${EXPORT_SERIF_FONT_FAMILY}`;
    let titleY = 58;
    for (const line of doc.header.titleLines) {
      ctx.fillText(line, doc.width / 2, titleY);
      titleY += 44;
    }

    if (doc.header.subtitle) {
      ctx.fillStyle = '#8b847a';
      ctx.font = `400 13px ${EXPORT_BODY_FONT_FAMILY}`;
      ctx.fillText(doc.header.subtitle, doc.width / 2, titleY + 6);
    }
  } else {
    const pad = 18;
    ctx.textBaseline = 'middle';
    ctx.textAlign = 'left';
    ctx.fillStyle = '#272d35';
    ctx.font = `500 15px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.header.titleLines[0] ?? '未命名漫画', pad, pad + 11, doc.width - pad * 2 - 64);

    ctx.textAlign = 'right';
    ctx.fillStyle = '#92897b';
    ctx.font = `400 11px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.header.kicker, doc.width - pad, pad + 11);

    ctx.fillStyle = '#c5c0b8';
    ctx.fillRect(pad, pad + 26, doc.width - pad * 2, 1);
  }

  // Panels
  for (const panelLayout of doc.panels) {
    paintPanel(ctx, panelLayout, artworks.get(panelLayout.panel.id) ?? null, doc.manga);
  }

  // Footer
  ctx.textAlign = 'center';
  ctx.textBaseline = 'top';
  if (doc.preset === 'KR_STRIP') {
    ctx.fillStyle = '#6f695f';
    ctx.font = `400 16px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.footer.primary, doc.width / 2, doc.footer.y + 4);
    ctx.fillStyle = '#968f84';
    ctx.font = `400 13px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.footer.secondary, doc.width / 2, doc.footer.y + 38);
  } else {
    ctx.fillStyle = '#aaa194';
    ctx.font = `400 12px ${EXPORT_BODY_FONT_FAMILY}`;
    ctx.fillText(doc.footer.primary, doc.width / 2, doc.footer.y + 10);
  }

  ctx.restore();
}

function canvasToPngBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob(
      blob => {
        if (blob && blob.size > 0) resolve(blob);
        else reject(new Error('生成 PNG 图片失败，请重试或改用分页导出。'));
      },
      'image/png',
    );
  });
}

export interface RenderedComicCanvas {
  doc: ExportDocumentLayout;
  canvas: HTMLCanvasElement;
}

export async function renderComicCanvases(
  draft: ComicDraft,
  preset: ExportPreset,
  accountId?: string,
): Promise<{
  items: RenderedComicCanvas[];
  fallbackCount: number;
  missingImageCount: number;
}> {
  if (typeof document === 'undefined') {
    throw new Error('仅支持在浏览器环境中导出漫画成品。');
  }
  if (document.fonts?.ready) {
    await document.fonts.ready;
  }

  const { artworks, ratios, missingImageCount } = await loadPanelArtworks(draft, accountId);

  const templates = preset !== 'KR_STRIP' && draft.pageTemplates
    ? layoutTemplatePages(draft, preset, draft.panels.map(p => artSize(p, artworks.get(p.id))), measureText)
    : [];

  const docs =
    preset === 'KR_STRIP'
      ? [layoutStripDocument(draft, ratios, measureText)]
      : layoutPagedDocuments(draft, preset, ratios, measureText);

  const items: RenderedComicCanvas[] = docs.map(doc => {
    const canvas = document.createElement('canvas');
    paintDocument(canvas, doc, artworks, templates[doc.pageNumber - 1]);
    return { doc, canvas };
  });

  return {
    items,
    fallbackCount: docs.reduce((sum, doc) => sum + doc.fallbackCount, 0),
    missingImageCount,
  };
}

export async function renderComicPngExport(
  draft: ComicDraft,
  preset: ExportPreset,
  accountId?: string,
): Promise<ComicPngExportResult> {
  const { items, fallbackCount, missingImageCount } = await renderComicCanvases(draft, preset, accountId);

  const pages: ExportedPngPage[] = [];
  try {
    for (const { doc, canvas } of items) {
      const blob = await canvasToPngBlob(canvas);
      const url = URL.createObjectURL(blob);
      pages.push({
        id: `${doc.preset}-${doc.pageNumber}-${Date.now()}`,
        pageNumber: doc.pageNumber,
        pageCount: doc.pageCount,
        filename: exportFilename(draft, preset, doc.pageNumber, doc.pageCount),
        width: canvas.width,
        height: canvas.height,
        logicalWidth: doc.width,
        logicalHeight: doc.height,
        scale: doc.scale,
        size: blob.size,
        blob,
        url,
        fallbackCount: doc.fallbackCount,
      });
    }
  } catch (error) {
    for (const page of pages) URL.revokeObjectURL(page.url);
    throw error;
  }

  return {
    preset,
    pages,
    fallbackCount,
    missingImageCount,
  };
}

export function revokeExportedPages(pages: readonly ExportedPngPage[]) {
  for (const page of pages) {
    URL.revokeObjectURL(page.url);
  }
}

export function triggerPngDownload(page: Pick<ExportedPngPage, 'url' | 'filename'>) {
  const anchor = document.createElement('a');
  anchor.href = page.url;
  anchor.download = page.filename;
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
}
