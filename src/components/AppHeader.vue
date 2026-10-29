<script setup>
import StudioIcon from './StudioIcon.vue';
import { useStudio } from '../composables/useStudio.mjs';
const { state, updateQuery } = useStudio();
const titles = { explore: '发现灵感', create: '创作工作台', history: '创作记录', favorites: '我的收藏' };
</script>

<template>
  <header class="topbar">
    <div class="breadcrumbs"><span>创作空间</span><span class="breadcrumb-divider">/</span><strong>{{ titles[state.page] }}</strong></div>
    <a class="mobile-brand" href="#explore" aria-label="映想首页"><img src="/assets/favicon.svg" width="26" height="26" alt=""><span>映想</span></a>
    <div class="topbar-actions">
      <label class="global-search"><StudioIcon name="search" /><input type="search" :value="state.query" placeholder="搜索画面，发现灵感…" aria-label="搜索灵感作品" @input="updateQuery($event.target.value)" @keydown.esc="updateQuery('')"><span class="search-hint" aria-hidden="true">探索</span></label>
      <button class="mode-indicator" @click="state.modal = 'help'"><i />示例模式<StudioIcon name="help" /></button>
      <span class="header-divider" />
      <button class="profile-button" aria-label="查看当前体验空间" title="当前浏览器中的体验空间" @click="state.modal = 'help'"><span>我</span></button>
    </div>
  </header>
</template>
