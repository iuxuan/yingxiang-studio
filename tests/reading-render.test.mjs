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
    assert.equal('letteringPlacement' in editDraft.panels[0], false);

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
