<script setup lang="ts">
import type { ComicDraft } from '../draft.ts';
import { applyReadingPreset, currentReadingPreset, readingPresets } from '../reading.ts';
import { defaultTemplates, pageTemplates, remainingCells, replacePageTemplate, templatePolygons, type PageTemplateId } from '../pageTemplates.ts';

const labels: Record<PageTemplateId, string> = {
  ONE_FULL: '一格·整页', TWO_STACK: '二格·上下', THREE_OPEN: '三格·上宽', THREE_CLOSE: '三格·下宽',
  FOUR_SLANT: '四格·斜切', FOUR_TALL: '四格·竖长', FIVE_SLANT: '五格·斜切', FIVE_ACTION: '五格·动作',
};
defineProps<{ draft: ComicDraft }>();
</script>

<template>
  <fieldset class="reading-presets">
    <legend>阅读版式</legend>
    <div class="reading-preset-grid">
      <button v-for="preset in readingPresets" :key="preset.id" type="button"
        :class="{ selected: currentReadingPreset(draft) === preset.id }"
        :aria-pressed="currentReadingPreset(draft) === preset.id" @click="applyReadingPreset(draft, preset.id)">
        <span class="preset-diagram" :class="preset.id" aria-hidden="true"><i /><i /><i /></span>
        <strong>{{ preset.name }}</strong><small>{{ preset.note }}</small>
      </button>
    </div>
  </fieldset>

  <fieldset v-if="draft.format === 'PAGED'" class="reading-presets">
    <legend>分格模板</legend>
    <template v-if="draft.pageTemplates">
      <div v-for="(current, index) in draft.pageTemplates" :key="index" role="group" :aria-label="`第 ${index + 1} 页`">
        第 {{ index + 1 }} 页 · {{ labels[current] }}
        <div class="template-options">
          <button v-for="(label, id) in labels" :key="id" type="button" :aria-label="label" :title="label"
            :aria-pressed="current === id" :disabled="pageTemplates[id].length > remainingCells(draft.pageTemplates, index)"
            @click="draft.pageTemplates = replacePageTemplate(draft.pageTemplates, index, id)">
            <svg viewBox="0 0 1200 1700" aria-hidden="true">
              <polygon v-for="(points, i) in templatePolygons(id, draft.direction === 'RIGHT_TO_LEFT')" :key="i"
                :points="points.map(p => [p.x, p.y].join(',')).join(' ')" fill="currentColor" stroke="white" stroke-width="36" />
            </svg>
          </button>
        </div>
      </div>
      <button type="button" class="wb-button" @click="delete draft.pageTemplates">恢复旧版排版</button>
    </template>
    <template v-else>
      <p>当前为旧版排版</p>
      <button type="button" class="wb-button" @click="draft.pageTemplates = [...defaultTemplates]">启用分格模板</button>
    </template>
  </fieldset>
</template>

<style scoped>
.template-options { display: grid; grid-template-columns: repeat(auto-fit, minmax(44px, 1fr)); gap: 6px; margin: 8px 0 16px; }
.template-options button { padding: 5px; border: 1px solid #cbd5e1; border-radius: 8px; background: white; color: #475569; }
.template-options svg { display: block; width: 30px; margin: auto; }
.template-options [aria-pressed=true] { border-color: currentColor; color: #e65413; background: #fff7ed; }
.template-options :disabled { opacity: .28; cursor: not-allowed; }
</style>
