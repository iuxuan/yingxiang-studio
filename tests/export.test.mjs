import test from 'node:test';
import assert from 'node:assert/strict';
import { createCampusSampleDraft } from '../src/comic/campusSample.ts';
import { createSampleDraft, NO_SAMPLE_SKETCH } from '../src/comic/draft.ts';
import { composeReadingPages } from '../src/comic/reading.ts';
import {
  computeExportScale,
  estimateTextWidth,
  exportFilename,
  layoutExportPanel,
  layoutPagedDocuments,
  layoutStripDocument,
  MAX_EXPORT_CANVAS_AREA,
  MAX_EXPORT_CANVAS_HEIGHT,
  PAGE_MIN_HEIGHT,
  wrapTextLines,
} from '../src/comic/exportLayout.ts';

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
});
