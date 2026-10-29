<script setup>
import StudioIcon from '../components/StudioIcon.vue';
import { getArtwork, styleLabel } from '../lib/data.mjs';
import { useStudio } from '../composables/useStudio.mjs';
const { state, workspace, visibleHistory, navigate, restoreRecord, removeRecord } = useStudio();
const date = value => new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(value));
</script>

<template>
  <div class="history-view view-enter"><div class="view-heading"><div><span class="eyebrow">THE JOURNEY OF YOUR IDEAS</span><h1>每一步灵感，<span>都有迹可循。</span></h1><p>留住创作中的每个念头，下次可以从这里继续。</p></div><button class="button button-dark" @click="navigate('create')"><StudioIcon name="plus" />新的创作</button></div>
    <div class="history-summary"><span><StudioIcon name="clock" />{{ workspace.history.length }} 条创作记录</span><span>仅保存在当前浏览器</span></div>
    <div v-if="visibleHistory.length" class="history-grid"><article v-for="record in visibleHistory" :key="record.id" class="history-card"><button class="history-cover" :aria-label="`查看 ${date(record.createdAt)} 的创作预览`" @click="restoreRecord(record, true)"><img :src="getArtwork(record.imageIds[0]).image" alt="本次记录的预设示例" loading="lazy"><span class="history-sample-label">示例预览</span><span class="history-image-count"><StudioIcon name="image" />{{ record.imageIds.length }}</span></button><div class="history-card-content"><div class="history-date"><span><StudioIcon name="clock" />{{ date(record.createdAt) }}</span><button class="icon-button" aria-label="移除这条创作记录" title="移除记录，可撤销" @click="removeRecord(record.id)"><StudioIcon name="trash" /></button></div><h2>{{ record.prompt }}</h2><div class="history-tags"><span>{{ styleLabel(record.style) }}</span><span>{{ record.ratio }}</span><span>{{ record.imageIds.length }} 张示例</span></div><p class="history-disclaimer">输入描述与预设示例画面可能不同。</p><div class="history-actions"><button class="button button-outline" @click="restoreRecord(record)"><StudioIcon name="refresh" />复用设置</button><button class="text-button" @click="restoreRecord(record, true)">查看预览<StudioIcon name="arrow" /></button></div></div></article></div>
    <div v-else class="empty-state history-empty"><span class="empty-icon"><StudioIcon :name="state.query ? 'search' : 'image'" /></span><span class="eyebrow">THE FIRST PAGE IS YOURS TO WRITE</span><h2>{{ state.query ? '还没有找到这段灵感' : '你的创作故事，正要开始。' }}</h2><p>{{ state.query ? '换一个关键词，再找找看。' : '完成一次示例预览，画面描述与设置就会记录在这里。' }}</p><button class="button button-primary" @click="state.query ? state.query = '' : navigate('create')">{{ state.query ? '查看全部记录' : '开始第一幅创作' }}<StudioIcon name="arrow" /></button></div>
  </div>
</template>
