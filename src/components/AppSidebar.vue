<script setup>
import StudioIcon from './StudioIcon.vue';
import { useStudio } from '../composables/useStudio.mjs';
const { state, workspace, navigate } = useStudio();
const navItems = [
  { page: 'explore', icon: 'compass', label: '发现灵感' },
  { page: 'create', icon: 'sparkles', label: '创作工作台' },
  { page: 'history', icon: 'grid', label: '创作记录' },
  { page: 'favorites', icon: 'heart', label: '我的收藏' },
];
</script>

<template>
  <aside class="sidebar" aria-label="主导航">
    <a class="brand" href="#explore" aria-label="映想首页" @click.prevent="navigate('explore')">
      <img src="/assets/favicon.svg" alt="" width="40" height="40">
      <span class="brand-name">映想<span class="brand-caption">IMAGINATION STUDIO</span></span>
    </a>
    <button class="button button-primary new-creation" aria-label="开启创作" title="开启创作" @click="navigate('create')"><StudioIcon name="plus" /><span>开启新的创作</span><kbd>↗</kbd></button>
    <nav class="primary-nav">
      <template v-for="(item, index) in navItems" :key="item.page">
        <p v-if="index === 2" class="nav-caption">我的灵感空间 <span>PERSONAL</span></p>
        <button :class="['nav-link', { active: state.page === item.page }]" :aria-label="item.label" :title="item.label" :aria-current="state.page === item.page ? 'page' : undefined" @click="navigate(item.page)">
          <StudioIcon :name="item.icon" /><span>{{ item.label }}</span>
          <small v-if="item.page === 'history'">{{ workspace.history.length.toString().padStart(2, '0') }}</small>
          <small v-else-if="item.page === 'favorites'">{{ workspace.favorites.length.toString().padStart(2, '0') }}</small>
          <i v-else-if="state.page === item.page" class="active-dot" />
        </button>
      </template>
    </nav>
    <div class="sidebar-bottom">
      <div class="studio-note"><span class="note-star" aria-hidden="true">✳</span><span class="micro-label">A LITTLE REMINDER</span><p>好想法，<br>值得被看见。</p><span class="note-caption">给想象力一点自由。</span></div>
      <button class="help-link" aria-label="使用指南" @click="state.modal = 'help'"><StudioIcon name="help" /><span>使用指南</span><StudioIcon name="diagonal" /></button>
      <div class="sidebar-signature"><span>YINGXIANG STUDIO</span><span>EST. 2026</span></div>
    </div>
  </aside>
</template>
