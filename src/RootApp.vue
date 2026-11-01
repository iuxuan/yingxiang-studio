<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import LegacyStudio from './App.vue';
import ComicStudio from './comic/ComicStudio.vue';
const legacyHashes = ['#explore', '#create', '#history', '#favorites'];
const legacy = ref(legacyHashes.includes(location.hash));
const syncRoute = () => { legacy.value = legacyHashes.includes(location.hash); };
window.addEventListener('hashchange', syncRoute);
onBeforeUnmount(() => window.removeEventListener('hashchange', syncRoute));
</script>
<template>
  <template v-if="legacy"><a class="return-to-comic" href="#comic/characters">← 返回漫画创作</a><LegacyStudio /></template>
  <KeepAlive><ComicStudio v-if="!legacy" /></KeepAlive>
</template>
<style>
.return-to-comic { position: fixed; bottom: 24px; right: 24px; z-index: 40; padding: 12px 18px; border-radius: 30px; background: #242a24; color: white; font-size: 13px; box-shadow: 0 3px 14px #0002; }
</style>
