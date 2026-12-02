import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { createSSRApp, h } from 'vue';
import { renderToString } from '@vue/server-renderer';
import {
  anchorSelectionSignature,
  cancelCapabilityNote,
  cancelPanelJob,
  costStatusLabel,
  createPanelJob,
  formatFenToYuan,
  getJobQuota,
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
    stage: 'QUEUED',
    stageLabel: '已入队，等待后台执行',
    progress: 0,
    providerMode: 'mock',
    cancelCapability: 'CANCELLABLE_NOW',
    cancelRequested: false,
    estimatedCostFen: 0,
    costStatus: 'ZERO_MOCK',
    maxRetries: 0,
    queuePosition: 1,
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

test('jobsClient 状态判断、阶段进度、费用口径与参数比对校验', () => {
  assert.equal(isActiveJobStatus('QUEUED'), true);
  assert.equal(isActiveJobStatus('RUNNING'), true);
  assert.equal(isActiveJobStatus('CANCEL_REQUESTED'), true);
  assert.equal(isActiveJobStatus('SUCCEEDED'), false);
  assert.equal(isActiveJobStatus('NEEDS_RECONCILIATION'), false);
  assert.equal(isTerminalJobStatus('SUCCEEDED'), true);
  assert.equal(isTerminalJobStatus('FAILED'), true);
  assert.equal(isTerminalJobStatus('CANCELLED'), true);
  assert.equal(isTerminalJobStatus('NEEDS_RECONCILIATION'), true);
  assert.equal(isTerminalJobStatus('CANCEL_REQUESTED'), false);

  assert.equal(jobStatusLabel('QUEUED'), '排队中');
  assert.equal(jobStatusLabel('RUNNING'), '绘制中');
  assert.equal(jobStatusLabel('CANCEL_REQUESTED'), '已请求取消');
  assert.equal(jobStatusLabel('SUCCEEDED'), '已完成');
  assert.equal(jobStatusLabel('FAILED'), '执行失败');
  assert.equal(jobStatusLabel('CANCELLED'), '已取消');
  assert.equal(jobStatusLabel('NEEDS_RECONCILIATION'), '结果待核对');

  assert.equal(formatFenToYuan(0), '¥0.00');
  assert.equal(formatFenToYuan(12), '¥0.12');
  assert.equal(formatFenToYuan(120), '¥1.20');
  assert.match(costStatusLabel('UNCONFIRMED_RECONCILE', 12), /¥0\.12.*不计为零/);
  assert.match(costStatusLabel('FAILED_POTENTIAL_COST', 12), /¥0\.12/);
  assert.match(costStatusLabel('RELEASED', 0), /已释放/);

  const queued = parseGenerationJob(sampleJob());
  assert.match(cancelCapabilityNote(queued), /排队阶段，可直接取消/);
  const running = parseGenerationJob(sampleJob({ status: 'RUNNING', stage: 'RENDERING_MODEL', progress: 55 }));
  assert.match(cancelCapabilityNote(running), /无法强制撤回/);

  const job = parseGenerationJob(sampleJob({
    status: 'SUCCEEDED',
    stage: 'COMPLETED',
    progress: 100,
    resultImage: { id: '44444444-4444-4444-8444-444444444444', source: 'mock' },
  }));
  assert.equal(job.resultImage?.id, '44444444-4444-4444-8444-444444444444');
  assert.equal(job.progress, 100);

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

test('createPanelJob、listPanelJobs、getPanelJob、getJobQuota 与 cancelPanelJob 取消语义', async () => {
  const calls = [];
  const accountId = '99999999-9999-4999-8999-999999999999';
  const projectId = '22222222-2222-4222-8222-222222222222';
  const panelId = '33333333-3333-4333-8333-333333333333';
  const jobId = '11111111-1111-4111-8111-111111111111';
  let cancelMode = 'requested';

  const mockAuth = {
    async api(path, method, body, acct, extra = {}) {
      calls.push({ path, method, body, acct, extra });
      if (method === 'GET' && path === '/api/jobs/quota') {
        return {
          mode: 'ark',
          queue: 'asynq-redis',
          activeJobs: 1,
          maxActivePerUser: 2,
          globalQueuedJobs: 3,
          maxGlobalQueue: 20,
          dailyUsed: 2,
          dailyLimit: 10,
          dailySucceeded: 1,
          dailyFailed: 1,
          dailyCancelled: 0,
          dailyReconcile: 0,
          estimatedSpendFen: 24,
          unconfirmedCostJobs: 1,
          dailyBudgetFen: 120,
          perJobEstimateFen: 12,
          rateLimitPerMinute: 12,
        };
      }
      if (method === 'POST' && path.endsWith('/panel-jobs')) {
        return sampleJob();
      }
      if (method === 'GET' && path.includes('/jobs?panelId=')) {
        return { jobs: [sampleJob({ status: 'RUNNING', stage: 'RENDERING_MODEL', progress: 55 })] };
      }
      if (method === 'POST' && path.endsWith('/cancel')) {
        if (cancelMode === 'requested') {
          return sampleJob({ status: 'CANCEL_REQUESTED', cancelRequested: true, stage: 'RENDERING_MODEL', progress: 55 });
        }
        if (cancelMode === 'cancelled') {
          return sampleJob({ status: 'CANCELLED', cancelRequested: true, stage: 'CANCELLED', costStatus: 'RELEASED' });
        }
        throw Object.assign(new Error('任务已结束，无法取消。'), { status: 409 });
      }
      if (method === 'GET' && path === `/api/jobs/${jobId}`) {
        return sampleJob({
          status: 'SUCCEEDED',
          stage: 'COMPLETED',
          progress: 100,
          resultImage: { id: '55555555-5555-4555-8555-555555555555', source: 'mock' },
        });
      }
      throw new Error(`unexpected ${method} ${path}`);
    },
  };

  const quota = await getJobQuota(mockAuth, accountId);
  assert.equal(quota.dailyUsed, 2);
  assert.equal(quota.estimatedSpendFen, 24);
  assert.equal(quota.unconfirmedCostJobs, 1);

  const created = await createPanelJob(mockAuth, accountId, projectId, sampleJob().inputSnapshot, 'idem-key-123');
  assert.equal(created.status, 'QUEUED');
  assert.equal(calls[1].extra['Idempotency-Key'], 'idem-key-123');
  assert.equal(calls[1].acct, accountId);

  const list = await listPanelJobs(mockAuth, accountId, projectId, panelId);
  assert.equal(list.length, 1);
  assert.equal(list[0].progress, 55);

  // Running job cancel -> disposition='requested'.
  const reqCancel = await cancelPanelJob(mockAuth, accountId, jobId);
  assert.equal(reqCancel.disposition, 'requested');
  assert.equal(reqCancel.job.status, 'CANCEL_REQUESTED');

  // Queued job cancel -> disposition='cancelled'.
  cancelMode = 'cancelled';
  const okCancel = await cancelPanelJob(mockAuth, accountId, jobId);
  assert.equal(okCancel.disposition, 'cancelled');
  assert.equal(okCancel.job.costStatus, 'RELEASED');

  // Terminal 409 conflict on cancel falls back to getPanelJob and returns latest state cleanly.
  cancelMode = 'terminal';
  const termCancel = await cancelPanelJob(mockAuth, accountId, jobId);
  assert.equal(termCancel.disposition, 'terminal');
  assert.equal(termCancel.job.status, 'SUCCEEDED');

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
