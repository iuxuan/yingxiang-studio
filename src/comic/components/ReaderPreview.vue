<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ComicDraft } from '../draft.ts';
import { styleOptions } from '../draft.ts';
import { applyReadingPreset, currentReadingPreset, readingPresets, type ReadingPreset } from '../reading.ts';
import ImmersiveReader from './ImmersiveReader.vue';
import StoryboardReview from './StoryboardReview.vue';
import Icon from './WorkbenchIcon.vue';
import '../reader.css';
const props = defineProps<{ draft: ComicDraft; warnings: string[] }>();
defineEmits<{ edit: [id: string]; settings: []; export: [] }>();
const mode = ref<'read' | 'review'>('read');
const expanded = ref(false);
const surface = ref<HTMLElement | null>(null);
watch(expanded, value => { if (value && surface.value instanceof HTMLDialogElement) surface.value.showModal(); }, { flush: 'post' });
const currentPanelId = ref(props.draft.panels[0]?.id || '');
const artStyle = computed(() => styleOptions.find(style => style.id === props.draft.stylePreset)?.name);
const hasSamples = computed(() => props.draft.panels.some(panel => !panel.generatedImage || panel.generatedImage.source === 'mock'));
watch(() => props.draft.id, () => { currentPanelId.value = props.draft.panels[0]?.id || ''; });
function presetChanged(event: Event) { applyReadingPreset(props.draft, (event.target as HTMLSelectElement).value as ReadingPreset); }
</script>

<template>
  <component :is="expanded ? 'dialog' : 'section'" ref="surface" class="reading-room reading-experience" :class="{ 'expanded-reader': expanded }" aria-label="漫画阅读预览" @cancel.prevent="expanded = false">
    <header class="reading-toolbar">
      <div><Icon name="book" /><strong>阅读预览</strong></div>
      <div class="reading-view-tabs" role="group" aria-label="阅读用途">
        <button :aria-pressed="mode === 'read'" @click="mode = 'read'">沉浸阅读</button>
        <button :aria-pressed="mode === 'review'" @click="mode = 'review'">分镜审阅</button>
      </div>
      <button class="reader-expand-button" :aria-label="expanded ? '收起阅读' : '展开阅读'" :aria-pressed="expanded" @click="expanded = !expanded"><Icon :name="expanded ? 'close' : 'expand'" /></button>
    </header>
    <div class="reading-mode-controls">
      <label>版式<select aria-label="阅读预设" :value="currentReadingPreset(draft)" @change="presetChanged"><option v-for="preset in readingPresets" :key="preset.id" :value="preset.id">{{ preset.name }} · {{ preset.note }}</option></select></label>
      <span class="reading-art-label">画风 {{ artStyle }}</span>
      <button @click="$emit('settings')">画面设置</button>
      <button v-if="mode === 'read' && currentPanelId" @click="$emit('edit', currentPanelId)">返回编辑</button>
    </div>
    <p class="reading-source-note">{{ hasSamples ? '含内置样例 / 模拟图' : '已采用生成图' }} · 切换阅读版式会重新排版，保留原图和对白。{{ warnings.length ? `有 ${warnings.length} 条提醒，可在分镜审阅中查看。` : '' }}</p>
    <ImmersiveReader v-if="mode === 'read'" :draft="draft" @progress="currentPanelId = $event" />
    <StoryboardReview v-else :draft="draft" :warnings="warnings" @edit="$emit('edit', $event)" />
  </component>
</template>
