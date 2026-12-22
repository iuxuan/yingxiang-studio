<script setup lang="ts">
import { NO_SAMPLE_SKETCH, shotOptions, type ComicDraft, type Panel } from '../draft.ts';
import LetteringEditor from './LetteringEditor.vue';
import { usesCells } from '../lettering.ts';
import ComicReadingPanel from './ComicReadingPanel.vue';
import DialogueEditor from './DialogueEditor.vue';
import PanelGeneration from './PanelGeneration.vue';
import Icon from './WorkbenchIcon.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel; index: number }>();
const emit = defineEmits<{
  cast: [id: string, event: Event];
  reorder: [offset: -1 | 1];
  selectPanel: [id: string];
  reader: [];
}>();

function previewCaption(panel: Panel) {
  if (panel.generatedImage) {
    return { mock: '已采用 · 演示图', ark: '已采用 · 生成图', upload: '已采用 · 上传图' }[panel.generatedImage.source];
  }
  return panel.sketchIndex === NO_SAMPLE_SKETCH ? '待绘制分镜 · 文字排版实时预览' : '内置样例图 · 非当前文稿的生成结果';
}

function goNeighbor(offset: -1 | 1) {
  const target = props.draft.panels[props.index + offset];
  if (target) emit('selectPanel', target.id);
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
        <div class="panel-step-nav" role="group" aria-label="前后切换分镜">
          <button
            type="button"
            class="square-button"
            :disabled="index === 0"
            aria-label="切换到上一格"
            title="上一格"
            @click="goNeighbor(-1)"
          >
            <Icon name="chevronLeft" :size="15" />
          </button>
          <span class="panel-step-counter">{{ index + 1 }} / {{ draft.panels.length }}</span>
          <button
            type="button"
            class="square-button"
            :disabled="index >= draft.panels.length - 1"
            aria-label="切换到下一格"
            title="下一格"
            @click="goNeighbor(1)"
          >
            <Icon name="chevron" :size="15" />
          </button>
        </div>
        <button class="square-button" :disabled="index === 0" aria-label="上移当前分镜" title="上移顺序" @click="emit('reorder', -1)">
          <Icon name="up" :size="15" />
        </button>
        <button class="square-button" :disabled="index === 7" aria-label="下移当前分镜" title="下移顺序" @click="emit('reorder', 1)">
          <Icon name="arrowDown" :size="15" />
        </button>
      </div>
    </header>

    <div class="storyboard-editor-scroll">
      <div class="script-preview-pane">
        <div class="script-preview">
          <LetteringEditor v-if="panel.letteringPlacement === 'BALLOON' || usesCells(draft)"
            :key="panel.id" :draft="draft" :panel="panel" />
          <ComicReadingPanel v-else :draft="draft" :panel="panel" show-fallback-notice />
          <span class="script-preview-caption">{{ previewCaption(panel) }}</span>
        </div>
      </div>

      <div class="script-form-pane">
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
          <details class="script-disclosure full-field" :open="!!panel.continuity.trim()">
            <summary>连续性提醒（选填）</summary>
            <div class="script-disclosure-body">
              <textarea v-model="panel.continuity" rows="2" maxlength="1000" placeholder="记录与前后格衔接的站位、光线或服装细节" />
            </div>
          </details>
        </div>
      </div>
    </div>

    <footer class="editor-bottom-bar">
      <button v-if="index < draft.panels.length - 1" type="button" class="wb-button" @click="goNeighbor(1)">
        <span>下一格（0{{ index + 2 }}）</span>
      </button>
      <button class="wb-button primary" @click="emit('reader')">
        <span>进入阅读预览</span>
        <Icon name="arrow" :size="15" />
      </button>
    </footer>
  </section>
</template>
