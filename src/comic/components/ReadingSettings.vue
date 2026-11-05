<script setup lang="ts">
import type { ComicDraft } from '../draft.ts';
import { applyReadingPreset, currentReadingPreset, readingPresets } from '../reading.ts';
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
    <p class="quiet-note">这是推荐版式，适用于任意画风。国漫也可选条漫；切换版式保留原图和对白。</p>
  </fieldset>
</template>
