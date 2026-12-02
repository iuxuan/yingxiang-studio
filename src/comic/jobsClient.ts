import type { AuthClient } from '../auth/client.ts';
import { isUUID, type AnchorSelection, type GeneratedImage, type ReferenceSelection } from './draft.ts';

export type GenerationJobStatus = 'QUEUED' | 'RUNNING' | 'SUCCEEDED' | 'FAILED' | 'CANCELLED';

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
  idempotencyKey: string;
  inputSnapshot: GenerationJobInput;
  resultImage?: GeneratedImage;
  errorMessage?: string;
  attempts: number;
  createdAt: string;
  updatedAt: string;
  finishedAt?: string;
}

export type JobApiClient = Pick<AuthClient, 'api'>;

const validStatuses: ReadonlySet<GenerationJobStatus> = new Set([
  'QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED',
]);

export function isTerminalJobStatus(status: GenerationJobStatus): boolean {
  return status === 'SUCCEEDED' || status === 'FAILED' || status === 'CANCELLED';
}

export function isActiveJobStatus(status: GenerationJobStatus): boolean {
  return status === 'QUEUED' || status === 'RUNNING';
}

export function jobStatusLabel(status: GenerationJobStatus): string {
  switch (status) {
    case 'QUEUED': return '排队中';
    case 'RUNNING': return '绘制中';
    case 'SUCCEEDED': return '已完成';
    case 'FAILED': return '执行失败';
    case 'CANCELLED': return '已取消';
  }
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
  return {
    id: obj.id,
    projectId: obj.projectId,
    panelId: obj.panelId,
    kind: 'PANEL_RENDER',
    status,
    idempotencyKey: obj.idempotencyKey,
    inputSnapshot: input,
    resultImage,
    errorMessage: typeof obj.errorMessage === 'string' ? obj.errorMessage : undefined,
    attempts: typeof obj.attempts === 'number' ? obj.attempts : 0,
    createdAt: typeof obj.createdAt === 'string' ? obj.createdAt : '',
    updatedAt: typeof obj.updatedAt === 'string' ? obj.updatedAt : '',
    finishedAt: typeof obj.finishedAt === 'string' ? obj.finishedAt : undefined,
  };
}

function errorStatus(error: unknown): number | undefined {
  if (error && typeof error === 'object' && 'status' in error && typeof (error as { status?: unknown }).status === 'number') {
    return (error as { status: number }).status;
  }
  return undefined;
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
): Promise<{ cancelled: boolean; job: GenerationJob }> {
  try {
    const raw = await auth.api(
      `/api/jobs/${encodeURIComponent(jobId)}/cancel`,
      'POST',
      {},
      accountId,
      {},
      10000,
    );
    return { cancelled: true, job: parseGenerationJob(raw) };
  } catch (error) {
    if (errorStatus(error) === 409) {
      const latest = await getPanelJob(auth, accountId, jobId);
      return { cancelled: false, job: latest };
    }
    throw error;
  }
}
