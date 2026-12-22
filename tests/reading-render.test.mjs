import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { createSSRApp, h } from 'vue';
import { renderToString } from '@vue/server-renderer';

test('三种版式实际渲染 Vue 组件，默认画外下方、区分类型标签、空白条不生空气泡且转义 HTML', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false }, appType: 'custom' });
  try {
    const { default: Reader } = await server.ssrLoadModule('/src/comic/components/ReaderPreview.vue');
    const { default: StoryboardEditor } = await server.ssrLoadModule('/src/comic/components/StoryboardEditor.vue');
    const { default: ComicExportDialog } = await server.ssrLoadModule('/src/comic/components/ComicExportDialog.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');
    const { applyReadingPreset, readingPresets } = await server.ssrLoadModule('/src/comic/reading.ts');
    for (const preset of readingPresets) {
      const draft = createCampusSampleDraft();
      delete draft.pageTemplates; // 旧版分页
      delete draft.panels[0].letteringPlacement; // 旧稿缺省位置
      applyReadingPreset(draft, preset.id);
      const narrationId = crypto.randomUUID();
      const sfxId = crypto.randomUUID();
      const blankId = crypto.randomUUID();
      draft.panels[0].dialogues = [
        { id: narrationId, speakerId: null, kind: 'NARRATION', text: '<img src=x onerror=alert(1)>测试' },
        { id: sfxId, speakerId: null, kind: 'SFX', text: '哗啦——' },
        { id: blankId, speakerId: null, kind: 'NARRATION', text: '   ' },
      ];
      draft.panels[1].letteringPlacement = 'ABOVE';
      draft.panels[2].letteringPlacement = 'OVERLAY_TOP';
      draft.panels[3].letteringPlacement = 'OVERLAY_BOTTOM';
      draft.panels[4].dialogues = [];
      const app = createSSRApp({ render: () => h(Reader, { draft, warnings: [] }) });
      app.provide(authKey, { state: { user: null } });
      const html = await renderToString(app);
      assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;测试'));
      assert.ok(!html.includes('<img src=x onerror'));
      assert.ok(!html.includes(draft.panels[0].action));
      assert.ok(html.includes('data-lettering-effective="BELOW"'));
      assert.ok(html.includes('placement-above'));
      assert.ok(html.includes('placement-overlay_top'));
      assert.ok(html.includes('placement-overlay_bottom'));
      assert.ok(html.includes('kind-sfx'));
      assert.ok(html.includes('>音效<'));
      assert.ok(!html.includes('thought'));
      // Blank dialogue line must not render an empty balloon in reading mode.
      assert.ok(html.includes(`data-dialogue-id="${narrationId}"`));
      assert.ok(html.includes(`data-dialogue-id="${sfxId}"`));
      assert.ok(!html.includes(`data-dialogue-id="${blankId}"`));
      assert.equal(draft.panels[0].letteringPlacement, undefined);
      assert.ok(html.includes(preset.id === 'KR_STRIP' ? 'webtoon-chapter' : 'comic-page-swiper'));
      if (preset.id === 'JP_PAGE') assert.ok(html.includes('page-order-rtl'));
    }

    const editDraft = createCampusSampleDraft();
    editDraft.panels[0].dialogues.push({ id: crypto.randomUUID(), speakerId: null, kind: 'SFX', text: '   ' });
    const editorApp = createSSRApp({
      render: () => h(StoryboardEditor, { draft: editDraft, panel: editDraft.panels[0], index: 0 }),
    });
    editorApp.provide(authKey, { state: { user: null, busy: false } });
    const editorHtml = await renderToString(editorApp);
    assert.ok(editorHtml.includes('本格文字位置'));
    assert.ok(editorHtml.includes('画外下方'));
    assert.ok(editorHtml.includes('画外上方'));
    assert.ok(editorHtml.includes('画内顶部'));
    assert.ok(editorHtml.includes('画内底部'));
    assert.ok(editorHtml.includes('aria-label="新增对白"'));
    assert.ok(editorHtml.includes('aria-label="上移第 1 条对白"'));
    assert.ok(editorHtml.includes('aria-label="删除第 2 条对白"'));
    assert.ok(editorHtml.includes('空白条编辑时保留，阅读预览中不会显示空气泡'));
    assert.equal(editDraft.panels[0].letteringPlacement, 'BALLOON');
    assert.ok(editorHtml.includes('画内气泡'));
    assert.ok(editorHtml.includes('移动气泡'));
    assert.ok(!editorHtml.includes('dominant-baseline'));

    const exportApp = createSSRApp({
      render: () => h(ComicExportDialog, { draft: editDraft }),
    });
    exportApp.provide(authKey, { state: { user: null, busy: false } });
    const exportHtml = await renderToString(exportApp);
    assert.ok(exportHtml.includes('导出漫画 PNG'));
    assert.ok(exportHtml.includes('PDF'));
    assert.ok(exportHtml.includes('长条 PNG（整话单图）'));
    assert.ok(exportHtml.includes('国漫分页 PNG'));
    assert.ok(exportHtml.includes('日漫分页 PNG'));
    assert.ok(exportHtml.includes('下载 JSON 草稿备份'));
    assert.ok(exportHtml.includes('不调用 AI 生成接口'));
  } finally { await server.close(); }
});

test('模板页与画内条漫共用 SVG，旧分页保留网格，导出保持页面比例', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false }, appType: 'custom' });
  try {
    const load = name => server.ssrLoadModule('/src/comic/' + name);
    const { default: Reader } = await load('components/ImmersiveReader.vue');
    const { default: Page } = await load('components/ComicPage.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await load('campusSample.ts');
    const { applyReadingPreset } = await load('reading.ts');
    const { layoutPagedDocuments, layoutStripDocument } = await load('exportLayout.ts');
    const { computePdfPagePoints } = await load('exportPdf.ts');
    const draft = createCampusSampleDraft();
    delete draft.pageTemplates; // 旧版分页
    const render = component => {
      const app = createSSRApp({ render: () => h(component, { draft }) });
      app.provide(authKey, { state: { user: null } });
      return renderToString(app);
    };
    applyReadingPreset(draft, 'JP_PAGE');
    const { default: Settings } = await load('components/ReadingSettings.vue');
    assert.match(await render(Settings), /当前为旧版排版.*启用分格模板/);
    assert.ok(!('pageTemplates' in draft));
    assert.match(await render(Reader), /comic-page-grid/);
    draft.pageTemplates = ['FIVE_SLANT', 'THREE_CLOSE'];
    const settings = await render(Settings);
    assert.match(settings, /aria-label="五格·斜切"[^>]*aria-pressed="true"/);
    assert.match(settings, /points="1200,0 0,0 0,1700 1200,1700"/);
    assert.equal((settings.match(/ disabled/g) ?? []).length, 4);
    assert.match(settings, /恢复旧版排版/);
    draft.panels[0].dialogues = [{ id: 'example', kind: 'SPEECH', text: '<甲&乙>' }];
    const page = await render(Page);
    assert.equal((page.match(/role="img"/g) ?? []).length, 5);
    assert.match(page, /viewBox="0 0 1200 1700"/i);
    assert.match(page, /&lt;甲&amp;乙&gt;<\/text>/);
    assert.doesNotMatch(page, /<甲&乙>/);
    const reader = await render(Reader);
    assert.doesNotMatch(reader, /comic-page-grid|comic-sheet-heading/);
    assert.equal(new Set([...reader.matchAll(/<clipPath id="([^"]+)"/g)].map(m => m[1])).size, 8);
    const docs = layoutPagedDocuments(draft, 'JP_PAGE', new Map());
    assert.deepEqual(docs.map(d => [d.width, d.height, d.scale]), [[1200, 1700, 2], [1200, 1700, 2]]);
    assert.deepEqual(computePdfPagePoints(docs[0].width, docs[0].height), { width: 900, height: 1275 });
    applyReadingPreset(draft, 'KR_STRIP');
    for (const p of draft.panels) p.letteringPlacement = 'BALLOON';
    assert.doesNotMatch(await render(Settings), /分格模板/);
    const strip = await render(Reader);
    assert.match(strip, /&lt;甲&amp;乙&gt;<\/text>/);
    assert.doesNotMatch(strip, /<figcaption|comic-lettering/);
    assert.ok(layoutStripDocument(draft, new Map()).panels.every(p => !p.letteringBox));
  } finally {
    await server.close();
  }
});

test('分格编辑只绘制第二页选中格，旧位置不影响预览且不写回', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false }, appType: 'custom' });
  try {
    const { default: Editor } = await server.ssrLoadModule('/src/comic/components/StoryboardEditor.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');
    const { applyReadingPreset } = await server.ssrLoadModule('/src/comic/reading.ts');
    const draft = createCampusSampleDraft();
    applyReadingPreset(draft, 'JP_PAGE');
    draft.pageTemplates = ['FIVE_SLANT', 'THREE_CLOSE'];
    const panel = draft.panels[6];
    delete panel.letteringPlacement;
    panel.crop = { x: 0.2, y: 0.8, zoom: 2 };
    const raw = JSON.stringify(draft);
    const app = createSSRApp({ render: () => h(Editor, { draft, panel, index: 6 }) });
    app.provide(authKey, { state: { user: null, busy: false } });
    const html = await renderToString(app);
    assert.deepEqual([...html.matchAll(/data-panel-id="([^"]+)"/g)].map(m => m[1]), [panel.id]);
    assert.match(html, /分格页的文字固定使用画内气泡/);
    assert.match(html, /取景/);
    assert.doesNotMatch(html, /画外下方|viewBox="0 0 1200 1700"/);
    assert.equal(JSON.stringify(draft), raw);
  } finally { await server.close(); }
});
