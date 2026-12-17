<script setup lang="ts">
import { onBeforeUnmount, onMounted, provide, ref } from 'vue';
import { Toaster } from 'vue-sonner';
import 'vue-sonner/style.css';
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
const viewTransition = ref<'app-enter-studio' | 'app-exit-studio'>('app-enter-studio');

function syncMode() {
  const next = isStudioHash(window.location.hash);
  if (next !== inStudio.value) {
    viewTransition.value = next ? 'app-enter-studio' : 'app-exit-studio';
    inStudio.value = next;
    window.scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior });
  }
}

function enterStudio(seed?: StudioLaunchSeed) {
  const step = seed?.step ?? 'characters';
  if (seed && (seed.storyBrief || seed.stylePreset || seed.readingPreset)) {
    setStudioLaunchSeed({ ...seed, step });
    studioLaunchNonce.value++;
  }
  viewTransition.value = 'app-enter-studio';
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
  <Toaster
    position="top-right"
    :offset="{ top: '82px', right: '18px' }"
    :mobile-offset="{ top: '70px', left: '14px', right: '14px' }"
    :duration="4200"
    :visible-toasts="3"
    close-button
    theme="dark"
    :toast-options="{ class: 'yx-sonner-toast' }"
  />
  <Transition :name="viewTransition" mode="out-in">
    <div v-if="inStudio" key="studio" class="app-view-shell">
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
    </div>
    <LandingPage v-else key="landing" @enter-studio="enterStudio" />
  </Transition>
</template>
