<script setup>
import AppSidebar from './components/AppSidebar.vue';
import AppHeader from './components/AppHeader.vue';
import StudioModal from './components/StudioModal.vue';
import StudioIcon from './components/StudioIcon.vue';
import ExploreView from './views/ExploreView.vue';
import CreateView from './views/CreateView.vue';
import HistoryView from './views/HistoryView.vue';
import { provideStudio } from './composables/useStudio.mjs';
const { state } = provideStudio();
function focusMain() { document.getElementById('main-content')?.focus(); }
</script>

<template>
  <a class="skip-link" href="#main-content" @click.prevent="focusMain">跳到主要内容</a>
  <AppSidebar />
  <div class="app-shell"><AppHeader /><main id="main-content" tabindex="-1"><ExploreView v-if="state.page === 'explore' || state.page === 'favorites'" /><CreateView v-else-if="state.page === 'create'" /><HistoryView v-else /></main><footer class="page-footer"><span>映想 · 每一个想法，都值得被看见。</span><span>MADE FOR YOUR IMAGINATION<span aria-hidden="true">✳</span></span></footer></div>
  <StudioModal />
  <Transition name="toast"><div v-if="state.toast" :key="state.toast.id" :class="['toast-message', state.toast.tone]" role="status" aria-live="polite"><span class="toast-icon"><StudioIcon :name="state.toast.tone === 'warning' ? 'help' : 'check'" /></span><span>{{ state.toast.message }}</span><button v-if="state.toast.action" @click="state.toast.action.run">{{ state.toast.action.label }}</button></div></Transition>
</template>
