<script setup lang="ts">
import type { ComicDraft } from '../draft.ts';
import AssetTile from './AssetTile.vue';
import Icon from './WorkbenchIcon.vue';
const props = defineProps<{ draft: ComicDraft; warnings: string[] }>();
defineEmits<{ edit: [id: string]; settings: []; export: [] }>();
function speakerName(id: string | null) { return props.draft.characters.find(c => c.id === id)?.name || '旁白'; }
</script>
<template>
  <section class="reading-room" aria-label="漫画阅读预览"><header class="reading-toolbar"><div><Icon name="book" /><strong>阅读预览</strong><span>分镜阅读稿 · 8 格</span></div><button class="wb-button" @click="$emit('settings')"><Icon name="settings" :size="15" />版式设置</button></header><div class="reader-scroll"><div class="reader-review-strip"><Icon name="help" :size="16" /><span>{{ warnings.length ? `${warnings.length} 条审阅提醒：${warnings[0]}` : '基础字段齐全。请人工审阅格序与情节衔接；插画不会随文稿自动更新。' }}</span></div><div class="reader-paper" :class="{ 'page-mode': draft.format === 'PAGED', 'right-to-left': draft.direction === 'RIGHT_TO_LEFT' }"><div class="reader-cover"><span>映想漫画 / STORYBOARD EDITION</span><h1>{{ draft.title || '未命名漫画' }}</h1><p>{{ draft.characters.map(c => c.name || '未命名角色').join(' & ') }}</p><small>分镜插画与可编辑文字</small></div><div v-for="page in [draft.panels.slice(0, 4), draft.panels.slice(4)]" :key="page[0]!.id" class="reader-page"><article v-for="panel in page" :key="panel.id" class="reader-panel"><button class="reader-illustration" :aria-label="`返回编辑第 ${draft.panels.indexOf(panel) + 1} 格`" @click="$emit('edit', panel.id)"><AssetTile :generated="panel.generatedImage" :index="8 + panel.sketchIndex" :label="`第 ${draft.panels.indexOf(panel) + 1} 格预设样例插画`" /><span>{{ String(draft.panels.indexOf(panel) + 1).padStart(2, '0') }}</span></button><div class="reader-panel-copy"><p class="reader-action">{{ panel.action || '动作待补充' }}</p><div v-for="dialogue in panel.dialogues.filter(d => d.text.trim())" :key="dialogue.id" class="reader-dialogue"><span>{{ speakerName(dialogue.speakerId) }}</span><p>{{ dialogue.text }}</p></div></div></article></div><p class="reader-end">— 一个小小的故事，也值得被认真记住 —</p></div></div></section>
</template>
