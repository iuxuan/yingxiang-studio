<script setup>
import { onBeforeUnmount, ref, watch } from 'vue';
import StudioIcon from './StudioIcon.vue';
import { styleLabel } from '../lib/data.mjs';
import { useStudio } from '../composables/useStudio.mjs';
const { state, selectedArtwork, closeModal, useArtwork, navigate, isFavorite, toggleFavorite, copyPrompt, downloadArtwork } = useStudio();
const dialog = ref(null);
watch(() => state.modal, modal => {
  if (!dialog.value) return;
  if (modal && !dialog.value.open) dialog.value.showModal();
  else if (!modal && dialog.value.open) dialog.value.close();
  document.body.classList.toggle('dialog-active', Boolean(modal));
}, { flush: 'post' });
function backdropClick(event) {
  if (event.target !== dialog.value) return;
  const rect = dialog.value.getBoundingClientRect();
  if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) closeModal();
}
function start() { closeModal(); navigate('create'); }
onBeforeUnmount(() => document.body.classList.remove('dialog-active'));
</script>

<template>
  <dialog ref="dialog" class="studio-dialog" aria-labelledby="modal-title" @close="closeModal" @click="backdropClick">
    <div v-if="state.modal === 'artwork' && selectedArtwork" class="artwork-dialog"><div class="dialog-artwork"><img :src="selectedArtwork.image" :alt="selectedArtwork.title"><span class="dialog-image-caption"><StudioIcon name="sparkles" />映想精选 · AI 示例作品</span></div><div class="dialog-copy"><div class="dialog-topline"><span class="micro-label">A LITTLE INSPIRATION</span><button class="icon-button close-dialog" aria-label="关闭作品详情" @click="closeModal"><StudioIcon name="close" /></button></div><span class="dialog-category">{{ styleLabel(selectedArtwork.category) }}<i />{{ selectedArtwork.ratio }}</span><h2 id="modal-title">{{ selectedArtwork.title }}</h2><p class="dialog-subtitle">每一个画面，都从一个想法开始。</p><div class="dialog-prompt"><div><span><StudioIcon name="sparkles" />画面描述</span><button class="icon-button" aria-label="复制画面描述" @click="copyPrompt(selectedArtwork)"><StudioIcon name="copy" /></button></div><p>{{ selectedArtwork.prompt }}</p></div><div class="dialog-disclaimer"><StudioIcon name="help" /><p>这是一幅预先制作的示例作品。你可以复用描述、收藏灵感，或下载原图。</p></div><div class="dialog-actions"><button class="button button-primary" :disabled="state.busy" @click="useArtwork(selectedArtwork.id)"><StudioIcon name="sparkles" />以此为灵感，开始创作<StudioIcon name="diagonal" /></button><div><button :class="['button button-outline', { saved: isFavorite(selectedArtwork.id) }]" :aria-pressed="isFavorite(selectedArtwork.id)" @click="toggleFavorite(selectedArtwork.id)"><StudioIcon name="heart" />{{ isFavorite(selectedArtwork.id) ? '已收藏' : '收藏灵感' }}</button><button class="button button-outline" @click="downloadArtwork(selectedArtwork)"><StudioIcon name="download" />下载原图</button></div></div></div></div>
    <div v-else-if="state.modal === 'help'" class="help-dialog"><div class="dialog-topline"><span class="micro-label">WELCOME TO YINGXIANG</span><button class="icon-button close-dialog" aria-label="关闭使用指南" @click="closeModal"><StudioIcon name="close" /></button></div><img src="/assets/favicon.svg" width="50" height="50" alt=""><h2 id="modal-title">想象力，<br>是你的创作起点。</h2><p class="help-intro">欢迎来到映想。用一点好奇心，开始一段关于画面的探索。</p><ol class="help-steps"><li><span>01</span><div><strong>发现喜欢的画面</strong><p>浏览风格与精选作品，把心动的灵感放进收藏。</p></div></li><li><span>02</span><div><strong>写下自己的想法</strong><p>复用描述或自由输入，选择风格、画幅与预览张数。</p></div></li><li><span>03</span><div><strong>留住创作的轨迹</strong><p>查看示例预览、下载原图，下次还能从记录继续。</p></div></li></ol><div class="help-notice"><StudioIcon name="help" /><p>当前是示例模式，展示预设图片，不会根据你的描述生成新图片。收藏和记录仅保存在当前浏览器，尚不支持跨设备同步。</p></div><button class="button button-primary" @click="start">开始我的创作<StudioIcon name="arrow" /></button></div>
  </dialog>
</template>
