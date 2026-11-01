<script setup lang="ts">
import { computed } from 'vue';
const props = withDefaults(defineProps<{ index: number; label?: string; portrait?: boolean }>(), { label: '预设样例插画', portrait: false });
const position = computed(() => `${(props.index % 4) * 100 / 3}% ${Math.floor(props.index / 4) * 100 / 3}%`);
</script>
<template><div class="asset-tile" :class="{ 'portrait-tile': portrait }" :style="{ backgroundPosition: position }" role="img" :aria-label="label" /></template>
