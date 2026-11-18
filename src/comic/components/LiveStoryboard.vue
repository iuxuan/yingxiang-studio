<script setup lang="ts">
import { panelArtIndex } from '../draft.ts';
import { computed, ref, watch } from 'vue';
import { shotOptions, type ComicDraft } from '../draft.ts';
import AssetTile from './AssetTile.vue';
import Icon from './WorkbenchIcon.vue';
const props = defineProps<{ draft: ComicDraft; characterId: string; mode: 'panels' | 'scenes' }>();
const emit = defineEmits<{ select: [id: string]; mode: [mode: 'panels' | 'scenes']; settings: []; reader: [] }>();
const relatedOnly = ref(false);
const sceneFilter = ref('all');
function sceneName(scene: string) { const name = scene.trim(); return name.startsWith('玄关') ? '玄关' : name.startsWith('客厅') ? '客厅' : name.split(/[，,]/)[0] || '未命名场景'; }
const scenes = computed(() => [...new Set(props.draft.panels.map(p => sceneName(p.scene)))]);
watch(scenes, value => { if (sceneFilter.value !== 'all' && !value.includes(sceneFilter.value)) sceneFilter.value = 'all'; });
const related = computed(() => props.draft.panels.filter(p => p.characterIds.includes(props.characterId)).length);
const panels = computed(() => props.draft.panels.filter(p => (!relatedOnly.value || p.characterIds.includes(props.characterId)) && (sceneFilter.value === 'all' || sceneName(p.scene) === sceneFilter.value)));
const filled = computed(() => props.draft.panels.filter(p => p.action.trim() && p.scene.trim() && p.narrative.trim()).length);
</script>
<template>
  <aside class="live-storyboard" aria-label="分镜与场景预览">
    <header class="preview-pane-tabs"><button :class="{ active: mode === 'panels' }" :aria-pressed="mode === 'panels'" @click="emit('mode', 'panels')">分镜与场景进程</button><button :class="{ active: mode === 'scenes' }" :aria-pressed="mode === 'scenes'" @click="emit('mode', 'scenes')">场景索引 <span>({{ scenes.length }})</span></button><button class="square-button" aria-label="进入阅读预览" @click="emit('reader')"><Icon name="expand" :size="16" /></button></header>
    <div class="preview-pane-toolbar"><div class="chapter-select"><Icon name="book" :size="15" /><strong>第 01 话</strong><span>{{ draft.title || '未命名漫画' }}</span></div><select v-model="sceneFilter" aria-label="筛选场景"><option value="all">全部场景</option><option v-for="scene in scenes" :key="scene" :value="scene">{{ scene }}</option></select></div>
    <div class="preview-layout-toolbar"><h2>{{ mode === 'panels' ? '八格分镜（草稿）' : '场景与连续性' }}</h2><div><button :class="{ chosen: !relatedOnly }" @click="relatedOnly = false">全部 8 格</button><button :class="{ chosen: relatedOnly }" @click="relatedOnly = true">角色相关 {{ related }}</button></div><button class="square-button" aria-label="阅读版式设置" @click="emit('settings')"><Icon name="settings" :size="15" /></button></div>
    <div class="preview-pane-scroll">
      <template v-if="mode === 'panels'"><p class="preview-art-note"><span class="orange-dot" />分镜插画 · 修改文稿后可按需生成</p><button v-for="panel in panels" :key="panel.id" class="storyboard-preview-card" :aria-label="`编辑第 ${draft.panels.indexOf(panel) + 1} 格：${panel.narrative}`" @click="emit('select', panel.id)"><div class="storyboard-thumbnail" :class="{ 'align-top': [0, 3].includes(panel.sketchIndex) }"><AssetTile :preset="draft.samplePreset" :generated="panel.generatedImage" :index="panelArtIndex(panel)" :label="`第 ${draft.panels.indexOf(panel) + 1} 格内置样例图`" /><span class="panel-number-badge">{{ String(draft.panels.indexOf(panel) + 1).padStart(2, '0') }}</span></div><div class="storyboard-card-copy"><h3>{{ panel.narrative || '叙事目的待填写' }}</h3><p><Icon name="scene" :size="12" /><span>{{ panel.scene ? `${panel.scene}。` : '' }}{{ panel.action || '主要动作待填写' }}</span></p><p class="preview-dialogue"><Icon name="note" :size="12" /><span>{{ panel.dialogues.map(d => d.text).filter(Boolean).join(' / ') || '无对白' }}</span></p><div class="shot-meta"><span>{{ shotOptions.find(s => s.id === panel.shot)?.name }}</span><span>{{ panel.emotion || '情绪未填写' }}</span></div></div></button><p v-if="!panels.length" class="empty-state">当前条件下没有分镜。可以切回“全部 8 格”或选择其他场景。</p></template>
      <template v-else><div v-for="scene in scenes.filter(s => sceneFilter === 'all' || sceneFilter === s)" :key="scene" class="scene-index-card"><header><Icon name="scene" /><h3>{{ scene }}</h3><span>{{ draft.panels.filter(p => sceneName(p.scene) === scene).length }} 格</span></header><div class="scene-panel-buttons"><button v-for="panel in draft.panels.filter(p => sceneName(p.scene) === scene && (!relatedOnly || p.characterIds.includes(characterId)))" :key="panel.id" @click="emit('select', panel.id)"><AssetTile :preset="draft.samplePreset" :generated="panel.generatedImage" :index="panelArtIndex(panel)" :label="panel.scene" /><span>{{ String(draft.panels.indexOf(panel) + 1).padStart(2, '0') }} · {{ panel.continuity || '连续性待补充' }}</span></button></div></div></template>
    </div>
    <footer class="preview-pane-footer"><div><span>分镜内容 <strong>{{ filled }} / 8 格已填写</strong></span><div class="draft-progress"><i :style="{ width: `${filled / 8 * 100}%` }" /></div></div><button class="wb-button" @click="emit('reader')">阅读预览 <Icon name="arrow" :size="15" /></button></footer>
  </aside>
</template>
