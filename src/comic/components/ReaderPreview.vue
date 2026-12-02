<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { NO_SAMPLE_SKETCH, type ComicDraft } from '../draft.ts';
import { currentReadingPreset, readingPresets, applyReadingPreset, type ReadingPreset } from '../reading.ts';
import ImmersiveReader from './ImmersiveReader.vue';
import StoryboardReview from './StoryboardReview.vue';
import Icon from './WorkbenchIcon.vue';
import '../reader.css';
const props = defineProps<{ draft: ComicDraft; warnings: string[]; saving?: boolean; saveLabel?: string }>();
const emit = defineEmits<{ edit: [id: string]; settings: []; export: []; exportPng: [preset: ReadingPreset]; save: [] }>();
const mode = ref<'read' | 'review'>('read');
const currentPanelId = ref(props.draft.panels[0]?.id || '');
const hasSamples = computed(() => props.draft.panels.some(panel => panel.generatedImage?.source === 'mock' || (!panel.generatedImage && panel.sketchIndex !== NO_SAMPLE_SKETCH)));
const hasUndrawn = computed(() => props.draft.panels.some(panel => !panel.generatedImage && panel.sketchIndex === NO_SAMPLE_SKETCH));
const position = computed(() => Math.max(1, props.draft.panels.findIndex(panel => panel.id === currentPanelId.value) + 1));
const menu = ref<HTMLDetailsElement | null>(null);
watch(() => props.draft.id, () => { currentPanelId.value = props.draft.panels[0]?.id || ''; });
function changePreset(preset: ReadingPreset) { applyReadingPreset(props.draft, preset); }
function edit() { emit('edit', currentPanelId.value || props.draft.panels[0]!.id); }
function settings() { if (menu.value) menu.value.open = false; emit('settings'); }
function openPngExport() { if (menu.value) menu.value.open = false; emit('exportPng', currentReadingPreset(props.draft)); }
function dismissMenu(event: PointerEvent) { if (menu.value?.open && event.target instanceof Node && !menu.value.contains(event.target)) menu.value.open = false; }
function closeMenu() { if (menu.value) menu.value.open = false; menu.value?.querySelector('summary')?.focus(); }
onMounted(() => document.addEventListener('pointerdown', dismissMenu));
onBeforeUnmount(() => document.removeEventListener('pointerdown', dismissMenu));
</script>

<template>
  <section class="reading-room reading-experience" aria-label="漫画阅读预览">
    <header class="reader-header">
      <button class="reader-back" aria-label="返回创作" @click="edit"><Icon name="arrow" :size="18" /><span>返回创作</span></button>
      <div class="reader-book-title"><strong>{{ draft.title || '未命名漫画' }}</strong><small>第 01 话 <span class="reader-source-badge">{{ hasSamples ? '含样例图' : hasUndrawn ? '有待绘制分镜' : '生成稿' }}</span></small></div>
      <div class="reader-format-tabs" role="group" aria-label="阅读版式">
        <button v-for="preset in readingPresets" :key="preset.id" :aria-pressed="currentReadingPreset(draft) === preset.id" @click="changePreset(preset.id)">{{ preset.name }}</button>
      </div>
      <div class="reader-header-actions">
        <button type="button" class="reader-export-png" aria-label="导出漫画 PNG" @click="openPngExport"><Icon name="upload" :size="16" /><span>导出 PNG</span></button>
        <button class="reader-review-toggle" :aria-label="mode === 'read' ? '分镜审阅' : '继续阅读'" :aria-pressed="mode === 'review'" @click="mode = mode === 'review' ? 'read' : 'review'"><Icon :name="mode === 'read' ? 'note' : 'book'" :size="17" /><span>{{ mode === 'read' ? '分镜审阅' : '继续阅读' }}</span></button>
        <details ref="menu" class="reader-menu" @keydown.esc.stop.prevent="closeMenu"><summary aria-label="阅读设置与保存"><Icon name="settings" :size="19" /></summary><div class="reader-menu-content"><p>{{ hasSamples ? '本话含内置样例或模拟图。' : hasUndrawn ? '本话部分分镜待绘制。' : '当前显示已采用的分镜图。' }}切换版式保留原图与对白。</p><small>{{ saveLabel || '未保存草稿' }}</small><button :disabled="saving" @click="$emit('save')"><Icon name="save" :size="16" />{{ saving ? '保存中…' : '保存阅读设置' }}</button><button @click="openPngExport"><Icon name="upload" :size="16" />导出漫画 PNG</button><button @click="settings"><Icon name="settings" :size="16" />画风与创作设置</button><button @click="$emit('export')"><Icon name="note" :size="16" />下载 JSON 草稿备份</button></div></details>
      </div>
    </header>
    <ImmersiveReader v-if="mode === 'read'" :draft="draft" :start-panel-id="currentPanelId" @progress="currentPanelId = $event" />
    <template v-else><div class="reader-review-heading"><span>分镜审阅 <small>{{ draft.panels.length }} 格 · 含动作和对白</small></span><button @click="mode = 'read'">返回沉浸阅读</button></div><StoryboardReview :draft="draft" :warnings="warnings" @edit="$emit('edit', $event)" /></template>
    <footer v-if="draft.format === 'VERTICAL_STRIP' && mode === 'read'" class="strip-reading-footer"><span>向下阅读 <small>{{ position }} / {{ draft.panels.length }}</small></span><span>{{ currentReadingPreset(draft) === 'KR_STRIP' ? '韩漫条漫' : '' }} · 第 01 话</span><button @click="edit">编辑当前格</button></footer>
  </section>
</template>
