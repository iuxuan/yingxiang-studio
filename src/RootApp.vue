<script setup lang="ts">
import { onBeforeUnmount, onMounted, provide, ref } from 'vue';
import ComicStudio from './comic/ComicStudio.vue';
import LandingPage from './landing/LandingPage.vue';
import { createAuthClient } from './auth/client.ts';
import { authKey } from './auth/context.ts';
import { isStudioHash, setStudioLaunchSeed, type StudioLaunchSeed } from './landing/handoff.ts';

const auth = createAuthClient();
provide(authKey, auth);
void auth.refresh();

const inStudio = ref(isStudioHash(window.location.hash));
const studioLaunchNonce = ref(0);

function syncMode() {
  inStudio.value = isStudioHash(window.location.hash);
}

function enterStudio(seed?: StudioLaunchSeed) {
  const step = seed?.step ?? 'characters';
  if (seed && (seed.storyBrief || seed.stylePreset || seed.readingPreset)) {
    setStudioLaunchSeed({ ...seed, step });
    studioLaunchNonce.value++;
  }
  const targetHash = `#comic/${step}`;
  if (window.location.hash !== targetHash) {
    window.location.hash = targetHash;
  }
  inStudio.value = true;
  window.scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior });
}

onMounted(() => window.addEventListener('hashchange', syncMode));
onBeforeUnmount(() => window.removeEventListener('hashchange', syncMode));
</script>
<template>
  <template v-if="inStudio">
    <ComicStudio
      v-if="auth.state.ready"
      :key="`${auth.state.user?.id || 'guest'}-${studioLaunchNonce}`"
      :account-id="auth.state.user?.id"
    />
    <div v-else class="session-loading" role="status">
      <img src="/assets/brand/cat-muse-logo.png" alt="">
      <strong>映想漫画</strong>
      <span>正在打开创作空间…</span>
    </div>
  </template>
  <LandingPage v-else @enter-studio="enterStudio" />
</template>
