<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { campusAssets } from '../campusSample.ts';
import { NO_SAMPLE_SKETCH, type ComicDraft, type GeneratedImage } from '../draft.ts';
const props = withDefaults(defineProps<{ index: number; label?: string; portrait?: boolean; preset?: ComicDraft['samplePreset']; generated?: GeneratedImage; fit?: boolean }>(), { label: '预设样例插画', portrait: false, fit: false });
const emit = defineEmits<{ load: [size: { width: number; height: number }] }>();
const position = computed(() => `${(props.index % 4) * 100 / 3}% ${Math.floor(props.index / 4) * 100 / 3}%`);
const clipId = `atlas-${useId()}`;
const atlas = computed(() => props.preset ? `url('${campusAssets[props.preset].atlas}')` : undefined);
const face = computed(() => props.preset === 'campus-club-3d' && props.index === 0 ? campusAssets[props.preset].face : '');
const auth = useAuth();
const failed = ref(false);
const imageEl = ref<HTMLImageElement | null>(null);
const src = computed(() => props.generated && auth.state.user
  ? `/api/panel-images/${auth.state.user.id}/${props.generated.id}` : '');
watch(src, () => { failed.value = false; });
function notifyLoad(target?: EventTarget | null) {
  const img = (target instanceof HTMLImageElement ? target : imageEl.value);
  if (img && img.naturalWidth > 0 && img.naturalHeight > 0) {
    emit('load', { width: img.naturalWidth, height: img.naturalHeight });
  }
}
onMounted(() => {
  if (imageEl.value?.complete) notifyLoad(imageEl.value);
});
</script>
<template>
  <img v-if="src && !failed" ref="imageEl" :src="src" class="asset-tile generated-tile"
    :alt="generated?.source === 'mock' ? '模拟分镜' : '已采用的分镜图'" @load="notifyLoad($event.target)" @error="failed = true">
  <div v-else-if="index === NO_SAMPLE_SKETCH" class="asset-tile blank-tile" role="img"
    :aria-label="generated ? '已采用图片不可用' : '待绘制'">
    {{ generated ? '图片不可用' : '待绘制' }}
  </div>
  <img v-else-if="face" ref="imageEl" :src="face" class="asset-tile generated-tile face-tile" :alt="label" @load="notifyLoad($event.target)">
  <svg v-else-if="fit" viewBox="0 0 1 1" class="asset-tile fitted-atlas" role="img"
    :aria-label="src && failed ? `已采用图片不可用，当前显示${label}` : label">
    <defs><clipPath :id="clipId"><rect width="1" height="1" /></clipPath></defs>
    <g :clip-path="`url(#${clipId})`"><image :href="preset ? campusAssets[preset].atlas : '/assets/comic/demo-atlas.png'" :x="-(index % 4)" :y="-Math.floor(index / 4)" width="4" height="4" /></g>
  </svg>
  <div v-else class="asset-tile" :class="{ 'portrait-tile': portrait }"
    :style="{ backgroundImage: atlas, backgroundPosition: position }" role="img"
    :aria-label="src && failed ? `已采用图片不可用，当前显示${label}` : label" />
</template>

<style scoped>
.asset-tile.blank-tile { display: grid; place-items: center; background: #f0eeeb; color: #55514c; font-size: .875rem; }
.face-tile { object-fit: cover; object-position: 50% 25%; }
</style>
