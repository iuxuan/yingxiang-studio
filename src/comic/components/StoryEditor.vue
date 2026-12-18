<script setup lang="ts">
import { styleOptions, type ComicDraft } from '../draft.ts';
import Icon from './WorkbenchIcon.vue';
import StoryboardPlanner from './StoryboardPlanner.vue';
import ReadingSettings from './ReadingSettings.vue';

defineProps<{ draft: ComicDraft }>();
const emit = defineEmits<{ next: []; planned: [panelId: string] }>();
</script>

<template>
  <section class="story-editor">
    <header class="editor-section-header">
      <div>
        <h1>故事构想与大纲</h1>
        <p class="editor-header-sub">第 01 话 · {{ draft.panels.length }} 格短篇</p>
      </div>
      <Icon name="note" :size="20" class="editor-header-icon" />
    </header>

    <div class="story-editor-scroll">
      <label>
        作品名字
        <input v-model="draft.title" maxlength="80" placeholder="为你的故事起一个名字">
      </label>

      <label>
        故事梗概
        <textarea v-model="draft.storyBrief" rows="5" maxlength="1200" placeholder="谁，在什么地方，经历了什么变化？" />
        <small class="input-count">{{ draft.storyBrief.length }} / 1200</small>
      </label>

      <StoryboardPlanner :draft="draft" @planned="emit('planned', $event)" />

      <div class="outline-beats">
        <div v-for="(n, i) in [0, 4, 7]" :key="n">
          <span>{{ ['起', '转', '落'][i] }}</span>
          <strong>{{ draft.panels[n]!.narrative || '待补充' }}</strong>
          <p>{{ draft.panels[n]!.action }}</p>
        </div>
      </div>

      <div class="section-heading section-divider">
        <h2>画风与阅读方式</h2>
      </div>
      <fieldset class="wb-style-options">
        <legend>画风偏好</legend>
        <label v-for="style in styleOptions" :key="style.id" :class="{ selected: draft.stylePreset === style.id }">
          <input v-model="draft.stylePreset" type="radio" name="style" :value="style.id">
          <strong>{{ style.name }}</strong>
          <small>{{ style.note }}</small>
        </label>
      </fieldset>

      <ReadingSettings :draft="draft" />
    </div>

    <footer class="editor-bottom-bar">
      <button class="wb-button primary" @click="emit('next')">
        <span>下一步：角色设定</span>
        <Icon name="arrow" :size="15" />
      </button>
    </footer>
  </section>
</template>
