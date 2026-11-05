import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { createSSRApp, h } from 'vue';
import { renderToString } from '@vue/server-renderer';

test('三种版式实际渲染 Vue 组件，正文转义且不混入制作说明', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false }, appType: 'custom' });
  try {
    const { default: Reader } = await server.ssrLoadModule('/src/comic/components/ReaderPreview.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');
    const { applyReadingPreset, readingPresets } = await server.ssrLoadModule('/src/comic/reading.ts');
    for (const preset of readingPresets) {
      const draft = createCampusSampleDraft();
      applyReadingPreset(draft, preset.id);
      draft.panels[0].dialogues[0].text = '<img src=x onerror=alert(1)>测试';
      const app = createSSRApp({ render: () => h(Reader, { draft, warnings: [] }) });
      app.provide(authKey, { state: { user: null } });
      const html = await renderToString(app);
      assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;测试'));
      assert.ok(!html.includes('<img src=x onerror'));
      assert.ok(!html.includes(draft.panels[0].action));
      assert.ok(html.includes(preset.id === 'KR_STRIP' ? 'webtoon-chapter' : 'comic-page-swiper'));
      if (preset.id === 'JP_PAGE') assert.ok(html.includes('page-order-rtl'));
    }
  } finally { await server.close(); }
});
