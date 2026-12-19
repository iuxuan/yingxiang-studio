<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { NO_SAMPLE_SKETCH, panelArtIndex, styleOptions, type ComicDraft } from '../draft.ts';
import { currentReadingPreset, readingPresets, applyReadingPreset, type ReadingPreset } from '../reading.ts';
import AssetTile from './AssetTile.vue';
import ImmersiveReader from './ImmersiveReader.vue';
import StoryboardReview from './StoryboardReview.vue';
import Icon from './WorkbenchIcon.vue';
import '../reader.css';

const props = defineProps<{ draft: ComicDraft; warnings: string[]; saving?: boolean; saveLabel?: string; fullscreen?: boolean }>();
const emit = defineEmits<{ edit: [id: string]; settings: []; export: []; exportPng: [preset: ReadingPreset]; save: []; toggleFullscreen: [] }>();

const mode = ref<'read' | 'review'>('read');
const currentPanelId = ref(props.draft.panels[0]?.id || '');
const readerRef = ref<InstanceType<typeof ImmersiveReader> | null>(null);
const railRef = ref<HTMLElement | null>(null);

const hasSamples = computed(() =>
  props.draft.panels.some(panel => panel.generatedImage?.source === 'mock' || (!panel.generatedImage && panel.sketchIndex !== NO_SAMPLE_SKETCH)),
);
const hasUndrawn = computed(() =>
  props.draft.panels.some(panel => !panel.generatedImage && panel.sketchIndex === NO_SAMPLE_SKETCH),
);
const position = computed(() => Math.max(1, props.draft.panels.findIndex(panel => panel.id === currentPanelId.value) + 1));
const activeStyleName = computed(() =>
  (styleOptions.find(s => s.id === props.draft.stylePreset)?.name ?? '3D 半写实二次元').replace(/\s*·\s*/g, ' '),
);
const activeFormatIdx = computed(() => {
  const active = currentReadingPreset(props.draft);
  return Math.max(0, readingPresets.findIndex(item => item.id === active));
});
const menu = ref<HTMLDetailsElement | null>(null);

watch(() => props.draft.id, () => { currentPanelId.value = props.draft.panels[0]?.id || ''; });

watch(currentPanelId, () => {
  const activeEl = railRef.value?.querySelector<HTMLElement>('.af-rail-thumb.active');
  activeEl?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
}, { flush: 'post' });

function changePreset(preset: ReadingPreset) { applyReadingPreset(props.draft, preset); }
function edit() { emit('edit', currentPanelId.value || props.draft.panels[0]!.id); }
function settings() { if (menu.value) menu.value.open = false; emit('settings'); }
function openPngExport() { if (menu.value) menu.value.open = false; emit('exportPng', currentReadingPreset(props.draft)); }
function jumpTo(panelId: string) {
  currentPanelId.value = panelId;
  if (mode.value !== 'read') mode.value = 'read';
  readerRef.value?.jumpToPanel(panelId);
}
function dismissMenu(event: PointerEvent) {
  if (menu.value?.open && event.target instanceof Node && !menu.value.contains(event.target)) menu.value.open = false;
}
function closeMenu() {
  if (menu.value) menu.value.open = false;
  menu.value?.querySelector('summary')?.focus();
}

onMounted(() => document.addEventListener('pointerdown', dismissMenu));
onBeforeUnmount(() => document.removeEventListener('pointerdown', dismissMenu));
</script>

<template>
  <section class="reading-room reading-experience af-reader-layout" aria-label="漫画阅读预览">
    <!-- Left Vertical Page/Panel Thumbnail Rail -->
    <aside ref="railRef" class="af-reader-rail" aria-label="分镜缩略图快速跳转">
      <button
        v-for="(panel, idx) in draft.panels"
        :key="panel.id"
        type="button"
        class="af-rail-thumb"
        :class="{ active: currentPanelId === panel.id }"
        :aria-current="currentPanelId === panel.id ? 'true' : undefined"
        :aria-label="`跳转到第 ${idx + 1} 格`"
        @click="jumpTo(panel.id)"
      >
        <AssetTile
          :preset="draft.samplePreset"
          :generated="panel.generatedImage"
          :index="panelArtIndex(panel)"
          :label="`第 ${idx + 1} 格缩略图`"
        />
        <span>{{ String(idx + 1).padStart(2, '0') }}</span>
      </button>
    </aside>

    <!-- Center Comic Stage -->
    <div class="af-reader-stage">
      <header class="reader-header">
        <button class="reader-back" aria-label="返回创作" @click="edit">
          <Icon name="arrowLeft" :size="16" />
          <span>返回创作</span>
        </button>

        <div class="reader-book-title">
          <strong>{{ draft.title || '未命名漫画' }}</strong>
          <small>
            第 01 话
            <span class="reader-source-badge">{{ hasSamples ? '含样例图' : hasUndrawn ? '有待绘制分镜' : '生成稿' }}</span>
          </small>
        </div>

        <div
          class="reader-format-tabs"
          role="group"
          aria-label="阅读版式"
          :style="{ '--fmt-count': readingPresets.length, '--fmt-idx': activeFormatIdx }"
        >
          <span class="reader-format-glider" aria-hidden="true" />
          <button
            v-for="preset in readingPresets"
            :key="preset.id"
            type="button"
            :aria-pressed="currentReadingPreset(draft) === preset.id"
            @click="changePreset(preset.id)"
          >
            {{ preset.name }}
          </button>
        </div>

        <div class="reader-header-actions">
          <button type="button" class="reader-export-png" aria-label="导出漫画 PNG" @click="openPngExport">
            <Icon name="download" :size="15" />
            <span>导出 PNG</span>
          </button>
          <button
            class="reader-review-toggle"
            :aria-label="mode === 'read' ? '分镜审阅' : '继续阅读'"
            :aria-pressed="mode === 'review'"
            @click="mode = mode === 'review' ? 'read' : 'review'"
          >
            <Icon :name="mode === 'read' ? 'note' : 'book'" :size="16" />
            <span>{{ mode === 'read' ? '分镜审阅' : '继续阅读' }}</span>
          </button>
          <button
            type="button"
            class="reader-fullscreen-toggle"
            :aria-label="fullscreen ? '退出全屏阅读' : '全屏沉浸阅读'"
            :aria-pressed="!!fullscreen"
            :title="fullscreen ? '退出全屏（Esc）' : '全屏阅读'"
            @click="emit('toggleFullscreen')"
          >
            <Icon :name="fullscreen ? 'minimize' : 'expand'" :size="16" />
          </button>
          <details ref="menu" class="reader-menu" @keydown.esc.stop.prevent="closeMenu">
            <summary aria-label="阅读设置与保存"><Icon name="settings" :size="18" /></summary>
            <div class="reader-menu-content">
              <p>{{ hasSamples ? '本话含内置样例或模拟图。' : hasUndrawn ? '本话部分分镜待绘制。' : '当前显示已采用的分镜图。' }}切换版式保留原图与对白。</p>
              <small>{{ saveLabel || '未保存草稿' }}</small>
              <button :disabled="saving" @click="$emit('save')"><Icon name="save" :size="15" />{{ saving ? '保存中…' : '保存阅读设置' }}</button>
              <button @click="openPngExport"><Icon name="download" :size="15" />导出漫画 PNG / PDF</button>
              <button @click="settings"><Icon name="palette" :size="15" />画风与创作设置</button>
              <button @click="$emit('export')"><Icon name="note" :size="15" />下载 JSON 草稿备份</button>
            </div>
          </details>
        </div>
      </header>

      <Transition name="reader-mode-fade" mode="out-in">
        <ImmersiveReader
          v-if="mode === 'read'"
          key="mode-read"
          ref="readerRef"
          :draft="draft"
          :start-panel-id="currentPanelId"
          @progress="currentPanelId = $event"
        />
        <div v-else key="mode-review" class="reader-review-wrap">
          <div class="reader-review-heading">
            <span>分镜审阅 <small>{{ draft.panels.length }} 格 · 含动作和对白</small></span>
            <button @click="mode = 'read'">返回沉浸阅读</button>
          </div>
          <StoryboardReview :draft="draft" :warnings="warnings" @edit="$emit('edit', $event)" />
        </div>
      </Transition>

      <footer v-if="draft.format === 'VERTICAL_STRIP' && mode === 'read'" class="strip-reading-footer">
        <span>向下阅读 <small>{{ position }} / {{ draft.panels.length }}</small></span>
        <span>{{ currentReadingPreset(draft) === 'KR_STRIP' ? '韩漫条漫' : '' }} · 第 01 话</span>
        <button @click="edit">编辑当前格</button>
      </footer>
    </div>

    <!-- Right Inspector Sidebar -->
    <aside class="af-reader-inspector" aria-label="作品信息与导出">
      <button type="button" class="af-inspector-back" @click="edit">
        <Icon name="chevronLeft" :size="15" />
        <span>返回分镜编辑</span>
      </button>

      <div class="af-inspector-head">
        <h2>{{ draft.title || '未命名漫画' }}</h2>
        <div class="af-inspector-badges">
          <span>第 01 话 · {{ draft.panels.length }} 格</span>
          <span>{{ activeStyleName }}</span>
        </div>
      </div>

      <div class="af-inspector-cast">
        <div v-for="(person, idx) in draft.characters" :key="person.id" class="af-inspector-actor">
          <AssetTile :preset="draft.samplePreset" :index="idx * 4" :label="person.name" portrait />
          <div>
            <strong>{{ person.name || '未命名' }}</strong>
            <small>{{ idx === 0 ? '主角' : '伙伴' }}</small>
          </div>
        </div>
      </div>

      <p v-if="draft.storyBrief" class="af-inspector-brief">{{ draft.storyBrief }}</p>

      <div class="af-inspector-actions">
        <button type="button" class="wb-button primary af-full-btn" @click="openPngExport">
          <Icon name="download" :size="15" />
          <span>导出高清 PNG / PDF</span>
        </button>
        <div class="af-inspector-btn-row">
          <button type="button" class="wb-button" :disabled="saving" @click="$emit('save')">
            <Icon name="save" :size="14" />
            <span>{{ saving ? '保存中…' : '保存' }}</span>
          </button>
          <button type="button" class="wb-button" @click="settings">
            <Icon name="palette" :size="14" />
            <span>画风设置</span>
          </button>
        </div>
        <button type="button" class="wb-button af-full-btn" @click="$emit('export')">
          <Icon name="note" :size="14" />
          <span>下载 JSON 草稿备份</span>
        </button>
      </div>

      <div class="af-inspector-cta-card">
        <strong>正在阅读第 {{ String(position).padStart(2, '0') }} 格</strong>
        <p>想微调这一格的镜头、服装或台词？直接切回编辑器修改。</p>
        <button type="button" class="wb-button" @click="edit">
          <span>编辑第 {{ String(position).padStart(2, '0') }} 格</span>
          <Icon name="arrow" :size="14" />
        </button>
      </div>
    </aside>
  </section>
</template>
