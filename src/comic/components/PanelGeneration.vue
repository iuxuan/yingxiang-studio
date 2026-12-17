<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { toast } from 'vue-sonner';
import { useAuth } from '../../auth/context.ts';
import { bodyReferenceImage, buildPanelPrompt, panelReferences, referenceViewFor } from '../panelPrompt.ts';
import { activeCharacterVersion, characterReferenceURL, isUUID, referenceViews, type ComicDraft, type GeneratedImage, type Panel } from '../draft.ts';
import { anchorSignature, panelAnchors } from '../anchors.ts';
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
  jobMatchesPanelDraft,
  jobStatusLabel,
  listPanelJobs,
  type GenerationJob,
  type GenerationJobInput,
  type JobQuotaSummary,
} from '../jobsClient.ts';
import GenerationAnchors from './GenerationAnchors.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const auth = useAuth();
const pending = ref<'generate' | 'upload' | null>(null);
const cancelling = ref(false);
const busy = computed(() => pending.value !== null || cancelling.value);
const error = ref('');
const notice = ref('');
const candidate = ref<GeneratedImage | null>(null);
const imageReady = ref(false);
const mode = ref<'mock' | 'ark' | 'off'>('off');
const asyncJobs = ref(false);
const queueBackend = ref('');
const activeJob = ref<GenerationJob | null>(null);
const panelHistory = ref<GenerationJob[]>([]);
const quota = ref<JobQuotaSummary | null>(null);
const pollPaused = ref(false);

let active = true;
let contextVersion = 0;
let pollTimer: ReturnType<typeof setTimeout> | null = null;
let pollFailures = 0;
let retryKey = '';
let retryFingerprint = '';
let recoveredContext = '';
const dismissedJobIds = new Set<string>();

function stopPolling() {
  if (pollTimer !== null) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
  pollFailures = 0;
  pollPaused.value = false;
}

onBeforeUnmount(() => {
  active = false;
  stopPolling();
});

const cast = computed(() => props.draft.characters
  .filter(character => props.panel.characterIds.includes(character.id))
  .map(character => ({ character, version: activeCharacterVersion(character) })));
const anchoredCast = computed(() => cast.value.filter(({ version }) => !!version?.turnaroundImageId || !!version?.frontImageId));
const hasViewReferences = computed(() => cast.value.some(({ version }) => !!version?.frontImageId));
const selectedView = computed(() => referenceViewFor(props.panel));
function referenceURL(characterId: string, imageId?: string) {
  return auth.state.user && imageId ? characterReferenceURL(auth.state.user.id, props.draft.id, characterId, imageId) : '';
}
function outfitFor(id: string) {
  return props.panel.outfits?.find(outfit => outfit.characterId === id)?.costume ?? '';
}
function changeOutfit(id: string, event: Event) {
  const value = (event.target as HTMLInputElement).value;
  const outfits = props.panel.outfits ?? [];
  const existing = outfits.find(outfit => outfit.characterId === id);
  if (existing) existing.costume = value;
  else props.panel.outfits = [...outfits, { characterId: id, costume: value }];
}
const references = computed(() => panelReferences(props.draft, props.panel));
const referenceKey = computed(() => JSON.stringify(references.value));
const anchorKey = computed(() => anchorSignature(panelAnchors(props.draft, props.panel)));
const anchorSelectionKey = computed(() => anchorSelectionSignature(props.panel.anchorReferences));
const versionLabel = computed(() => cast.value.flatMap(({ character, version }) => version
  ? [`${version.name} v${(character.versions?.indexOf(version) ?? -1) + 1}`]
  : []).join('、'));
const adoptedVersionLabel = computed(() => props.panel.generatedImage?.references?.flatMap(reference => {
  const character = props.draft.characters.find(ch => ch.id === reference.characterId);
  const index = character?.versions?.findIndex(version => version.id === reference.versionId) ?? -1;
  return index >= 0 ? [`${character!.versions![index]!.name} v${index + 1}${reference.view ? ' · ' + referenceViews.find(view => view.id === reference.view)?.name : ''}`] : [];
}).join('、'));
const queueLabel = computed(() => queueBackend.value === 'asynq-redis'
  ? 'Asynq / Redis'
  : queueBackend.value === 'local-fallback' ? '本地队列回退' : '');
const currentJobMatches = computed(() => !activeJob.value || jobMatchesPanelDraft(activeJob.value, {
  prompt: prompt.value,
  sketchIndex: props.panel.sketchIndex,
  samplePreset: props.draft.samplePreset,
  referenceKey: referenceKey.value,
  anchorSelectionKey: anchorSelectionKey.value,
}));
const quotaBlockedReason = computed(() => {
  const q = quota.value;
  if (!asyncJobs.value || !q) return '';
  if (q.dailyLimit > 0 && q.dailyUsed >= q.dailyLimit) {
    return `今日单格额度已用完（${q.dailyUsed}/${q.dailyLimit}），请明天再试。`;
  }
  if (q.mode === 'ark' && q.dailyBudgetFen > 0 && q.estimatedSpendFen + q.perJobEstimateFen > q.dailyBudgetFen) {
    return `今日估算支出已达预算上限（${formatFenToYuan(q.estimatedSpendFen)} / ${formatFenToYuan(q.dailyBudgetFen)}），已暂停付费生成。`;
  }
  if (q.maxActivePerUser > 0 && q.activeJobs >= q.maxActivePerUser) {
    return `当前账号并发任务已达上限（${q.activeJobs}/${q.maxActivePerUser}），请等待完成或取消排队。`;
  }
  return '';
});
const canRequestCancel = computed(() => !!activeJob.value
  && (activeJob.value.status === 'QUEUED' || activeJob.value.status === 'RUNNING'));

const prompt = computed(() => buildPanelPrompt(props.draft, props.panel));
function discardCandidate() {
  if (activeJob.value && activeJob.value.status === 'SUCCEEDED' && candidate.value?.id === activeJob.value.resultImage?.id) {
    dismissedJobIds.add(activeJob.value.id);
  }
  candidate.value = null;
  imageReady.value = false;
  error.value = '';
}

function upsertHistory(job: GenerationJob) {
  const next = [job, ...panelHistory.value.filter(item => item.id !== job.id)];
  panelHistory.value = next.slice(0, 5);
}

async function refreshQuota() {
  const account = auth.state.user?.id;
  if (!account || !asyncJobs.value || auth.state.busy || typeof auth.api !== 'function') return;
  try {
    const summary = await getJobQuota(auth, account);
    if (active && auth.state.user?.id === account) {
      quota.value = summary;
    }
  } catch {
    // Best-effort quota telemetry; server still enforces limits atomically.
  }
}

function applyJobState(job: GenerationJob, fromRecovery: boolean, version: number) {
  activeJob.value = job;
  upsertHistory(job);
  if (isActiveJobStatus(job.status)) {
    pending.value = 'generate';
    error.value = '';
    if (job.status === 'CANCEL_REQUESTED') {
      notice.value = '已记录取消请求：若上游已完成推理，将按真实结果保留候选图与费用记录。';
    } else if (fromRecovery) {
      notice.value = job.status === 'QUEUED'
        ? '已恢复排队中的后台生成任务，正在等待执行…'
        : `已恢复进行中的后台任务（${job.stageLabel} · ${job.progress}%）…`;
    } else {
      notice.value = job.status === 'QUEUED'
        ? '任务已进入后台队列，刷新页面也不会丢失进度…'
        : `${job.stageLabel}（${job.progress}%），刷新页面可继续查看进度…`;
    }
    if (auth.state.user?.id) {
      schedulePoll(job.id, auth.state.user.id, version);
    }
    return;
  }

  stopPolling();
  if (pending.value === 'generate') pending.value = null;
  void refreshQuota();

  if (job.status === 'SUCCEEDED' && job.resultImage) {
    error.value = '';
    const alreadyAdopted = props.panel.generatedImage?.id === job.resultImage.id;
    if (alreadyAdopted) {
      return;
    }
    if (fromRecovery && dismissedJobIds.has(job.id)) {
      return;
    }
    if (candidate.value?.id !== job.resultImage.id) {
      imageReady.value = false;
      candidate.value = job.resultImage;
    }
    const matches = jobMatchesPanelDraft(job, {
      prompt: prompt.value,
      sketchIndex: props.panel.sketchIndex,
      samplePreset: props.draft.samplePreset,
      referenceKey: referenceKey.value,
      anchorSelectionKey: anchorSelectionKey.value,
    });
    if (job.cancelRequested) {
      notice.value = '该任务在收到取消请求前已完成推理，已保留真实候选图与费用记录，请核对后决定是否采用。';
    } else if (fromRecovery) {
      notice.value = matches
        ? '已从后台任务恢复最近完成的候选图，确认后即可采用。'
        : '已恢复上次后台完成的候选图（当前分镜文字或参考已有调整，请核对后采用或重新生成）。';
    } else if (!matches) {
      notice.value = '后台任务已完成（提交后分镜有新改动，请核对候选图后再决定是否采用）。';
    } else {
      notice.value = '后台生成已完成，核对候选图后可点击「确认采用」。';
    }
    return;
  }

  if (job.status === 'NEEDS_RECONCILIATION') {
    if (!fromRecovery || !dismissedJobIds.has(job.id)) {
      error.value = job.errorMessage || '上游请求超时或服务重启，是否已生成并扣费待核对；已停止自动重试，请核对用量后再决定是否重试。';
    }
    notice.value = '';
    return;
  }

  if (job.status === 'FAILED') {
    if (!fromRecovery || !dismissedJobIds.has(job.id)) {
      error.value = job.errorMessage || '最近一次后台生成任务执行失败，已有画面未受影响，请重试。';
    }
    notice.value = '';
    return;
  }

  if (job.status === 'CANCELLED' && !fromRecovery) {
    error.value = '';
    notice.value = '排队任务已取消并释放额度，已有画面未受影响。';
  }
}

function schedulePoll(jobId: string, account: string, version: number, delayMs = 600) {
  if (pollTimer !== null) clearTimeout(pollTimer);
  pollPaused.value = false;
  pollTimer = setTimeout(async () => {
    pollTimer = null;
    if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
    try {
      const latest = await getPanelJob(auth, account, jobId);
      if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
      pollFailures = 0;
      applyJobState(latest, false, version);
    } catch {
      if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
      pollFailures++;
      if (pollFailures <= 5) {
        schedulePoll(jobId, account, version, 1200);
      } else {
        pollPaused.value = true;
        pending.value = null;
        notice.value = '网络暂时波动，任务仍在后台保留。可点击「刷新状态」或刷新页面继续查看。';
      }
    }
  }, delayMs);
}

async function recoverLatestJob(force = false) {
  const account = auth.state.user?.id;
  if (!account || !asyncJobs.value || auth.state.busy || typeof auth.api !== 'function') return;
  if (!isUUID(props.draft.id) || !isUUID(props.panel.id)) return;
  const ctxKey = `${account}:${props.draft.id}:${props.panel.id}`;
  if (!force && recoveredContext === ctxKey) return;
  const version = contextVersion;
  try {
    const [jobs] = await Promise.all([
      listPanelJobs(auth, account, props.draft.id, props.panel.id),
      refreshQuota(),
    ]);
    if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
    recoveredContext = ctxKey;
    panelHistory.value = jobs.slice(0, 5);
    const latest = jobs[0];
    if (!latest) return;
    applyJobState(latest, true, version);
  } catch {
    // Recovery is best-effort; never block normal editing when offline or auth is settling.
  }
}

watch([
  () => auth.state.user?.id,
  () => props.draft.id,
  () => props.panel.id,
  () => props.draft.samplePreset,
  () => props.panel.sketchIndex,
  () => props.panel.generatedImage?.id,
  prompt, referenceKey, anchorKey,
], ([account, draftId, panelId], [prevAccount, prevDraftId, prevPanelId]) => {
  retryKey = '';
  retryFingerprint = '';
  if (account !== prevAccount || draftId !== prevDraftId || panelId !== prevPanelId) {
    stopPolling();
    contextVersion++;
    recoveredContext = '';
    pending.value = null;
    cancelling.value = false;
    activeJob.value = null;
    panelHistory.value = [];
    if (account !== prevAccount) quota.value = null;
    candidate.value = null;
    imageReady.value = false;
    error.value = '';
    notice.value = '';
    return;
  }
  if (pending.value === 'generate' && activeJob.value && isActiveJobStatus(activeJob.value.status)) {
    notice.value = '分镜已更新；当前后台任务仍按提交时参数执行，完成后可决定是否采用。';
    return;
  }
  contextVersion++;
  const hadCandidate = candidate.value !== null;
  discardCandidate();
  notice.value = hadCandidate ? '分镜已更新，请重新取得候选图。' : '';
}, { flush: 'sync' });

watch(() => auth.state.user?.id, async account => {
  mode.value = 'off';
  asyncJobs.value = false;
  queueBackend.value = '';
  quota.value = null;
  if (!account || typeof auth.api !== 'function') return;
  try {
    const result = await auth.api('/api/panel-images', 'GET', undefined, account);
    if (!active || auth.state.user?.id !== account) return;
    if (['mock', 'ark'].includes(result?.mode)) mode.value = result.mode;
    asyncJobs.value = result?.asyncJobs === true;
    queueBackend.value = typeof result?.queue === 'string' ? result.queue : '';
  } catch { /* Mode is unavailable. */ }
}, { immediate: true });

watch([
  () => auth.state.user?.id,
  () => props.draft.id,
  () => props.panel.id,
  asyncJobs,
  () => auth.state.busy,
], ([account, , , enabled, authBusy]) => {
  if (account && enabled && !authBusy) {
    void recoverLatestJob();
  }
}, { flush: 'post', immediate: true });

async function requestCandidate(kind: 'generate' | 'upload', request: () => Promise<GeneratedImage>) {
  const version = contextVersion;
  pending.value = kind;
  error.value = '';
  notice.value = '';
  try {
    const result = await request();
    if (!active || version !== contextVersion) return;
    imageReady.value = false;
    candidate.value = result;
  } catch (reason) {
    if (active && version === contextVersion) {
      error.value = reason instanceof Error ? reason.message : '候选图未能取得，请重试。';
    }
  } finally {
    if (pending.value === kind) pending.value = null;
  }
}

function buildRenderInput(): GenerationJobInput {
  return {
    prompt: prompt.value,
    sketchIndex: props.panel.sketchIndex,
    samplePreset: props.draft.samplePreset,
    projectId: props.draft.id,
    panelId: props.panel.id,
    references: references.value,
    useSavedReferences: cast.value.some(({ character }) => !!character.versions?.length),
    anchors: props.panel.anchorReferences ?? [],
    useSavedAnchors: !!props.draft.anchors?.length,
  };
}

async function generate() {
  const account = auth.state.user?.id;
  if (!account || mode.value === 'off' || busy.value || !props.panel.action.trim()) return;
  const input = buildRenderInput();

  if (asyncJobs.value) {
    const version = contextVersion;
    const fingerprint = JSON.stringify(input);
    const idempotencyKey = retryKey && retryFingerprint === fingerprint ? retryKey : crypto.randomUUID();
    retryKey = idempotencyKey;
    retryFingerprint = fingerprint;
    stopPolling();
    pending.value = 'generate';
    error.value = '';
    notice.value = '正在提交后台生成任务…';
    try {
      const job = await createPanelJob(auth, account, props.draft.id, input, idempotencyKey);
      if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
      retryKey = '';
      retryFingerprint = '';
      dismissedJobIds.delete(job.id);
      recoveredContext = `${account}:${props.draft.id}:${props.panel.id}`;
      applyJobState(job, false, version);
      void refreshQuota();
    } catch (reason) {
      if (!active || version !== contextVersion) return;
      const status = reason && typeof reason === 'object' && 'status' in reason ? (reason as { status?: number }).status : undefined;
      if (status && status >= 400 && status < 500) {
        retryKey = '';
        retryFingerprint = '';
      }
      pending.value = null;
      notice.value = '';
      error.value = reason instanceof Error ? reason.message : '后台任务创建失败，请重试。';
      void refreshQuota();
    }
    return;
  }

  const submittedReferences = referenceKey.value;
  const submittedAnchors = anchorKey.value;
  await requestCandidate('generate', async () => {
    const result = await auth.api('/api/panel-images', 'POST', input, account, {}, 130000);
    if (!isUUID(result?.id) || !['mock', 'ark'].includes(result.source)
        || JSON.stringify(result.references ?? []) !== submittedReferences
        || !Array.isArray(result.anchors ?? []) || anchorSignature(result.anchors ?? []) !== submittedAnchors) {
      throw new Error('生成服务返回了无法识别的结果。');
    }
    return result;
  });
}

async function cancelActiveJob() {
  const account = auth.state.user?.id;
  const current = activeJob.value;
  if (!account || !current || !canRequestCancel.value || cancelling.value) return;
  const version = contextVersion;
  cancelling.value = true;
  error.value = '';
  try {
    const { disposition, job } = await cancelPanelJob(auth, account, current.id);
    if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
    applyJobState(job, false, version);
    void refreshQuota();
    if (disposition === 'requested') {
      notice.value = '已提交取消请求；当前服务已开始执行，若无法拦截上游推理将保留真实结果与费用记录。';
    } else if (disposition === 'terminal') {
      notice.value = '任务已结束，无法取消；已同步最新状态。';
    }
  } catch (reason) {
    if (active && version === contextVersion) {
      error.value = reason instanceof Error ? reason.message : '取消任务失败，请刷新状态重试。';
    }
  } finally {
    cancelling.value = false;
  }
}

async function refreshJobStatus() {
  const account = auth.state.user?.id;
  if (!account || !asyncJobs.value || cancelling.value) return;
  const version = contextVersion;
  const current = activeJob.value;
  void refreshQuota();
  if (!current) {
    await recoverLatestJob(true);
    return;
  }
  error.value = '';
  try {
    const latest = await getPanelJob(auth, account, current.id);
    if (!active || version !== contextVersion || auth.state.user?.id !== account) return;
    applyJobState(latest, false, version);
  } catch (reason) {
    if (active && version === contextVersion) {
      error.value = reason instanceof Error ? reason.message : '暂时无法获取任务状态，请稍后重试。';
    }
  }
}

async function upload(event: Event) {
  const input = event.currentTarget as HTMLInputElement;
  const image = input.files?.[0];
  input.value = '';
  const account = auth.state.user?.id;
  if (!account || !image || busy.value) return;
  if (!['image/png', 'image/jpeg'].includes(image.type) || image.size > 12 * 1024 * 1024) {
    error.value = '请选择不超过 12 MiB 的 PNG 或 JPEG。';
    return;
  }
  const form = new FormData();
  form.set('projectId', props.draft.id);
  form.set('panelId', props.panel.id);
  form.set('image', image);
  await requestCandidate('upload', async () => {
    const result = await auth.api('/api/panel-images/upload', 'POST', form, account, {}, 30000);
    if (!isUUID(result?.id) || result.source !== 'upload') throw new Error('上传服务返回了无法识别的结果。');
    return { id: result.id, source: 'upload' };
  });
}

function adopt() {
  const selected = candidate.value;
  if (!selected || !imageReady.value || busy.value) return;
  discardCandidate();
  props.panel.previousImage = props.panel.generatedImage;
  props.panel.generatedImage = selected;
  notice.value = '已采用候选图，请保存漫画项目。';
  toast.success(notice.value, { id: 'panel-adopt' });
}

function restorePrevious() {
  const previous = props.panel.previousImage;
  const current = props.panel.generatedImage;
  if (!previous || !current || busy.value || candidate.value) return;
  props.panel.previousImage = current;
  props.panel.generatedImage = previous;
  notice.value = '已恢复上一张，请保存漫画项目。';
  toast.success(notice.value, { id: 'panel-adopt' });
}

function panelImageURL(id: string) {
  return `/api/panel-images/${auth.state.user?.id}/${id}`;
}
</script>

<template>
  <section class="panel-generation" aria-label="单格生成">
    <div class="section-heading"><h2>单格生成</h2></div>
    <p v-if="!auth.state.user">登录后可生成或上传候选图。</p>
    <template v-else>
      <div class="panel-image-actions">
        <button
          v-if="mode !== 'off'"
          type="button"
          class="wb-button"
          :disabled="busy || !panel.action.trim() || !!quotaBlockedReason"
          @click="generate"
        >
          {{
            pending === 'generate'
              ? (activeJob?.status === 'QUEUED' ? '任务排队中…' : activeJob?.status === 'CANCEL_REQUESTED' ? '已请求取消…' : '后台生成中…')
              : mode === 'ark' ? '生成 1 张（约 ¥0.12）' : '生成演示候选图'
          }}
        </button>
        <button v-if="panel.previousImage" type="button" class="wb-button" :disabled="busy || !!candidate" @click="restorePrevious">恢复上一张</button>
      </div>
      <div v-if="asyncJobs && quota" class="panel-quota-bar" aria-label="生成并发与今日额度">
        <span>并发 <strong>{{ quota.activeJobs }}/{{ quota.maxActivePerUser }}</strong></span>
        <span>今日额度 <strong>{{ quota.dailyUsed }}/{{ quota.dailyLimit }}</strong></span>
        <span>全局排队 <strong>{{ quota.globalQueuedJobs }}/{{ quota.maxGlobalQueue }}</strong></span>
        <span v-if="quota.mode === 'ark'">
          今日估算 <strong>{{ formatFenToYuan(quota.estimatedSpendFen) }}</strong>
          <template v-if="quota.dailyBudgetFen > 0"> / {{ formatFenToYuan(quota.dailyBudgetFen) }}</template>
        </span>
        <span v-else>演示成本 <strong>¥0.00</strong></span>
        <span v-if="quota.unconfirmedCostJobs > 0" class="panel-quota-warn">待核对费用 {{ quota.unconfirmedCostJobs }} 笔</span>
      </div>
      <p v-if="quotaBlockedReason" class="panel-generation-feedback" role="status" aria-live="polite">{{ quotaBlockedReason }}</p>
      <div
        v-if="asyncJobs && activeJob"
        class="panel-job-card"
        :data-job-id="activeJob.id"
        :data-job-status="activeJob.status"
        :data-job-stage="activeJob.stage"
        aria-label="后台生成任务状态"
      >
        <div class="panel-job-header">
          <span class="panel-job-badge" :class="'status-' + activeJob.status.toLowerCase()">{{ jobStatusLabel(activeJob.status) }}</span>
          <span class="panel-job-meta">{{ activeJob.stageLabel }} · {{ activeJob.progress }}%</span>
          <span v-if="queueLabel" class="panel-job-meta">队列：{{ queueLabel }}</span>
          <span v-if="!currentJobMatches && activeJob.status === 'SUCCEEDED'" class="panel-job-meta">参数已变更</span>
        </div>
        <progress
          class="panel-job-progress"
          :class="'status-' + activeJob.status.toLowerCase()"
          max="100"
          :value="activeJob.progress"
          :aria-label="`${activeJob.stageLabel}（${activeJob.progress}%）`"
        />
        <div class="panel-job-details">
          <span>{{ costStatusLabel(activeJob.costStatus, activeJob.estimatedCostFen) }}</span>
          <span>自动重试上限：{{ activeJob.maxRetries }} 次</span>
          <span v-if="activeJob.status === 'QUEUED' && activeJob.queuePosition">
            前方约有 {{ Math.max(0, activeJob.queuePosition - 1) }} 个排队任务
          </span>
          <span v-if="activeJob.cancelRequested && activeJob.status === 'SUCCEEDED'">曾请求取消（已完成）</span>
        </div>
        <p v-if="cancelCapabilityNote(activeJob)" class="panel-job-note">{{ cancelCapabilityNote(activeJob) }}</p>
        <div v-if="canRequestCancel || isActiveJobStatus(activeJob.status) || pollPaused" class="panel-job-actions">
          <button v-if="canRequestCancel" type="button" class="wb-button" :disabled="cancelling" @click="cancelActiveJob">
            {{ cancelling ? '正在提交取消…' : activeJob.status === 'QUEUED' ? '取消排队' : '请求取消' }}
          </button>
          <button type="button" class="wb-button" :disabled="cancelling" @click="refreshJobStatus">刷新状态</button>
        </div>
      </div>
      <details v-if="asyncJobs && panelHistory.length" class="panel-job-history">
        <summary>本格最近任务与费用记录（{{ panelHistory.length }}）</summary>
        <ul>
          <li v-for="item in panelHistory" :key="item.id">
            <span class="panel-job-badge" :class="'status-' + item.status.toLowerCase()">{{ jobStatusLabel(item.status) }}</span>
            <span>{{ item.stageLabel }}</span>
            <span class="panel-job-meta">{{ costStatusLabel(item.costStatus, item.estimatedCostFen) }}</span>
            <span v-if="item.errorMessage && item.status !== 'SUCCEEDED'" class="panel-job-history-error">{{ item.errorMessage }}</span>
          </li>
        </ul>
      </details>
      <label class="panel-image-upload">上传候选图
        <input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="upload">
      </label>
      <p v-if="pending === 'upload'" role="status" aria-live="polite">正在上传候选图…</p>
      <p v-if="mode === 'ark'">
        生成会将分镜描述和参考图发送给火山方舟。{{ asyncJobs ? '任务已接入后台持久化队列、并发限流与额度台账，刷新页面可恢复进度。' : '' }}
      </p>
      <p v-else-if="mode === 'mock'">
        演示模式使用本地样例图。{{ asyncJobs ? `后台持久化队列已开启（${queueLabel || '已就绪'}），刷新页面可恢复任务与候选图。` : '' }}
      </p>
      <p v-if="versionLabel && mode !== 'off'">本格选择 {{ versionLabel }}。修改角色或参考后，请先保存项目。</p>
    </template>
    <p v-if="error" class="panel-generation-feedback" role="alert">{{ error }}</p>
    <p v-if="notice" class="panel-generation-feedback" role="status" aria-live="polite">{{ notice }}</p>
    <div v-if="candidate && auth.state.user" class="panel-candidate" aria-label="候选图对照">
      <div class="panel-image-comparison" :class="{ paired: !!panel.generatedImage }">
        <figure v-if="panel.generatedImage">
          <img :src="panelImageURL(panel.generatedImage.id)" alt="当前采用图">
          <figcaption>当前采用图</figcaption>
        </figure>
        <figure class="panel-candidate-image">
          <img :key="candidate.id" :src="panelImageURL(candidate.id)" alt="当前分镜候选图"
            @load="imageReady = true" @error="imageReady = false; error = '候选图加载失败。'">
          <figcaption>{{ candidate.source === 'mock' ? '演示候选图' : '候选图' }} · 待确认</figcaption>
        </figure>
      </div>
      <div class="panel-image-actions">
        <button type="button" class="wb-button primary" :disabled="!imageReady || busy" @click="adopt">确认采用</button>
        <button type="button" class="wb-button" :disabled="busy" @click="discardCandidate">放弃候选</button>
      </div>
    </div>
    <p v-if="panel.generatedImage && adoptedVersionLabel">当前采用图使用 {{ adoptedVersionLabel }}。</p>
    <p v-if="panel.generatedImage?.anchors?.length">本图参考记录：{{ panel.generatedImage.anchors.map(anchor => anchor.name + (anchor.visibility === 'OCCLUDED' ? '（遮挡）' : '')).join('、') }}。</p>
    <label v-if="hasViewReferences" class="panel-outfit">本格参考方向
      <select v-model="panel.referenceView">
        <option :value="undefined">跟随镜头 · {{ referenceViews.find(view => view.id === selectedView)?.name }}</option>
        <option v-for="view in referenceViews" :key="view.id" :value="view.id">{{ view.name }}</option>
      </select>
    </label>
    <div v-for="{ character, version } in cast.filter(item => item.version?.frontImageId)" :key="character.id" class="panel-reference-inputs">
      <figure v-if="selectedView === 'FRONT'"><img :src="referenceURL(character.id, version!.imageId)" :alt="character.name + '的脸部生成参考'"><figcaption>脸部锚定</figcaption></figure>
      <figure><img :src="referenceURL(character.id, bodyReferenceImage(version!, panel))" :alt="character.name + '的本格单人视角参考'"><figcaption>{{ referenceViews.find(view => view.id === selectedView)?.name }} · 单人轮廓</figcaption></figure>
    </div>
    <p v-if="hasViewReferences && selectedView !== 'FRONT'">本格只用对应方向的单人图，减少正脸参考干扰镜头方向。</p>
    <label v-for="{ character } in anchoredCast" :key="character.id" class="panel-outfit">
      {{ character.name }}的本格服装
      <input :value="outfitFor(character.id)" :placeholder="character.costume || '留空则使用角色默认服装'"
        maxlength="300" @input="changeOutfit(character.id, $event)">
    </label>
    <GenerationAnchors :draft="draft" :panel="panel" />
  </section>
</template>

<style scoped>
.panel-image-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.panel-quota-bar { margin: 10px 0; padding: 8px 10px; border: 1px solid #dfd7cc; border-radius: 6px; background: #f8f4ee; display: flex; flex-wrap: wrap; gap: 8px 14px; font-size: 12px; color: #54493f; }
.panel-quota-bar strong { color: #2b231d; font-weight: 600; }
.panel-quota-warn { color: #8c241b; font-weight: 600; }
.panel-job-card { margin: 10px 0; padding: 10px 12px; border: 1px solid #d7cfc4; border-radius: 6px; background: #fbf8f3; display: grid; gap: 8px; }
.panel-job-header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
.panel-job-badge { display: inline-flex; align-items: center; padding: 2px 8px; border-radius: 999px; font-size: 12px; font-weight: 600; background: #e8e1d8; color: #3c322b; }
.panel-job-badge.status-queued, .panel-job-badge.status-running, .panel-job-badge.status-cancel_requested { background: #f3e3c8; color: #6e4512; }
.panel-job-badge.status-succeeded { background: #dbece0; color: #1e5631; }
.panel-job-badge.status-failed, .panel-job-badge.status-needs_reconciliation { background: #f6d9d5; color: #8c241b; }
.panel-job-badge.status-cancelled { background: #e6e3df; color: #544c45; }
.panel-job-meta { font-size: 12px; color: #5f564d; }
.panel-job-progress { appearance: none; -webkit-appearance: none; width: 100%; height: 8px; border: 0; border-radius: 999px; overflow: hidden; background: #e8e0d5; }
.panel-job-progress::-webkit-progress-bar { background: #e8e0d5; border-radius: 999px; }
.panel-job-progress::-webkit-progress-value { background: #d96b27; border-radius: 999px; transition: width 0.2s ease; }
.panel-job-progress::-moz-progress-bar { background: #d96b27; border-radius: 999px; }
.panel-job-progress.status-succeeded::-webkit-progress-value,
.panel-job-progress.status-succeeded::-moz-progress-bar { background: #2e7d47; }
.panel-job-progress.status-failed::-webkit-progress-value,
.panel-job-progress.status-failed::-moz-progress-bar,
.panel-job-progress.status-needs_reconciliation::-webkit-progress-value,
.panel-job-progress.status-needs_reconciliation::-moz-progress-bar { background: #b5382a; }
.panel-job-details { display: flex; flex-wrap: wrap; gap: 6px 12px; font-size: 12px; color: #5f564d; }
.panel-job-note { margin: 0; font-size: 12px; color: #64594e; overflow-wrap: anywhere; }
.panel-job-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.panel-job-history { margin: 10px 0; padding: 8px 10px; border: 1px solid #e3dcd2; border-radius: 6px; background: #fffdfa; font-size: 12px; }
.panel-job-history summary { cursor: pointer; font-weight: 600; color: #473c33; }
.panel-job-history ul { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 6px; }
.panel-job-history li { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; padding-top: 6px; border-top: 1px dashed #e7e0d6; }
.panel-job-history-error { flex-basis: 100%; color: #8c241b; overflow-wrap: anywhere; }
.panel-generation-feedback { overflow-wrap: anywhere; }
.panel-image-upload { display: grid; gap: 6px; margin: 12px 0; }
.panel-image-upload input { width: 100%; min-width: 0; font: inherit; }
.panel-candidate { margin: 14px 0; }
.panel-image-comparison { display: grid; gap: 8px; margin-bottom: 10px; }
.panel-image-comparison.paired { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.panel-image-comparison figure { margin: 0; overflow: hidden; border: 1px solid #d7cfc4; border-radius: 5px; background: #fffefa; }
.panel-image-comparison .panel-candidate-image { border-color: #cb874f; }
.panel-image-comparison img { display: block; width: 100%; aspect-ratio: 4 / 3; object-fit: contain; background: #211e1b; }
.panel-image-comparison figcaption { padding: 6px 8px; color: #514239; font-size: 13px; }
.panel-outfit { display: grid; gap: 4px; margin-block: 8px; }
.panel-reference-inputs { display:flex; gap:12px; margin:12px 0; padding:10px; background:#f4f1ed; border-radius:5px; }
.panel-reference-inputs figure { margin:0; text-align:center; }
.panel-reference-inputs img { display:block; width:110px; height:130px; object-fit:contain; background:#fff; }
.panel-reference-inputs figcaption { font-size:12px; margin-top:5px; color:#71695f; }
</style>
