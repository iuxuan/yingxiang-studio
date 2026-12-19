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
import {
  renderComicPdfExport,
  revokeExportedPdf,
  triggerPdfDownload,
  type ComicPdfExportResult,
} from '../exportPdf.ts';
import Icon from './WorkbenchIcon.vue';

const props = defineProps<{ draft: ComicDraft }>();
const emit = defineEmits<{ backup: [] }>();
const auth = useAuth();
const uid = useId();
const dialog = ref<HTMLDialogElement | null>(null);
const selectedPreset = ref<ReadingPreset>(currentReadingPreset(props.draft));
const busyKind = ref<'png' | 'pdf' | null>(null);
const busy = computed(() => busyKind.value !== null);
const error = ref('');
const statusText = ref('');
const pages = ref<ExportedPngPage[]>([]);
const pdfResult = ref<ComicPdfExportResult | null>(null);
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
    note: '韩漫纵向条漫排版，适合手机连续阅读与直接分享，也支持导出单页长条 PDF。',
  },
  {
    id: 'CN_PAGE' as ReadingPreset,
    name: `国漫分页 PNG（左 → 右 · ${pageCount.value} 页）`,
    note: '与国漫彩页阅读预览一致的按页网格，支持逐页 PNG 或左→右装订多页 PDF。',
  },
  {
    id: 'JP_PAGE' as ReadingPreset,
    name: `日漫分页 PNG（右 → 左 · ${pageCount.value} 页）`,
    note: '与日漫页漫阅读预览一致的右→左格序，支持逐页 PNG 或右→左（R2L）装订多页 PDF。',
  },
]);

function clearResults() {
  requestToken++;
  if (pages.value.length) {
    revokeExportedPages(pages.value);
    pages.value = [];
  }
  if (pdfResult.value) {
    revokeExportedPdf(pdfResult.value);
    pdfResult.value = null;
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
  busyKind.value = 'png';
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
    if (current === requestToken) busyKind.value = null;
  }
}

async function generatePdfExport() {
  if (busy.value) return;
  clearResults();
  const current = ++requestToken;
  busyKind.value = 'pdf';
  statusText.value = '正在按当前排版合订多页 PDF…';
  try {
    const result = await renderComicPdfExport(props.draft, selectedPreset.value, auth.state.user?.id);
    if (current !== requestToken) {
      revokeExportedPdf(result);
      return;
    }
    pdfResult.value = result;
    fallbackCount.value = result.fallbackCount;
    missingImageCount.value = result.missingImageCount;
    triggerPdfDownload(result);
    const directionNote = result.preset === 'KR_STRIP'
      ? '长条单页'
      : result.rtl ? '右→左（R2L）装订' : '左→右（L2R）装订';
    statusText.value = `已生成并开始下载 PDF（共 ${result.pageCount} 页 · ${directionNote} · ${formatBytes(result.size)}）。`;
  } catch (reason) {
    if (current === requestToken) {
      error.value = reason instanceof Error ? reason.message : '导出 PDF 失败，请重试。';
      statusText.value = '';
    }
  } finally {
    if (current === requestToken) busyKind.value = null;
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
  if (pages.value.length || pdfResult.value || error.value) clearResults();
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
    @click.self="close"
  >
    <div class="dialog-head">
      <h2 :id="`${uid}-export-title`">导出漫画 PNG / PDF</h2>
      <button type="button" class="dialog-close" aria-label="关闭导出窗口" @click="close">
        <Icon name="close" :size="16" />
      </button>
    </div>

    <div class="dialog-body">
      <p class="quiet-note export-disclosure">
        按当前阅读排版与文字位置直接合成 PNG 图片或多页 PDF，不调用 AI 生成接口。
        <template v-if="hasSamples || hasUndrawn">
          当前含{{ hasSamples ? '内置样例图' : '' }}{{ hasSamples && hasUndrawn ? '及' : '' }}{{ hasUndrawn ? '待绘制占位格' : '' }}，导出将如实保留。
        </template>
      </p>

      <fieldset class="export-preset-group">
        <legend>选择导出排版</legend>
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
            <strong>{{ option.name }}</strong>
          </label>
        </div>
      </fieldset>

      <p v-if="statusText" class="export-status" role="status" aria-live="polite">{{ statusText }}</p>
      <p v-if="error" class="account-error" role="alert">{{ error }}</p>
      <p v-if="fallbackCount > 0" class="export-note" role="status">
        其中 {{ fallbackCount }} 格画内文字超过画面高度三分之一，导出时已自动退到画外下方，不修改已保存的位置偏好。
      </p>
      <p v-if="missingImageCount > 0" class="export-note" role="status">
        有 {{ missingImageCount }} 格图片未能读取，已按占位或样例补全。
      </p>

      <section v-if="pdfResult" class="export-pdf-summary" aria-label="已生成的漫画 PDF 文件">
        <div class="export-pdf-header">
          <div>
            <strong>{{ pdfResult.filename }}</strong>
            <span>
              共 {{ pdfResult.pageCount }} 页 · {{ formatBytes(pdfResult.size) }} ·
              {{ pdfResult.preset === 'KR_STRIP' ? '长条单页' : pdfResult.rtl ? '日漫右→左装订（R2L）' : '国漫左→右装订（L2R）' }}
            </span>
          </div>
          <a
            class="wb-button primary export-download-link"
            :href="pdfResult.url"
            :download="pdfResult.filename"
            :aria-label="`下载 ${pdfResult.filename}`"
          >
            重新下载 PDF
          </a>
        </div>
        <ol class="export-pdf-thumbs" aria-label="PDF 页面缩略顺序">
          <li v-for="preview in pdfResult.previews" :key="preview.id">
            <img
              :src="preview.url"
              :alt="`${draft.title || '未命名漫画'} PDF 第 ${preview.pageNumber} 页`"
              :width="preview.logicalWidth"
              :height="preview.logicalHeight"
            >
            <span>第 {{ String(preview.pageNumber).padStart(2, '0') }} 页 · {{ preview.width }}×{{ preview.height }}</span>
          </li>
        </ol>
      </section>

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
    </div>

    <div class="dialog-footer export-dialog-footer">
      <button type="button" class="dialog-link-btn" :disabled="busy" @click="emit('backup')">
        下载 JSON 草稿备份
      </button>
      <div class="dialog-footer-actions">
        <button
          v-if="pages.length > 1"
          type="button"
          class="wb-button"
          :disabled="busy"
          @click="downloadAllPages"
        >
          下载全部 {{ pages.length }} 页
        </button>
        <button type="button" class="wb-button" :disabled="busy" @click="generatePdfExport">
          <Icon name="book" :size="15" />
          <span>{{ busyKind === 'pdf' ? '正在合成 PDF…' : selectedPreset === 'KR_STRIP' ? '导出长条 PDF' : '导出分页 PDF' }}</span>
        </button>
        <button type="button" class="wb-button primary" :disabled="busy" @click="generateExport">
          <Icon name="download" :size="15" />
          <span>{{ busyKind === 'png' ? '正在合成 PNG…' : selectedPreset === 'KR_STRIP' ? '导出长条 PNG' : '导出分页 PNG' }}</span>
        </button>
      </div>
    </div>
  </dialog>
</template>
