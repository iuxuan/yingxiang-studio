import type { ComicDraft } from './draft.ts';
import { exportPdfFilename, type ExportPreset } from './exportLayout.ts';
import { renderComicCanvases } from './exportPng.ts';

/** ISO 32000-1 limits PDF user-space page dimensions to 14,400 pt (200 in). */
export const MAX_PDF_PAGE_POINTS = 14400;
const CSS_PX_TO_PDF_PT = 0.75; // 72 pt/in ÷ 96 px/in

export interface PdfImagePage {
  jpegBytes: Uint8Array;
  pixelWidth: number;
  pixelHeight: number;
  logicalWidth: number;
  logicalHeight: number;
}

export interface PdfBuildOptions {
  title?: string;
  creator?: string;
  rtl?: boolean;
  createdAt?: Date;
}

export interface ExportedPdfPreviewPage {
  id: string;
  pageNumber: number;
  pageCount: number;
  width: number;
  height: number;
  logicalWidth: number;
  logicalHeight: number;
  scale: number;
  url: string;
}

export interface ComicPdfExportResult {
  preset: ExportPreset;
  filename: string;
  rtl: boolean;
  pageCount: number;
  size: number;
  blob: Blob;
  url: string;
  previews: ExportedPdfPreviewPage[];
  fallbackCount: number;
  missingImageCount: number;
}

const asciiEncoder = new TextEncoder();

function encodeAscii(text: string): Uint8Array {
  return asciiEncoder.encode(text);
}

/** Encode arbitrary Unicode strings (e.g. Chinese comic titles) as PDF UTF-16BE hex strings. */
export function encodePdfUtf16Hex(text: string): string {
  let hex = 'FEFF';
  for (let i = 0; i < text.length; i++) {
    hex += text.charCodeAt(i).toString(16).toUpperCase().padStart(4, '0');
  }
  return `<${hex}>`;
}

function formatPdfDate(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `D:${date.getUTCFullYear()}${pad(date.getUTCMonth() + 1)}${pad(date.getUTCDate())}${pad(date.getUTCHours())}${pad(date.getUTCMinutes())}${pad(date.getUTCSeconds())}Z`;
}

export function computePdfPagePoints(logicalWidth: number, logicalHeight: number): { width: number; height: number } {
  const rawW = Math.max(72, logicalWidth * CSS_PX_TO_PDF_PT);
  const rawH = Math.max(72, logicalHeight * CSS_PX_TO_PDF_PT);
  const maxDim = Math.max(rawW, rawH);
  const shrink = maxDim > MAX_PDF_PAGE_POINTS ? MAX_PDF_PAGE_POINTS / maxDim : 1;
  return {
    width: Math.round(rawW * shrink * 100) / 100,
    height: Math.round(rawH * shrink * 100) / 100,
  };
}

function isValidJpegBytes(bytes: Uint8Array): boolean {
  return bytes.length >= 4
    && bytes[0] === 0xff
    && bytes[1] === 0xd8
    && bytes[bytes.length - 2] === 0xff
    && bytes[bytes.length - 1] === 0xd9;
}

/**
 * Pure TypeScript PDF 1.4 generator embedding baseline JPEG pages natively via /DCTDecode.
 * Zero third-party dependencies, exact xref byte offsets, UTF-16BE title metadata, and
 * standard /ViewerPreferences << /Direction /R2L | /L2R >> for Japanese & Chinese page order.
 */
export function buildPdfDocument(pages: readonly PdfImagePage[], options: PdfBuildOptions = {}): Uint8Array {
  if (!pages.length) {
    throw new Error('至少需要一页画面才能生成 PDF 文件。');
  }
  for (let i = 0; i < pages.length; i++) {
    const page = pages[i]!;
    if (!isValidJpegBytes(page.jpegBytes)) {
      throw new Error(`第 ${i + 1} 页不是有效的 JPEG 图像数据。`);
    }
    if (!(page.pixelWidth > 0) || !(page.pixelHeight > 0)) {
      throw new Error(`第 ${i + 1} 页图像尺寸无效。`);
    }
  }

  const chunks: Uint8Array[] = [];
  let byteLength = 0;
  const pushBytes = (bytes: Uint8Array) => {
    chunks.push(bytes);
    byteLength += bytes.length;
  };
  const pushAscii = (text: string) => pushBytes(encodeAscii(text));

  // Header with recommended binary comment bytes (>127) per ISO 32000-1 §7.5.2.
  pushBytes(new Uint8Array([
    0x25, 0x50, 0x44, 0x46, 0x2d, 0x31, 0x2e, 0x34, 0x0a, // %PDF-1.4\n
    0x25, 0xe2, 0xe3, 0xcf, 0xd3, 0x0a, // %âãÏÓ\n
  ]));

  const pageCount = pages.length;
  // Object IDs:
  // 1 = Catalog, 2 = Pages, 3 = Info
  // For page i (0-based): img = 4 + 3*i, content = 5 + 3*i, page = 6 + 3*i
  const totalObjects = 3 + pageCount * 3;
  const offsets: number[] = new Array(totalObjects + 1).fill(0);
  const pageIds: number[] = [];
  for (let i = 0; i < pageCount; i++) {
    pageIds.push(6 + i * 3);
  }

  const writeObject = (id: number, body: () => void) => {
    offsets[id] = byteLength;
    pushAscii(`${id} 0 obj\n`);
    body();
    pushAscii('\nendobj\n');
  };

  // 1: Catalog with L2R / R2L binding direction
  const direction = options.rtl ? '/R2L' : '/L2R';
  writeObject(1, () => {
    pushAscii(`<< /Type /Catalog /Pages 2 0 R /ViewerPreferences << /Direction ${direction} >> >>`);
  });

  // 2: Pages tree root
  writeObject(2, () => {
    pushAscii(`<< /Type /Pages /Kids [${pageIds.map(id => `${id} 0 R`).join(' ')}] /Count ${pageCount} >>`);
  });

  // 3: Document Info metadata
  const titleHex = encodePdfUtf16Hex(options.title?.trim() || '未命名漫画');
  const creatorHex = encodePdfUtf16Hex(options.creator?.trim() || '映想漫画');
  const dateStr = formatPdfDate(options.createdAt ?? new Date());
  writeObject(3, () => {
    pushAscii(`<< /Title ${titleHex} /Creator ${creatorHex} /Producer (Yingxiang Studio PDF 1.4) /CreationDate (${dateStr}) >>`);
  });

  // 4..N: Per-page Image XObject, Content stream, and Page object
  for (let i = 0; i < pageCount; i++) {
    const page = pages[i]!;
    const imgId = 4 + i * 3;
    const contentId = 5 + i * 3;
    const pageId = 6 + i * 3;
    const { width: ptW, height: ptH } = computePdfPagePoints(page.logicalWidth, page.logicalHeight);
    const ptWStr = Number.isInteger(ptW) ? String(ptW) : ptW.toFixed(2);
    const ptHStr = Number.isInteger(ptH) ? String(ptH) : ptH.toFixed(2);

    writeObject(imgId, () => {
      pushAscii(
        `<< /Type /XObject /Subtype /Image /Width ${Math.round(page.pixelWidth)} /Height ${Math.round(page.pixelHeight)} `
        + `/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${page.jpegBytes.length} >>\nstream\n`,
      );
      pushBytes(page.jpegBytes);
      pushAscii('\nendstream');
    });

    const contentStream = encodeAscii(`q\n${ptWStr} 0 0 ${ptHStr} 0 0 cm\n/Im0 Do\nQ\n`);
    writeObject(contentId, () => {
      pushAscii(`<< /Length ${contentStream.length} >>\nstream\n`);
      pushBytes(contentStream);
      pushAscii('endstream');
    });

    writeObject(pageId, () => {
      pushAscii(
        `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${ptWStr} ${ptHStr}] `
        + `/Resources << /ProcSet [/PDF /ImageC] /XObject << /Im0 ${imgId} 0 R >> >> /Contents ${contentId} 0 R >>`,
      );
    });
  }

  // Exact byte-offset xref table
  const xrefOffset = byteLength;
  pushAscii(`xref\n0 ${totalObjects + 1}\n`);
  pushAscii('0000000000 65535 f \n');
  for (let id = 1; id <= totalObjects; id++) {
    pushAscii(`${String(offsets[id]!).padStart(10, '0')} 00000 n \n`);
  }
  pushAscii(`trailer\n<< /Size ${totalObjects + 1} /Root 1 0 R /Info 3 0 R >>\nstartxref\n${xrefOffset}\n%%EOF\n`);

  const output = new Uint8Array(byteLength);
  let cursor = 0;
  for (const chunk of chunks) {
    output.set(chunk, cursor);
    cursor += chunk.length;
  }
  return output;
}

function canvasToJpegBlob(canvas: HTMLCanvasElement, quality = 0.92): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob(
      blob => {
        if (blob && blob.size > 0) resolve(blob);
        else reject(new Error('生成 PDF 页面图像失败，请重试。'));
      },
      'image/jpeg',
      quality,
    );
  });
}

export async function renderComicPdfExport(
  draft: ComicDraft,
  preset: ExportPreset,
  accountId?: string,
): Promise<ComicPdfExportResult> {
  const { items, fallbackCount, missingImageCount } = await renderComicCanvases(draft, preset, accountId);

  const pdfPages: PdfImagePage[] = [];
  const previews: ExportedPdfPreviewPage[] = [];
  try {
    for (const { doc, canvas } of items) {
      const jpegBlob = await canvasToJpegBlob(canvas, 0.92);
      const jpegBytes = new Uint8Array(await jpegBlob.arrayBuffer());
      pdfPages.push({
        jpegBytes,
        pixelWidth: canvas.width,
        pixelHeight: canvas.height,
        logicalWidth: doc.width,
        logicalHeight: doc.height,
      });
      previews.push({
        id: `pdf-${doc.preset}-${doc.pageNumber}-${Date.now()}`,
        pageNumber: doc.pageNumber,
        pageCount: doc.pageCount,
        width: canvas.width,
        height: canvas.height,
        logicalWidth: doc.width,
        logicalHeight: doc.height,
        scale: doc.scale,
        url: URL.createObjectURL(jpegBlob),
      });
    }

    const rtl = preset === 'JP_PAGE';
    const pdfBytes = buildPdfDocument(pdfPages, {
      title: draft.title.trim() || '未命名漫画',
      creator: '映想漫画',
      rtl,
    });
    const pdfBuffer = new Uint8Array(pdfBytes).buffer;
    const blob = new Blob([pdfBuffer], { type: 'application/pdf' });
    const url = URL.createObjectURL(blob);
    return {
      preset,
      filename: exportPdfFilename(draft, preset),
      rtl,
      pageCount: pdfPages.length,
      size: blob.size,
      blob,
      url,
      previews,
      fallbackCount,
      missingImageCount,
    };
  } catch (error) {
    for (const preview of previews) URL.revokeObjectURL(preview.url);
    throw error;
  }
}

export function revokeExportedPdf(result: ComicPdfExportResult) {
  URL.revokeObjectURL(result.url);
  for (const preview of result.previews) {
    URL.revokeObjectURL(preview.url);
  }
}

export function triggerPdfDownload(result: Pick<ComicPdfExportResult, 'url' | 'filename'>) {
  const anchor = document.createElement('a');
  anchor.href = result.url;
  anchor.download = result.filename;
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
}
