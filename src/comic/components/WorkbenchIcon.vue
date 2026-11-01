<script setup lang="ts">
withDefaults(defineProps<{ name: string; size?: number }>(), { size: 18 });
const paths: Record<string, string> = {
  home: 'M3 10 12 3l9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1Z',
  folder: 'M3 6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Z',
  user: 'M20 21v-2a6 6 0 0 0-6-6h-4a6 6 0 0 0-6 6v2M16 6a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  people: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM17 4a4 4 0 0 1 0 8M22 21v-2a4 4 0 0 0-3-3.9',
  search: 'M21 21l-5-5M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0Z',
  book: 'M12 5v16M12 5Q6 1 2 5v14q5-3 10 2 5-5 10-2V5q-4-4-10 0Z',
  panels: 'M3 3h18v18H3ZM3 11h18M11 3v8M15 11v10',
  layers: 'M12 3 2 8l10 5 10-5ZM2 12l10 5 10-5M2 16l10 5 10-5',
  scene: 'M3 4h18v16H3ZM3 16l6-6 5 5 3-3 4 5M17 8h.01',
  history: 'M3 11a9 9 0 1 1 2.7 7M3 4v7h7M12 7v6l4 2',
  save: 'M4 3h13l4 4v14H3V3ZM7 3v6h10V3M7 21v-8h10v8',
  upload: 'M12 16V3M7 8l5-5 5 5M3 15v6h18v-6',
  help: 'M9 9a3 3 0 0 1 6 0c0 2-3 2-3 4M12 17h.01M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z',
  settings: 'M9 3h6l1 3 3 1 2 5-2 5-3 1-1 3H9l-1-3-3-1-2-5 2-5 3-1ZM16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  chevron: 'M9 5l7 7-7 7', down: 'm5 9 7 7 7-7', plus: 'M12 5v14M5 12h14',
  filter: 'M3 4h18l-7 8v7l-4 2V12Z', check: 'm5 12 4 4L19 6', close: 'm6 6 12 12M6 18 18 6',
  note: 'M4 3h16v18H4ZM8 8h8M8 12h8M8 16h5', arrow: 'M4 12h16m-6-6 6 6-6 6',
  expand: 'M3 9V3h6M15 3h6v6M21 15v6h-6M9 21H3v-6', eye: 'M1 12Q12-5 23 12 12 29 1 12ZM16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
};
</script>
<template><svg :width="size" :height="size" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="wb-icon"><path :d="paths[name] || paths.note" /></svg></template>
