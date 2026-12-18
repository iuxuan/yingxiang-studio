import test from 'node:test';
import assert from 'node:assert/strict';
import { createSSRApp, h } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { createServer } from 'vite';
import {
  applyStudioLaunchSeed,
  consumeStudioLaunchSeed,
  isStudioHash,
  setStudioLaunchSeed,
  studioStepFromHash,
} from '../src/landing/handoff.ts';
import { createSampleDraft } from '../src/comic/draft.ts';

test('首页与工作台哈希路由分流准确，不误拦截原有 #comic/* 入口', () => {
  assert.equal(isStudioHash(''), false);
  assert.equal(isStudioHash('#'), false);
  assert.equal(isStudioHash('#top'), false);
  assert.equal(isStudioHash('#home'), false);
  assert.equal(isStudioHash('#gallery'), false);
  assert.equal(isStudioHash('#faq'), false);

  assert.equal(isStudioHash('#dashboard'), true);
  assert.equal(isStudioHash('#comic'), true);
  assert.equal(isStudioHash('#comic/story'), true);
  assert.equal(isStudioHash('#comic/characters'), true);
  assert.equal(isStudioHash('#comic/storyboard'), true);
  assert.equal(isStudioHash('#comic/reader'), true);

  assert.equal(studioStepFromHash('#comic/story'), 'story');
  assert.equal(studioStepFromHash('#comic/reader'), 'reader');
  assert.equal(studioStepFromHash('#comic/unknown', 'storyboard'), 'storyboard');
});

test('首页 Prompt 沙盒启动参数可完整带入草稿并在消费后清空', () => {
  const draft = createSampleDraft();
  setStudioLaunchSeed({
    storyBrief: '雨夜天台重逢，主角递出旧胶片相机。',
    stylePreset: 'JP_MONO_TONE',
    readingPreset: 'JP_PAGE',
    step: 'story',
  });

  const first = consumeStudioLaunchSeed();
  assert.ok(first);
  assert.equal(consumeStudioLaunchSeed(), null);

  const changed = applyStudioLaunchSeed(draft, first);
  assert.equal(changed, true);
  assert.equal(draft.storyBrief, '雨夜天台重逢，主角递出旧胶片相机。');
  assert.equal(draft.stylePreset, 'JP_MONO_TONE');
  assert.equal(draft.format, 'PAGED');
  assert.equal(draft.direction, 'RIGHT_TO_LEFT');
});

test('LandingPage 组件在 SSR 下完整渲染全部区块且零异常', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
  try {
    const { default: LandingPage } = await server.ssrLoadModule('/src/landing/LandingPage.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');

    const app = createSSRApp({ render: () => h(LandingPage) });
    app.provide(authKey, {
      state: { user: null, ready: true, busy: false, error: '', available: true },
      refresh: async () => {},
      authenticate: async () => false,
    });

    const html = await renderToString(app);
    assert.ok(html.includes('自己漫画的主角'));
    assert.ok(html.includes('带入工作台生成分镜'));
    assert.ok(html.includes('国漫清线彩页'));
    assert.ok(html.includes('韩漫细线条漫'));
    assert.ok(html.includes('日漫黑白网点'));
    assert.ok(html.includes('3D 半写实二次元'));
    assert.ok(html.includes('不会画画也能做出角色不崩脸的短篇漫画吗'));
  } finally {
    await server.close();
  }
});

test('DashboardHub 工作台大厅在 SSR 下完整渲染入口卡片与画风预设', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
  try {
    const { default: DashboardHub } = await server.ssrLoadModule('/src/comic/components/DashboardHub.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');
    const draft = createCampusSampleDraft();
    const app = createSSRApp({
      render: () => h(DashboardHub, {
        draft,
        dirty: false,
        saveLabel: '已保存到此浏览器',
        signedIn: false,
      }),
    });
    app.provide(authKey, { state: { user: null } });
    const html = await renderToString(app);
    assert.ok(html.includes('用 AI 创作你的短篇漫画'));
    assert.ok(html.includes('继续当前作品'));
    assert.ok(html.includes('角色设定与四视图'));
    assert.ok(html.includes('分镜脚本与出图'));
    assert.ok(html.includes('沉浸阅读预览'));
    assert.ok(html.includes('四种画风预设'));
  } finally {
    await server.close();
  }
});
