import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { createSSRApp, h } from 'vue';
import { renderToString } from '@vue/server-renderer';
import {
  anchorSelectionSignature,
  cancelPanelJob,
  createPanelJob,
  getPanelJob,
  isActiveJobStatus,
  isTerminalJobStatus,
  jobMatchesPanelDraft,
  jobStatusLabel,
  listPanelJobs,
  parseGenerationJob,
} from '../src/comic/jobsClient.ts';

function sampleJob(overrides = {}) {
  return {
    id: '11111111-1111-4111-8111-111111111111',
    projectId: '22222222-2222-4222-8222-222222222222',
    panelId: '33333333-3333-4333-8333-333333333333',
    kind: 'PANEL_RENDER',
    status: 'QUEUED',
    idempotencyKey: 'idem-test-1',
    inputSnapshot: {
      prompt: '清晨教室窗边，少女抬头微笑',
      sketchIndex: 0,
      samplePreset: 'campus-club',
      projectId: '22222222-2222-4222-8222-222222222222',
      panelId: '33333333-3333-4333-8333-333333333333',
      references: [],
      anchors: [],
    },
    attempts: 0,
    createdAt: '2026-12-02T06:00:00Z',
    updatedAt: '2026-12-02T06:00:00Z',
    ...overrides,
  };
}

test('jobsClient 状态判断、参数比对与响应校验', () => {
  assert.equal(isActiveJobStatus('QUEUED'), true);
  assert.equal(isActiveJobStatus('RUNNING'), true);
  assert.equal(isActiveJobStatus('SUCCEEDED'), false);
  assert.equal(isTerminalJobStatus('SUCCEEDED'), true);
  assert.equal(isTerminalJobStatus('FAILED'), true);
  assert.equal(isTerminalJobStatus('CANCELLED'), true);
  assert.equal(isTerminalJobStatus('RUNNING'), false);
  assert.equal(jobStatusLabel('QUEUED'), '排队中');
  assert.equal(jobStatusLabel('RUNNING'), '绘制中');
  assert.equal(jobStatusLabel('SUCCEEDED'), '已完成');
  assert.equal(jobStatusLabel('FAILED'), '执行失败');
  assert.equal(jobStatusLabel('CANCELLED'), '已取消');

  const job = parseGenerationJob(sampleJob({
    status: 'SUCCEEDED',
    resultImage: { id: '44444444-4444-4444-8444-444444444444', source: 'mock' },
  }));
  assert.equal(job.resultImage?.id, '44444444-4444-4444-8444-444444444444');

  const matchingInputs = {
    prompt: '  清晨教室窗边，少女抬头微笑  ',
    sketchIndex: 0,
    samplePreset: 'campus-club',
    referenceKey: '[]',
    anchorSelectionKey: anchorSelectionSignature([]),
  };
  assert.equal(jobMatchesPanelDraft(job, matchingInputs), true);
  assert.equal(jobMatchesPanelDraft(job, { ...matchingInputs, prompt: '黄昏走廊' }), false);
  assert.equal(jobMatchesPanelDraft(job, { ...matchingInputs, sketchIndex: 2 }), false);

  assert.throws(() => parseGenerationJob({ id: 'not-uuid' }), /无法识别/);
  assert.throws(() => parseGenerationJob(sampleJob({
    status: 'SUCCEEDED',
    resultImage: { id: 'bad-id', source: 'mock' },
  })), /图片记录无效/);
});

test('createPanelJob、listPanelJobs、getPanelJob 与 cancelPanelJob 协议行为', async () => {
  const calls = [];
  const accountId = '99999999-9999-4999-8999-999999999999';
  const projectId = '22222222-2222-4222-8222-222222222222';
  const panelId = '33333333-3333-4333-8333-333333333333';
  const jobId = '11111111-1111-4111-8111-111111111111';

  const mockAuth = {
    async api(path, method, body, acct, extra = {}) {
      calls.push({ path, method, body, acct, extra });
      if (method === 'POST' && path.endsWith('/panel-jobs')) {
        return sampleJob();
      }
      if (method === 'GET' && path.includes('/jobs?panelId=')) {
        return { jobs: [sampleJob({ status: 'RUNNING' })] };
      }
      if (method === 'POST' && path.endsWith('/cancel')) {
        throw Object.assign(new Error('任务已开始执行或已结束，无法取消。'), { status: 409 });
      }
      if (method === 'GET' && path === `/api/jobs/${jobId}`) {
        return sampleJob({
          status: 'SUCCEEDED',
          resultImage: { id: '55555555-5555-4555-8555-555555555555', source: 'mock' },
        });
      }
      throw new Error(`unexpected ${method} ${path}`);
    },
  };

  const created = await createPanelJob(mockAuth, accountId, projectId, sampleJob().inputSnapshot, 'idem-key-123');
  assert.equal(created.status, 'QUEUED');
  assert.equal(calls[0].extra['Idempotency-Key'], 'idem-key-123');
  assert.equal(calls[0].acct, accountId);

  const list = await listPanelJobs(mockAuth, accountId, projectId, panelId);
  assert.equal(list.length, 1);
  assert.equal(list[0].status, 'RUNNING');

  // 409 conflict on cancel falls back to getPanelJob and returns latest state cleanly.
  const cancelResult = await cancelPanelJob(mockAuth, accountId, jobId);
  assert.equal(cancelResult.cancelled, false);
  assert.equal(cancelResult.job.status, 'SUCCEEDED');
  assert.equal(cancelResult.job.resultImage?.id, '55555555-5555-4555-8555-555555555555');

  const direct = await getPanelJob(mockAuth, accountId, jobId);
  assert.equal(direct.status, 'SUCCEEDED');

  // Unsaved project 404 handling: list returns [], create gives save-first message.
  const unsavedAuth = {
    async api() {
      throw Object.assign(new Error('not found'), { status: 404 });
    },
  };
  assert.deepEqual(await listPanelJobs(unsavedAuth, accountId, projectId, panelId), []);
  await assert.rejects(
    () => createPanelJob(unsavedAuth, accountId, projectId, sampleJob().inputSnapshot, 'idem-unsaved'),
    /保存漫画项目/,
  );
});

test('PanelGeneration 组件 SSR 渲染安全', async () => {
  const server = await createServer({ server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
  try {
    const { default: PanelGeneration } = await server.ssrLoadModule('/src/comic/components/PanelGeneration.vue');
    const { authKey } = await server.ssrLoadModule('/src/auth/context.ts');
    const { createCampusSampleDraft } = await server.ssrLoadModule('/src/comic/campusSample.ts');
    const draft = createCampusSampleDraft();
    const app = createSSRApp({
      render: () => h(PanelGeneration, { draft, panel: draft.panels[0] }),
    });
    app.provide(authKey, { state: { user: null, busy: false } });
    const html = await renderToString(app);
    assert.ok(html.includes('单格生成'));
    assert.ok(html.includes('登录后可生成或上传候选图'));
  } finally {
    await server.close();
  }
});
