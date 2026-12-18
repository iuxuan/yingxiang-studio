<script setup lang="ts">
import { NO_SAMPLE_SKETCH, shotOptions, type ComicDraft, type Panel } from '../draft.ts';
import ComicReadingPanel from './ComicReadingPanel.vue';
import DialogueEditor from './DialogueEditor.vue';
import PanelGeneration from './PanelGeneration.vue';
import Icon from './WorkbenchIcon.vue';

defineProps<{ draft: ComicDraft; panel: Panel; index: number }>();
const emit = defineEmits<{ cast: [id: string, event: Event]; reorder: [offset: -1 | 1]; reader: [] }>();

function previewCaption(panel: Panel) {
  if (panel.generatedImage) {
    return { mock: '已采用 · 演示图', ark: '已采用 · 生成图', upload: '已采用 · 上传图' }[panel.generatedImage.source];
  }
  return panel.sketchIndex === NO_SAMPLE_SKETCH ? '待绘制分镜 · 文字排版实时预览' : '内置样例图 · 非当前文稿的生成结果';
}
</script>

<template>
  <section class="storyboard-editor" aria-label="分镜编辑器">
    <header class="editor-section-header">
      <div>
        <h1>第 {{ String(index + 1).padStart(2, '0') }} 格</h1>
        <p class="editor-header-sub">{{ panel.narrative || '分镜脚本编辑' }}</p>
      </div>
      <div class="editor-header-actions">
        <button class="square-button" :disabled="index === 0" aria-label="上移当前分镜" @click="emit('reorder', -1)">
          <Icon name="up" :size="15" />
        </button>
        <button class="square-button" :disabled="index === 7" aria-label="下移当前分镜" @click="emit('reorder', 1)">
          <Icon name="arrowDown" :size="15" />
        </button>
      </div>
    </header>

    <div class="storyboard-editor-scroll">
      <div class="script-preview">
        <ComicReadingPanel :draft="draft" :panel="panel" show-fallback-notice />
        <span class="script-preview-badge">{{ previewCaption(panel) }}</span>
      </div>

      <PanelGeneration :draft="draft" :panel="panel" />

      <div class="script-fields">
        <label class="full-field">叙事目的<input v-model="panel.narrative" maxlength="1000"></label>
        <label>
          景别
          <select v-model="panel.shot">
            <option v-for="shot in shotOptions" :key="shot.id" :value="shot.id">{{ shot.name }}</option>
          </select>
        </label>
        <label>视角<input v-model="panel.angle" maxlength="1000"></label>
        <label class="full-field">主要动作<textarea v-model="panel.action" rows="2" maxlength="1000" /></label>
        <label>场景<input v-model="panel.scene" maxlength="1000"></label>
        <label>情绪<input v-model="panel.emotion" maxlength="1000"></label>
        <fieldset class="script-cast full-field">
          <legend>出场角色</legend>
          <label v-for="character in draft.characters" :key="character.id">
            <input
              type="checkbox"
              :checked="panel.characterIds.includes(character.id)"
              :disabled="panel.characterIds.length === 1 && panel.characterIds.includes(character.id)"
              @change="emit('cast', character.id, $event)"
            >
            {{ character.name || '未命名角色' }}
          </label>
        </fieldset>
        <DialogueEditor :draft="draft" :panel="panel" />
        <label class="full-field">连续性提醒<textarea v-model="panel.continuity" rows="2" maxlength="1000" /></label>
      </div>
    </div>

    <footer class="editor-bottom-bar">
      <button class="wb-button primary" @click="emit('reader')">
        <span>进入阅读预览</span>
        <Icon name="arrow" :size="15" />
      </button>
    </footer>
  </section>
</template>
