<script setup lang="ts">
import { panelArtIndex } from '../draft.ts';
import { computed } from 'vue';
import type { ComicDraft, Panel } from '../draft.ts';
import AssetTile from './AssetTile.vue';
const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const lines = computed(() => props.panel.dialogues.filter(line => line.text.trim()));
const lengthy = computed(() => lines.value.reduce((total, line) => total + line.text.length, 0) > 80);
function speaker(id: string | null) { return props.draft.characters.find(person => person.id === id)?.name || '旁白'; }
</script>

<template>
  <figure class="comic-reading-panel" :class="{ 'lengthy-lettering': lengthy }" :aria-label="panel.narrative || '漫画分镜'">
    <div class="comic-art">
      <AssetTile :preset="draft.samplePreset" :generated="panel.generatedImage" :index="panelArtIndex(panel)"
        :label="`${panel.narrative || '分镜'} · 内置样例`" fit />
    </div>
    <figcaption v-if="lines.length" class="comic-lettering">
      <div v-for="line in lines" :key="line.id" class="comic-balloon"
        :class="{ narration: line.kind === 'NARRATION', thought: line.kind === 'THOUGHT' }">
        <span class="comic-speaker">{{ speaker(line.speakerId) }}</span>
        <p>{{ line.text }}</p>
      </div>
    </figcaption>
  </figure>
</template>
