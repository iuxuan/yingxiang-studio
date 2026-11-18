<script setup lang="ts">
import { styleOptions, type ComicDraft } from '../draft.ts';
import Icon from './WorkbenchIcon.vue';
import StoryboardPlanner from './StoryboardPlanner.vue';
import ReadingSettings from './ReadingSettings.vue';
defineProps<{ draft: ComicDraft }>();
const emit = defineEmits<{ next: []; planned: [panelId: string] }>();
</script>
<template>
  <section class="story-editor"><header class="editor-section-header"><div><span class="section-kicker">CONCEPT / OUTLINE</span><h1>故事构想 <span>从一个想法开始</span></h1></div><Icon name="note" :size="22" /></header><div class="story-editor-scroll"><div class="section-heading"><h2>讲一个怎样的故事？</h2><span>第 01 话 · 八格短篇</span></div><label>作品名字<input v-model="draft.title" maxlength="80" placeholder="为你的故事起一个名字"></label><label>故事梗概<textarea v-model="draft.storyBrief" rows="5" maxlength="1200" placeholder="谁，在什么地方，经历了什么变化？" /><small class="input-count">{{ draft.storyBrief.length }} / 1200</small></label><StoryboardPlanner :draft="draft" @planned="emit('planned', $event)" /><div class="outline-beats"><div v-for="(n, i) in [0, 4, 7]" :key="n"><span>{{ ['起', '转', '落'][i] }}</span><strong>{{ draft.panels[n]!.narrative || '待补充' }}</strong><p>{{ draft.panels[n]!.action }}</p></div></div><p class="quiet-note">也可以在分镜页手动编写和调整情节。</p><div class="section-heading section-divider"><h2>画面与阅读方式</h2><span>独立设置</span></div><fieldset class="wb-style-options"><legend>画风偏好</legend><label v-for="style in styleOptions" :key="style.id" :class="{ selected: draft.stylePreset === style.id }"><input v-model="draft.stylePreset" type="radio" name="style" :value="style.id"><strong>{{ style.name }}</strong><small>{{ style.note }}</small></label></fieldset><ReadingSettings :draft="draft" /><p class="quiet-note">所选画风会用于下一次单格生成。预设样例和已采用的图片可继续查看，需要重绘时请到分镜页生成。</p></div><footer class="editor-bottom-bar"><span>先讲好故事，再为它找到主角。</span><button class="wb-button primary" @click="emit('next')">角色设定 <Icon name="arrow" :size="15" /></button></footer></section>
</template>
