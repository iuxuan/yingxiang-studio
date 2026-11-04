<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import type { GeneratedImage } from '../draft.ts';
const props = withDefaults(defineProps<{ index: number; label?: string; portrait?: boolean; campus?: boolean; generated?: GeneratedImage }>(), { label: '预设样例插画', portrait: false });
const position = computed(() => `${(props.index % 4) * 100 / 3}% ${Math.floor(props.index / 4) * 100 / 3}%`);
const auth = useAuth();
const failed = ref(false);
const src = computed(() => props.generated && auth.state.user
  ? `/api/panel-images/${auth.state.user.id}/${props.generated.id}` : '');
watch(src, () => { failed.value = false; });
</script>
<template><img v-if="src && !failed" :src="src" class="asset-tile generated-tile" :alt="generated?.source === 'mock' ? '模拟分镜' : '已采用的分镜图'" @error="failed = true"><div v-else class="asset-tile" :class="{ 'portrait-tile': portrait, 'campus-tile': campus }" :style="{ backgroundPosition: position }" role="img" :aria-label="src && failed ? `已采用图片不可用，当前显示${label}` : label" /></template>
