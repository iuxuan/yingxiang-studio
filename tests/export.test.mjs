import test from 'node:test';
import assert from 'node:assert/strict';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { createSampleDraft, NO_SAMPLE_SKETCH } from '../src/comic/draft.ts';
import { composeReadingPages } from '../src/comic/reading.ts';
import {
  computeExportScale,
  estimateTextWidth,
  exportFilename,
  exportPdfFilename,
  layoutExportPanel,
  layoutPagedDocuments,
  layoutStripDocument,
  MAX_EXPORT_CANVAS_AREA,
  MAX_EXPORT_CANVAS_HEIGHT,
  PAGE_MIN_HEIGHT,
  wrapTextLines,
} from '../src/comic/exportLayout.ts';
import {
  buildPdfDocument,
  computePdfPagePoints,
  encodePdfUtf16Hex,
  MAX_PDF_PAGE_POINTS,
} from '../src/comic/exportPdf.ts';

test('文本换行保留全部字符、换行与表情，不截断、不加省略号并安全折断超长英文', () => {
  const font = '400 17px sans-serif';
  const measure = seg => estimateTextWidth(seg, font);

  const longChinese = '雨后的纸船轻轻晃动。'.repeat(50);
  const zhLines = wrapTextLines(longChinese, 200, measure);
  assert.ok(zhLines.length > 20);
  assert.equal(zhLines.join(''), longChinese);
  assert.ok(zhLines.every(line => measure(line) <= 200 + 17));
  assert.ok(!zhLines.join('').includes('…'));

  const unbroken = 'SuperLongUnbrokenEnglishIdentifierForComicPngExport20261202XYZ';
  const enLines = wrapTextLines(unbroken, 120, measure);
  assert.ok(enLines.length >= 4);
  assert.equal(enLines.join(''), unbroken);

  const multiline = '第一行\n\n第三行 😀🎉🚀 <b>HTML</b>';
  const multiLines = wrapTextLines(multiline, 240, measure);
  assert.equal(multiLines[0], '第一行');
  assert.equal(multiLines[1], '');
  assert.ok(multiLines.slice(2).join('').includes('😀🎉🚀 <b>HTML</b>'));
});

test('单格导出布局默认画外下方不遮挡画面，画内超高自动退让且不写回草稿', () => {
  const draft = createCampusSampleDraft();
  // 模拟未设置文字位置的旧作品。
  for (const panel of draft.panels) delete panel.letteringPlacement;
  const panel = draft.panels[0];
  assert.equal('letteringPlacement' in panel, false);

  const defaultLayout = layoutExportPanel({
    panel,
    index: 0,
    characters: draft.characters,
    x: 24,
    y: 100,
    width: 712,
    artRatio: 4 / 3,
    variant: 'strip',
    borderWidth: 1,
    measureText: estimateTextWidth,
  });
  assert.equal(defaultLayout.preferredPlacement, 'BELOW');
  assert.equal(defaultLayout.effectivePlacement, 'BELOW');
  assert.equal(defaultLayout.fellBack, false);
  assert.equal('letteringPlacement' in panel, false);
  assert.ok(defaultLayout.letteringBox);
  assert.ok(defaultLayout.letteringBox.y >= defaultLayout.artBox.y + defaultLayout.artBox.height);

  panel.letteringPlacement = 'ABOVE';
  const aboveLayout = layoutExportPanel({
    panel,
    index: 0,
    characters: draft.characters,
    x: 24,
    y: 100,
    width: 712,
    artRatio: 4 / 3,
    variant: 'strip',
    borderWidth: 1,
    measureText: estimateTextWidth,
  });
  assert.equal(aboveLayout.effectivePlacement, 'ABOVE');
  assert.ok(aboveLayout.letteringBox);
  assert.ok(aboveLayout.letteringBox.y + aboveLayout.letteringBox.height <= aboveLayout.artBox.y);

  panel.letteringPlacement = 'OVERLAY_TOP';
  const shortOverlay = layoutExportPanel({
    panel,
    index: 0,
    characters: draft.characters,
    x: 24,
    y: 100,
    width: 712,
    artRatio: 1,
    variant: 'strip',
    borderWidth: 1,
    measureText: estimateTextWidth,
  });
  assert.equal(shortOverlay.effectivePlacement, 'OVERLAY_TOP');
  assert.equal(shortOverlay.fellBack, false);
  assert.equal(shortOverlay.height, shortOverlay.artBox.height + 2);

  panel.letteringPlacement = 'OVERLAY_BOTTOM';
  panel.dialogues = [
    { id: crypto.randomUUID(), speakerId: draft.characters[0].id, kind: 'SPEECH', text: '雨后的长对白内容测试。'.repeat(25) },
    { id: crypto.randomUUID(), speakerId: null, kind: 'SFX', text: '哗啦——' },
    { id: crypto.randomUUID(), speakerId: null, kind: 'NARRATION', text: '   ' },
  ];
  const fallbackLayout = layoutExportPanel({
    panel,
    index: 0,
    characters: draft.characters,
    x: 24,
    y: 100,
    width: 712,
    artRatio: 4 / 3,
    variant: 'strip',
    borderWidth: 1,
    measureText: estimateTextWidth,
  });
  assert.equal(fallbackLayout.preferredPlacement, 'OVERLAY_BOTTOM');
  assert.equal(fallbackLayout.effectivePlacement, 'BELOW');
  assert.equal(fallbackLayout.fellBack, true);
  assert.equal(panel.letteringPlacement, 'OVERLAY_BOTTOM');
  assert.equal(fallbackLayout.balloons.length, 2, '空白条不应生成空气泡');
  assert.equal(fallbackLayout.balloons[1].kind, 'SFX');
  assert.equal(fallbackLayout.balloons[1].label, '音效');
  assert.ok(fallbackLayout.letteringBox.y >= fallbackLayout.artBox.y + fallbackLayout.artBox.height);
});

test('长条 PNG 布局保序无重叠，极端长文本安全限制缩放倍率在浏览器画布上限内', () => {
  const draft = createCampusSampleDraft();
  draft.panels[4].dialogues = [];
  draft.panels[5].sketchIndex = NO_SAMPLE_SKETCH;
  const doc = layoutStripDocument(draft, new Map([[draft.panels[0].id, 4 / 3]]));
  assert.equal(doc.preset, 'KR_STRIP');
  assert.equal(doc.panels.length, 8);
  assert.equal(doc.panels[4].letteringBox, null);
  assert.equal(doc.panels[2].width, Math.round((doc.width - 48) * 0.8), '特写格沿用 80% 居中宽度');
  for (let i = 1; i < doc.panels.length; i++) {
    const prev = doc.panels[i - 1];
    const curr = doc.panels[i];
    assert.ok(curr.y > prev.y + prev.height, `panel ${i} overlapped panel ${i - 1}`);
  }
  assert.ok(doc.footer.y >= doc.panels[7].y + doc.panels[7].height);

  // Stress test: 8 panels × 500 Chinese characters each
  const heavy = createSampleDraft();
  for (const panel of heavy.panels) {
    panel.dialogues = [{ id: crypto.randomUUID(), speakerId: null, kind: 'NARRATION', text: '长'.repeat(500) }];
  }
  const heavyDoc = layoutStripDocument(heavy, new Map());
  assert.ok(heavyDoc.scale >= 1 && heavyDoc.scale <= 2);
  assert.ok(heavyDoc.height * heavyDoc.scale <= MAX_EXPORT_CANVAS_HEIGHT + 1);
  assert.ok(heavyDoc.width * heavyDoc.height * heavyDoc.scale * heavyDoc.scale <= MAX_EXPORT_CANVAS_AREA + 1);
  assert.equal(computeExportScale(760, 4000, 2), 2);
});

test('国漫与日漫分页导出与阅读分组一致，日漫右到左格序且不反转对白数组，长页自动增高不裁切', () => {
  const draft = createCampusSampleDraft();
  delete draft.pageTemplates; // 旧版分页
  // 模拟未设置文字位置的旧作品。
  for (const panel of draft.panels) delete panel.letteringPlacement;
  draft.panels[1].dialogues.push({ id: crypto.randomUUID(), speakerId: null, kind: 'SFX', text: '咔嚓' });
  draft.panels[5].dialogues = [
    { id: crypto.randomUUID(), speakerId: null, kind: 'NARRATION', text: '雨后银杏道。'.repeat(80) },
  ];
  const expectedPages = composeReadingPages(draft.panels);

  const cnDocs = layoutPagedDocuments(draft, 'CN_PAGE', new Map());
  const jpDocs = layoutPagedDocuments(draft, 'JP_PAGE', new Map());
  assert.equal(cnDocs.length, expectedPages.length);
  assert.equal(jpDocs.length, expectedPages.length);

  // Page 1 is layout-opening: panel[0] full row, panel[1] & panel[2] two-column row
  const [, cnP1, cnP2] = cnDocs[0].panels;
  const [, jpP1, jpP2] = jpDocs[0].panels;
  assert.ok(cnP1.x < cnP2.x, '国漫彩页双列行应左到右排列');
  assert.ok(jpP1.x > jpP2.x, '日漫页漫双列行应右到左排列');
  assert.equal(jpDocs[0].manga, true);
  assert.equal(jpP1.borderWidth, 2);
  assert.deepEqual(
    jpP1.balloons.map(b => b.id),
    draft.panels[1].dialogues.map(d => d.id),
    '日漫模式不得反转格内对白顺序',
  );

  // Long solo page expands beyond PAGE_MIN_HEIGHT and keeps footer below panel
  const longPage = cnDocs.find(doc => doc.panels.some(p => p.panel.id === draft.panels[5].id));
  assert.ok(longPage);
  assert.equal(longPage.panels.length, 1);
  assert.ok(longPage.height >= PAGE_MIN_HEIGHT);
  const soloPanel = longPage.panels[0];
  assert.ok(longPage.footer.y >= soloPanel.y + soloPanel.height);
});

test('导出文件名清理非法路径字符并区分长条与分页版式', () => {
  assert.equal(exportFilename({ title: '雨后/纸船:第1话?' }, 'KR_STRIP', 1, 1), '映想漫画-雨后-纸船-第1话--长条.png');
  assert.equal(exportFilename({ title: '雨后的纸船' }, 'CN_PAGE', 2, 4), '映想漫画-雨后的纸船-国漫第02页.png');
  assert.equal(exportFilename({ title: '   ' }, 'JP_PAGE', 1, 3), '映想漫画-未命名漫画-日漫第01页.png');
  assert.equal(exportPdfFilename({ title: '雨后/纸船' }, 'KR_STRIP'), '映想漫画-雨后-纸船-长条.pdf');
  assert.equal(exportPdfFilename({ title: '雨后的纸船' }, 'CN_PAGE'), '映想漫画-雨后的纸船-国漫分页.pdf');
  assert.equal(exportPdfFilename({ title: '   ' }, 'JP_PAGE'), '映想漫画-未命名漫画-日漫分页.pdf');
});

test('多页 PDF 1.4 编码器生成合法 xref 偏移、UTF-16BE 中文标题、L2R/R2L 装订与页尺寸上限保护', () => {
  const minimalJpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46, 0xff, 0xd9]);

  // UTF-16BE title encoding
  assert.equal(encodePdfUtf16Hex('漫画'), '<FEFF6F2B753B>');

  // Point conversion & ISO 14400 pt page cap
  assert.deepEqual(computePdfPagePoints(800, 1200), { width: 600, height: 900 });
  const capped = computePdfPagePoints(760, 30000);
  assert.ok(capped.height <= MAX_PDF_PAGE_POINTS);
  assert.ok(capped.width > 0);

  // Multi-page Japanese RTL PDF
  const jpPdf = buildPdfDocument([
    { jpegBytes: minimalJpeg, pixelWidth: 1560, pixelHeight: 2200, logicalWidth: 780, logicalHeight: 1100 },
    { jpegBytes: minimalJpeg, pixelWidth: 1560, pixelHeight: 2600, logicalWidth: 780, logicalHeight: 1300 },
  ], { title: '学姐，社团还招人吗？', rtl: true, createdAt: new Date('2026-12-03T05:00:00Z') });

  const text = new TextDecoder('latin1').decode(jpPdf);
  assert.ok(text.startsWith('%PDF-1.4\n'));
  assert.ok(text.includes('/ViewerPreferences << /Direction /R2L >>'));
  assert.ok(text.includes('/Count 2'));
  assert.ok(text.includes('/MediaBox [0 0 585 825]'));
  assert.ok(text.includes('/MediaBox [0 0 585 975]'));
  assert.ok(text.includes('/Filter /DCTDecode'));
  assert.ok(text.includes(encodePdfUtf16Hex('学姐，社团还招人吗？')));
  assert.ok(text.endsWith('%%EOF\n'));

  // Verify every single xref byte offset points directly to `<id> 0 obj`!
  const xrefMatch = text.match(/startxref\n(\d+)\n%%EOF/);
  assert.ok(xrefMatch);
  const startXref = Number(xrefMatch[1]);
  assert.equal(text.slice(startXref, startXref + 4), 'xref');
  const entries = [...text.slice(startXref).matchAll(/^(\d{10}) 00000 n $/gm)];
  assert.equal(entries.length, 9); // 3 base objs + 2 pages × 3 objs
  entries.forEach((entry, idx) => {
    const offset = Number(entry[1]);
    assert.ok(text.slice(offset, offset + 12).startsWith(`${idx + 1} 0 obj\n`), `xref offset mismatch for obj ${idx + 1}`);
  });

  // Chinese L2R PDF
  const cnPdf = buildPdfDocument([
    { jpegBytes: minimalJpeg, pixelWidth: 1560, pixelHeight: 2200, logicalWidth: 780, logicalHeight: 1100 },
  ], { title: '国漫测试', rtl: false });
  assert.ok(new TextDecoder('latin1').decode(cnPdf).includes('/Direction /L2R'));

  // Reject empty pages or non-JPEG payloads
  assert.throws(() => buildPdfDocument([]), /至少需要一页/);
  assert.throws(() => buildPdfDocument([
    { jpegBytes: new Uint8Array([1, 2, 3, 4]), pixelWidth: 100, pixelHeight: 100, logicalWidth: 100, logicalHeight: 100 },
  ]), /有效的 JPEG/);
});
