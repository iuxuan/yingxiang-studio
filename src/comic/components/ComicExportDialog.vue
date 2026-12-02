<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { NO_SAMPLE_SKETCH, type ComicDraft } from '../draft.ts';
import { composeReadingPages, currentReadingPreset, type ReadingPreset } from '../reading.ts';
import {
  renderComicPngExport,
  revokeExportedPages,
  triggerPngDownload,
  type ExportedPngPage,
} from '../exportPng.ts';
import Icon from './WorkbenchIcon.vue';

const props = defineProps<{ draft: ComicDraft }>();
const emit = defineEmits<{ backup: [] }>();
const auth = useAuth();
const uid = useId();
const dialog = ref<HTMLDialogElement | null>(null);
const selectedPreset = ref<ReadingPreset>(currentReadingPreset(props.draft));
const busy = ref(false);
const error = ref('');
const statusText = ref('');
const pages = ref<ExportedPngPage[]>([]);
const fallbackCount = ref(0);
const missingImageCount = ref(0);
let requestToken = 0;

const pageCount = computed(() => composeReadingPages(props.draft.panels).length);
const hasSamples = computed(() =>
  props.draft.panels.some(
    panel => panel.generatedImage?.source === 'mock' || (!panel.generatedImage && panel.sketchIndex !== NO_SAMPLE_SKETCH),
  ),
);
const hasUndrawn = computed(() =>
  props.draft.panels.some(panel => !panel.generatedImage && panel.sketchIndex === NO_SAMPLE_SKETCH),
);

const exportOptions = computed(() => [
  {
    id: 'KR_STRIP' as ReadingPreset,
    name: '长条 PNG（整话单图）',
    note: '韩漫纵向条漫排版，适合手机连续阅读与直接分享。',
  },
  {
    id: 'CN_PAGE' as ReadingPreset,
    name: `国漫分页 PNG（左 → 右 · ${pageCount.value} 页）`,
    note: '与国漫彩页阅读预览一致的按页网格与文字位置。',
  },
  {
    id: 'JP_PAGE' as ReadingPreset,
    name: `日漫分页 PNG（右 → 左 · ${pageCount.value} 页）`,
    note: '与日漫页漫阅读预览一致的右→左格序与边框。',
  },
]);

function clearResults() {
  requestToken++;
  if (pages.value.length) {
    revokeExportedPages(pages.value);
    pages.value = [];
  }
  error.value = '';
  statusText.value = '';
  fallbackCount.value = 0;
  missingImageCount.value = 0;
}

function open(preset?: ReadingPreset) {
  clearResults();
  selectedPreset.value = preset ?? currentReadingPreset(props.draft);
  dialog.value?.showModal();
}

function close() {
  dialog.value?.close();
}

function handleDialogClose() {
  clearResults();
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

async function generateExport() {
  if (busy.value) return;
  clearResults();
  const current = ++requestToken;
  busy.value = true;
  statusText.value = '正在按当前排版合成 PNG 图片…';
  try {
    const result = await renderComicPngExport(props.draft, selectedPreset.value, auth.state.user?.id);
    if (current !== requestToken) {
      revokeExportedPages(result.pages);
      return;
    }
    pages.value = result.pages;
    fallbackCount.value = result.fallbackCount;
    missingImageCount.value = result.missingImageCount;
    if (result.pages.length === 1) {
      triggerPngDownload(result.pages[0]!);
      statusText.value = `已生成并开始下载长条 PNG（${result.pages[0]!.width} × ${result.pages[0]!.height} px）。`;
    } else {
      statusText.value = `已生成 ${result.pages.length} 页 PNG，可逐页预览并下载。`;
    }
  } catch (reason) {
    if (current === requestToken) {
      error.value = reason instanceof Error ? reason.message : '导出 PNG 失败，请重试。';
      statusText.value = '';
    }
  } finally {
    if (current === requestToken) busy.value = false;
  }
}

async function downloadAllPages() {
  for (const page of pages.value) {
    triggerPngDownload(page);
    await new Promise(resolve => setTimeout(resolve, 180));
  }
  statusText.value = `已依次触发全部 ${pages.value.length} 页 PNG 下载。`;
}

watch([selectedPreset, () => props.draft.id], () => {
  if (pages.value.length || error.value) clearResults();
});

onBeforeUnmount(clearResults);

defineExpose({ open, close });
</script>

<template>
  <dialog
    ref="dialog"
    class="workbench-dialog comic-export-dialog"
    :aria-labelledby="`${uid}-export-title`"
    @close="handleDialogClose"
  >
    <div class="dialog-title">
      <h2 :id="`${uid}-export-title`">导出漫画 PNG</h2>
      <button type="button" class="square-button" aria-label="关闭导出窗口" @click="close">
        <Icon name="close" />
      </button>
    </div>

    <p class="quiet-note export-disclosure">
      按当前阅读排版与文字位置直接合成 PNG 图片，不调用 AI 生成接口。
      <template v-if="hasSamples || hasUndrawn">
        当前作品含{{ hasSamples ? '内置样例或模拟图' : '' }}{{ hasSamples && hasUndrawn ? '及' : '' }}{{ hasUndrawn ? '待绘制占位格' : '' }}，导出将如实保留当前画面。
      </template>
    </p>

    <fieldset class="export-preset-group">
      <legend>选择导出格式</legend>
      <div class="export-preset-options">
        <label
          v-for="option in exportOptions"
          :key="option.id"
          :for="`${uid}-export-${option.id}`"
          class="export-preset-option"
          :class="{ selected: selectedPreset === option.id }"
        >
          <input
            :id="`${uid}-export-${option.id}`"
            v-model="selectedPreset"
            type="radio"
            :name="`${uid}-export-preset`"
            :value="option.id"
            :disabled="busy"
          >
          <span>
            <strong>{{ option.name }}</strong>
            <small>{{ option.note }}</small>
          </span>
        </label>
      </div>
    </fieldset>

    <div class="export-primary-actions">
      <button type="button" class="wb-button primary" :disabled="busy" @click="generateExport">
        <Icon name="upload" :size="16" />
        {{ busy ? '正在合成 PNG…' : selectedPreset === 'KR_STRIP' ? '生成并下载长条 PNG' : '生成分页 PNG' }}
      </button>
      <button
        v-if="pages.length > 1"
        type="button"
        class="wb-button"
        :disabled="busy"
        @click="downloadAllPages"
      >
        下载全部 {{ pages.length }} 页
      </button>
      <button type="button" class="wb-button" :disabled="busy" @click="emit('backup')">
        下载 JSON 草稿备份
      </button>
    </div>

    <p v-if="statusText" class="export-status" role="status">{{ statusText }}</p>
    <p v-if="error" class="account-error" role="alert">{{ error }}</p>
    <p v-if="fallbackCount > 0" class="export-note" role="status">
      其中 {{ fallbackCount }} 格画内文字超过画面高度三分之一，导出时已自动退到画外下方，不修改已保存的位置偏好。
    </p>
    <p v-if="missingImageCount > 0" class="export-note" role="status">
      有 {{ missingImageCount }} 格图片未能读取，已按占位或样例补全。
    </p>

    <ul v-if="pages.length" class="export-result-list" aria-label="已生成的漫画 PNG 文件">
      <li v-for="page in pages" :key="page.id" class="export-result-card">
        <div class="export-result-thumb">
          <img
            :src="page.url"
            :alt="`${draft.title || '未命名漫画'} 导出预览 第 ${page.pageNumber} 页`"
            :width="page.logicalWidth"
            :height="page.logicalHeight"
          >
        </div>
        <div class="export-result-meta">
          <strong>{{ page.filename }}</strong>
          <span>{{ page.width }} × {{ page.height }} px · {{ formatBytes(page.size) }} · {{ page.scale }}x</span>
          <a
            class="wb-button export-download-link"
            :href="page.url"
            :download="page.filename"
            :aria-label="`下载 ${page.filename}`"
          >
            {{ pages.length > 1 ? `下载第 ${page.pageNumber} 页 PNG` : '重新下载 PNG' }}
          </a>
        </div>
      </li>
    </ul>
  </dialog>
</template>
