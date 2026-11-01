<script setup lang="ts">
import { provide } from 'vue';
import ComicStudio from './comic/ComicStudio.vue';
import { createAuthClient } from './auth/client.ts';
import { authKey } from './auth/context.ts';
const auth = createAuthClient();
provide(authKey, auth);
void auth.refresh();
</script>
<template>
  <ComicStudio v-if="auth.state.ready" :key="auth.state.user?.id || 'guest'" :account-id="auth.state.user?.id" />
  <div v-else class="session-loading" role="status"><img src="/assets/brand/cat-muse-logo.png" alt=""><strong>映想漫画</strong><span>正在打开创作空间…</span></div>
</template>
