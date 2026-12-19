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
  </fieldset>
</template>
