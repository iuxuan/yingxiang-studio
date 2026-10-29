<script setup>
import StudioIcon from './StudioIcon.vue';
import { useStudio } from '../composables/useStudio.mjs';
import { styleLabel } from '../lib/data.mjs';
defineProps({ artwork: { type: Object, required: true }, index: { type: Number, default: 0 } });
const { isFavorite, toggleFavorite, openArtwork, useArtwork } = useStudio();
</script>

<template>
  <article class="art-card" :style="{ '--card-delay': `${index * 55}ms` }">
    <div class="art-cover" :style="{ background: artwork.color, '--art-ratio': artwork.ratio.replace(':', '/') }">
      <button class="art-open" :aria-label="`查看${artwork.title}`" @click="openArtwork(artwork.id)"><img :src="artwork.image" :alt="artwork.title" :loading="index < 2 ? 'eager' : 'lazy'" width="1080" height="1440"></button>
      <span class="art-category">{{ artwork.tag }}</span>
      <button :class="['favorite-button', { saved: isFavorite(artwork.id) }]" :aria-label="`${isFavorite(artwork.id) ? '取消收藏' : '收藏'}${artwork.title}`" :aria-pressed="isFavorite(artwork.id)" @click="toggleFavorite(artwork.id)"><StudioIcon name="heart" /></button>
      <div class="art-gradient" />
      <button class="art-create" @click="useArtwork(artwork.id)"><StudioIcon name="sparkles" />以此为灵感<StudioIcon name="arrow" /></button>
      <span class="art-number">{{ (index + 1).toString().padStart(2, '0') }}</span>
    </div>
    <div class="art-info"><button class="art-title" @click="openArtwork(artwork.id)">{{ artwork.title }}</button><div class="art-meta"><span class="mini-mark" aria-hidden="true">✳</span><span>映想精选</span><i />{{ styleLabel(artwork.category) }}<span class="sample-label">示例</span></div></div>
  </article>
</template>
