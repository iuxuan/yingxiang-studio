<script setup lang="ts">
import { computed } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { activeCharacterVersion, characterReferenceURL, type Character } from '../draft.ts';
const props = defineProps<{ character: Character; projectId: string; campusLead: boolean }>();
defineEmits<{ configure: [] }>();
const auth = useAuth();
const version = computed(() => activeCharacterVersion(props.character));
const confirmedSheet = computed(() => {
  const account = auth.state.user?.id;
  const image = version.value?.turnaroundImageId;
  return account && image ? characterReferenceURL(account, props.projectId, props.character.id, image) : '';
});
const sheet = computed(() => confirmedSheet.value || (props.campusLead ? '/assets/comic/zhixia-turnaround.jpg' : ''));
const angles = ['正面 · 0°', '左侧 · 90°', '背面 · 180°', '右侧 · 270°'];
</script>

<template>
  <section class="anchor-card" aria-labelledby="character-anchor-title">
    <header>
      <div>
        <span class="anchor-kicker">CHARACTER TURNAROUND</span>
        <h2 id="character-anchor-title">角色锚定 · 全身四视图</h2>
      </div>
      <span class="anchor-status">{{ confirmedSheet ? '已选角色锚定' : sheet ? '内置样例 · 待采用' : '待确认' }}</span>
    </header>
    <figure v-if="sheet" class="anchor-figure">
      <img :src="sheet" :alt="character.name + '的全身四视图，依次为正面、左侧、背面、右侧'">
      <figcaption><span v-for="angle in angles" :key="angle">{{ angle }}</span></figcaption>
    </figure>
    <p v-else class="anchor-empty">上传一张按正面、左侧、背面、右侧排列的全身设定图，再确认角色锚定。</p>
    <div class="anchor-footer">
      <p><strong>默认服装</strong>{{ character.costume || '待填写' }}</p>
      <button class="wb-button" @click="$emit('configure')">设置参考图与服装</button>
    </div>
    <p class="anchor-hint">四视图里的打底服用于对齐身形。确认后可在每格单独填写穿搭。</p>
  </section>
</template>

<style scoped>
.anchor-card { margin: 0 0 16px; padding: 14px; background: #fcf9f6; border: 1px solid #e9dfd5; border-radius: 6px; }
.anchor-card header, .anchor-footer { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 14px; }
.anchor-kicker { color: #786a66; font-size: 11px; letter-spacing: .1em; }
.anchor-card h2 { margin: 2px 0; font-size: 17px; }
.anchor-status { color: #814b2d; background: #f4e8dd; padding: 4px 8px; border-radius: 3px; font-size: 12px; }
.anchor-figure { margin: 10px auto; max-width: 530px; }
.anchor-figure img { display: block; width: 100%; max-height: 270px; object-fit: contain; background: #f1ecf2; border: 1px solid #e8dfe8; border-radius: 4px; }
.anchor-figure figcaption { display: grid; grid-template-columns: repeat(4, 1fr); gap: 3px; text-align: center; font-size: 12px; margin-top: 6px; }
.anchor-footer { margin-top: 10px; }
.anchor-footer p { flex: 1 1 220px; margin: 0; font-size: 13px; }
.anchor-footer strong { margin-right: 8px; }
.anchor-hint, .anchor-empty { margin: 8px 0 0; color: #665c59; font-size: 13px; line-height: 1.45; }
</style>
