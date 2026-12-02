import type { AuthClient } from '../auth/client.ts';
import { isUUID, type AnchorSelection, type GeneratedImage, type ReferenceSelection } from './draft.ts';

export type GenerationJobStatus =
  | 'QUEUED'
  | 'RUNNING'
  | 'CANCEL_REQUESTED'
  | 'SUCCEEDED'
  | 'FAILED'
  | 'CANCELLED'
  | 'NEEDS_RECONCILIATION';

export type GenerationJobStage =
  | 'QUEUED'
  | 'PREPARING_INPUTS'
  | 'RENDERING_MODEL'
  | 'PERSISTING_ASSET'
  | 'COMPLETED'
  | 'FAILED'
  | 'CANCELLED'
  | 'NEEDS_RECONCILIATION';

export type CostStatus =
  | 'ZERO_MOCK'
  | 'RESERVED'
  | 'ESTIMATED_BILLED'
  | 'FAILED_POTENTIAL_COST'
  | 'RELEASED'
  | 'UNCONFIRMED_RECONCILE';

export type CancelCapability =
  | 'CANCELLABLE_NOW'
  | 'REQUEST_ONLY_NON_CANCELLABLE_UPSTREAM'
  | 'TERMINAL';

export interface GenerationJobInput {
  prompt: string;
  sketchIndex: number;
  samplePreset?: string;
  projectId: string;
  panelId: string;
  references?: ReferenceSelection[];
  useSavedReferences?: boolean;
  anchors?: AnchorSelection[];
  useSavedAnchors?: boolean;
}

export interface GenerationJob {
  id: string;
  projectId: string;
  panelId: string;
  kind: 'PANEL_RENDER';
  status: GenerationJobStatus;
  stage: GenerationJobStage;
  stageLabel: string;
  progress: number;
  providerMode: 'mock' | 'ark';
  cancelCapability: CancelCapability;
  cancelRequested: boolean;
  estimatedCostFen: number;
  costStatus: CostStatus;
  failureCategory?: string;
  maxRetries: number;
  queuePosition?: number;
  idempotencyKey: string;
  inputSnapshot: GenerationJobInput;
  resultImage?: GeneratedImage;
  errorMessage?: string;
  attempts: number;
  createdAt: string;
  startedAt?: string;
  updatedAt: string;
  finishedAt?: string;
}

export interface JobQuotaSummary {
  mode: string;
  queue: string;
  activeJobs: number;
  maxActivePerUser: number;
  globalQueuedJobs: number;
  maxGlobalQueue: number;
  dailyUsed: number;
  dailyLimit: number;
  dailySucceeded: number;
  dailyFailed: number;
  dailyCancelled: number;
  dailyReconcile: number;
  estimatedSpendFen: number;
  unconfirmedCostJobs: number;
  dailyBudgetFen: number;
  perJobEstimateFen: number;
  rateLimitPerMinute: number;
}

export type JobApiClient = Pick<AuthClient, 'api'>;

const validStatuses: ReadonlySet<GenerationJobStatus> = new Set([
  'QUEUED', 'RUNNING', 'CANCEL_REQUESTED', 'SUCCEEDED', 'FAILED', 'CANCELLED', 'NEEDS_RECONCILIATION',
]);

const validStages: ReadonlySet<GenerationJobStage> = new Set([
  'QUEUED', 'PREPARING_INPUTS', 'RENDERING_MODEL', 'PERSISTING_ASSET',
  'COMPLETED', 'FAILED', 'CANCELLED', 'NEEDS_RECONCILIATION',
]);

const validCostStatuses: ReadonlySet<CostStatus> = new Set([
  'ZERO_MOCK', 'RESERVED', 'ESTIMATED_BILLED', 'FAILED_POTENTIAL_COST', 'RELEASED', 'UNCONFIRMED_RECONCILE',
]);

export function isTerminalJobStatus(status: GenerationJobStatus): boolean {
  return status === 'SUCCEEDED'
    || status === 'FAILED'
    || status === 'CANCELLED'
    || status === 'NEEDS_RECONCILIATION';
}

export function isActiveJobStatus(status: GenerationJobStatus): boolean {
  return status === 'QUEUED' || status === 'RUNNING' || status === 'CANCEL_REQUESTED';
}

export function jobStatusLabel(status: GenerationJobStatus): string {
  switch (status) {
    case 'QUEUED': return '排队中';
    case 'RUNNING': return '绘制中';
    case 'CANCEL_REQUESTED': return '已请求取消';
    case 'SUCCEEDED': return '已完成';
    case 'FAILED': return '执行失败';
    case 'CANCELLED': return '已取消';
    case 'NEEDS_RECONCILIATION': return '结果待核对';
  }
}

export function formatFenToYuan(fen: number): string {
  const safe = Number.isFinite(fen) ? Math.max(0, Math.round(fen)) : 0;
  return `¥${(safe / 100).toFixed(2)}`;
}

export function costStatusLabel(costStatus: CostStatus, estimatedCostFen: number): string {
  switch (costStatus) {
    case 'ZERO_MOCK':
      return '演示 ¥0.00';
    case 'RESERVED':
      return `已预留 ${formatFenToYuan(estimatedCostFen)}`;
    case 'ESTIMATED_BILLED':
      return `估算 ${formatFenToYuan(estimatedCostFen)}（待核对账单）`;
    case 'FAILED_POTENTIAL_COST':
      return `失败可能计费 ${formatFenToYuan(estimatedCostFen)}（待核对）`;
    case 'UNCONFIRMED_RECONCILE':
      return `上游待核对 ${formatFenToYuan(estimatedCostFen)}（不计为零）`;
    case 'RELEASED':
      return '未调用已释放 ¥0.00';
  }
}

export function cancelCapabilityNote(job: GenerationJob): string {
  if (job.status === 'QUEUED') {
    return '当前处于排队阶段，可直接取消，不会调用模型或占用今日额度。';
  }
  if (job.status === 'RUNNING') {
    return '任务已进入执行：若在调用模型前收到取消会自动中止；若已发往上游则无法强制撤回，完成后将保留真实结果与费用口径。';
  }
  if (job.status === 'CANCEL_REQUESTED') {
    return '已记录取消请求：若在模型调用前拦截成功将自动释放额度；若上游已出图会保留真实结果与费用记录。';
  }
  return '';
}

export function anchorSelectionSignature(anchors?: AnchorSelection[]): string {
  return JSON.stringify((anchors ?? []).map(item => [item.anchorId, item.visibility]));
}

export function jobMatchesPanelDraft(
  job: GenerationJob,
  current: {
    prompt: string;
    sketchIndex: number;
    samplePreset?: string;
    referenceKey: string;
    anchorSelectionKey: string;
  },
): boolean {
  const snap = job.inputSnapshot;
  return snap.prompt.trim() === current.prompt.trim()
    && snap.sketchIndex === current.sketchIndex
    && (snap.samplePreset ?? '').trim() === (current.samplePreset ?? '').trim()
    && JSON.stringify(snap.references ?? []) === current.referenceKey
    && anchorSelectionSignature(snap.anchors) === current.anchorSelectionKey;
}

function defaultStageForStatus(status: GenerationJobStatus): GenerationJobStage {
  switch (status) {
    case 'SUCCEEDED': return 'COMPLETED';
    case 'FAILED': return 'FAILED';
    case 'CANCELLED': return 'CANCELLED';
    case 'NEEDS_RECONCILIATION': return 'NEEDS_RECONCILIATION';
    case 'RUNNING':
    case 'CANCEL_REQUESTED': return 'RENDERING_MODEL';
    default: return 'QUEUED';
  }
}

function defaultCancelCapability(status: GenerationJobStatus): CancelCapability {
  if (status === 'QUEUED') return 'CANCELLABLE_NOW';
  if (status === 'RUNNING' || status === 'CANCEL_REQUESTED') return 'REQUEST_ONLY_NON_CANCELLABLE_UPSTREAM';
  return 'TERMINAL';
}

export function parseGenerationJob(raw: unknown): GenerationJob {
  if (!raw || typeof raw !== 'object') {
    throw new Error('任务服务返回了无法识别的数据。');
  }
  const obj = raw as Record<string, unknown>;
  const status = obj.status as GenerationJobStatus;
  const input = obj.inputSnapshot as GenerationJobInput | undefined;
  if (!isUUID(obj.id) || !isUUID(obj.projectId) || !isUUID(obj.panelId)
      || obj.kind !== 'PANEL_RENDER'
      || !validStatuses.has(status)
      || typeof obj.idempotencyKey !== 'string'
      || !input || typeof input !== 'object' || typeof input.prompt !== 'string') {
    throw new Error('任务服务返回了无法识别的任务状态。');
  }
  let resultImage: GeneratedImage | undefined;
  if (obj.resultImage !== undefined && obj.resultImage !== null) {
    const img = obj.resultImage as Record<string, unknown>;
    if (!isUUID(img.id) || (img.source !== 'mock' && img.source !== 'ark')) {
      throw new Error('任务结果中的图片记录无效。');
    }
    resultImage = obj.resultImage as GeneratedImage;
  }
  const rawStage = obj.stage as GenerationJobStage;
  const stage: GenerationJobStage = validStages.has(rawStage) ? rawStage : defaultStageForStatus(status);
  const rawCost = obj.costStatus as CostStatus;
  const costStatus: CostStatus = validCostStatuses.has(rawCost) ? rawCost : 'ZERO_MOCK';
  const providerMode = obj.providerMode === 'ark' ? 'ark' : 'mock';
  const progress = typeof obj.progress === 'number' && Number.isFinite(obj.progress)
    ? Math.min(100, Math.max(0, Math.round(obj.progress)))
    : (status === 'SUCCEEDED' ? 100 : 0);
  const cancelCapability = (
    obj.cancelCapability === 'CANCELLABLE_NOW'
    || obj.cancelCapability === 'REQUEST_ONLY_NON_CANCELLABLE_UPSTREAM'
    || obj.cancelCapability === 'TERMINAL'
  ) ? obj.cancelCapability : defaultCancelCapability(status);

  return {
    id: obj.id,
    projectId: obj.projectId,
    panelId: obj.panelId,
    kind: 'PANEL_RENDER',
    status,
    stage,
    stageLabel: typeof obj.stageLabel === 'string' && obj.stageLabel ? obj.stageLabel : jobStatusLabel(status),
    progress,
    providerMode,
    cancelCapability,
    cancelRequested: obj.cancelRequested === true,
    estimatedCostFen: typeof obj.estimatedCostFen === 'number' && Number.isFinite(obj.estimatedCostFen)
      ? Math.max(0, Math.round(obj.estimatedCostFen)) : 0,
    costStatus,
    failureCategory: typeof obj.failureCategory === 'string' ? obj.failureCategory : undefined,
    maxRetries: typeof obj.maxRetries === 'number' ? Math.max(0, Math.round(obj.maxRetries)) : 0,
    queuePosition: typeof obj.queuePosition === 'number' && obj.queuePosition > 0 ? Math.round(obj.queuePosition) : undefined,
    idempotencyKey: obj.idempotencyKey,
    inputSnapshot: input,
    resultImage,
    errorMessage: typeof obj.errorMessage === 'string' ? obj.errorMessage : undefined,
    attempts: typeof obj.attempts === 'number' ? obj.attempts : 0,
    createdAt: typeof obj.createdAt === 'string' ? obj.createdAt : '',
    startedAt: typeof obj.startedAt === 'string' ? obj.startedAt : undefined,
    updatedAt: typeof obj.updatedAt === 'string' ? obj.updatedAt : '',
    finishedAt: typeof obj.finishedAt === 'string' ? obj.finishedAt : undefined,
  };
}

export function parseQuotaSummary(raw: unknown): JobQuotaSummary {
  if (!raw || typeof raw !== 'object') {
    throw new Error('额度服务返回了无法识别的数据。');
  }
  const o = raw as Record<string, unknown>;
  const num = (k: string) => typeof o[k] === 'number' && Number.isFinite(o[k] as number) ? Math.max(0, Math.round(o[k] as number)) : 0;
  return {
    mode: typeof o.mode === 'string' ? o.mode : 'off',
    queue: typeof o.queue === 'string' ? o.queue : '',
    activeJobs: num('activeJobs'),
    maxActivePerUser: num('maxActivePerUser'),
    globalQueuedJobs: num('globalQueuedJobs'),
    maxGlobalQueue: num('maxGlobalQueue'),
    dailyUsed: num('dailyUsed'),
    dailyLimit: num('dailyLimit'),
    dailySucceeded: num('dailySucceeded'),
    dailyFailed: num('dailyFailed'),
    dailyCancelled: num('dailyCancelled'),
    dailyReconcile: num('dailyReconcile'),
    estimatedSpendFen: num('estimatedSpendFen'),
    unconfirmedCostJobs: num('unconfirmedCostJobs'),
    dailyBudgetFen: num('dailyBudgetFen'),
    perJobEstimateFen: num('perJobEstimateFen'),
    rateLimitPerMinute: num('rateLimitPerMinute'),
  };
}

function errorStatus(error: unknown): number | undefined {
  if (error && typeof error === 'object' && 'status' in error && typeof (error as { status?: unknown }).status === 'number') {
    return (error as { status: number }).status;
  }
  return undefined;
}

export async function getJobQuota(auth: JobApiClient, accountId: string): Promise<JobQuotaSummary> {
  const raw = await auth.api('/api/jobs/quota', 'GET', undefined, accountId, {}, 10000);
  return parseQuotaSummary(raw);
}

export async function createPanelJob(
  auth: JobApiClient,
  accountId: string,
  projectId: string,
  input: GenerationJobInput,
  idempotencyKey: string,
): Promise<GenerationJob> {
  try {
    const raw = await auth.api(
      `/api/projects/${encodeURIComponent(projectId)}/panel-jobs`,
      'POST',
      input,
      accountId,
      { 'Idempotency-Key': idempotencyKey },
      15000,
    );
    return parseGenerationJob(raw);
  } catch (error) {
    if (errorStatus(error) === 404) {
      throw Object.assign(
        new Error('当前项目或分镜尚未保存到账号云端，请先点击「保存漫画项目」，再发起可恢复的后台生成任务。'),
        { status: 404 },
      );
    }
    throw error;
  }
}

export async function listPanelJobs(
  auth: JobApiClient,
  accountId: string,
  projectId: string,
  panelId?: string,
): Promise<GenerationJob[]> {
  const query = panelId ? `?panelId=${encodeURIComponent(panelId)}` : '';
  try {
    const raw = await auth.api(
      `/api/projects/${encodeURIComponent(projectId)}/jobs${query}`,
      'GET',
      undefined,
      accountId,
      {},
      10000,
    );
    if (!raw || !Array.isArray(raw.jobs)) return [];
    return raw.jobs.map(parseGenerationJob);
  } catch (error) {
    if (errorStatus(error) === 404) return [];
    throw error;
  }
}

export async function getPanelJob(
  auth: JobApiClient,
  accountId: string,
  jobId: string,
): Promise<GenerationJob> {
  const raw = await auth.api(
    `/api/jobs/${encodeURIComponent(jobId)}`,
    'GET',
    undefined,
    accountId,
    {},
    10000,
  );
  return parseGenerationJob(raw);
}

export async function cancelPanelJob(
  auth: JobApiClient,
  accountId: string,
  jobId: string,
): Promise<{ disposition: 'cancelled' | 'requested' | 'terminal'; job: GenerationJob }> {
  try {
    const raw = await auth.api(
      `/api/jobs/${encodeURIComponent(jobId)}/cancel`,
      'POST',
      {},
      accountId,
      {},
      10000,
    );
    const job = parseGenerationJob(raw);
    return {
      disposition: job.status === 'CANCELLED' ? 'cancelled' : 'requested',
      job,
    };
  } catch (error) {
    if (errorStatus(error) === 409) {
      const latest = await getPanelJob(auth, accountId, jobId);
      return { disposition: 'terminal', job: latest };
    }
    throw error;
  }
}
