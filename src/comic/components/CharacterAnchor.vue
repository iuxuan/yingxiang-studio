<script setup lang="ts">
import { computed } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { activeCharacterVersion, characterReferenceURL, referenceViews, type Character, type ComicDraft } from '../draft.ts';
import { campusAssets } from '../campusSample.ts';
const props = defineProps<{ character: Character; projectId: string; campusLead?: ComicDraft['samplePreset'] }>();
defineEmits<{ configure: [] }>();
const auth = useAuth();
const version = computed(() => activeCharacterVersion(props.character));
const confirmedSheet = computed(() => {
  const account = auth.state.user?.id;
  const image = version.value?.turnaroundImageId;
  return account && image ? characterReferenceURL(account, props.projectId, props.character.id, image) : '';
});
const sheet = computed(() => confirmedSheet.value || (props.campusLead ? campusAssets[props.campusLead].turnaround : ''));
const views = computed(() => auth.state.user && version.value?.frontImageId
  ? referenceViews.map(view => ({ name: view.name, url: characterReferenceURL(auth.state.user!.id, props.projectId, props.character.id, version.value![view.field]!) })) : []);
</script>

<template>
  <section class="anchor-card" aria-labelledby="character-anchor-title">
    <header>
      <div>
        <span class="anchor-kicker">CHARACTER TURNAROUND</span>
        <h2 id="character-anchor-title">角色锚定 · 全身四视图</h2>
      </div>
      <span class="anchor-status">{{ views.length ? '已确认单人四视图' : confirmedSheet ? '已选角色锚定' : sheet ? '内置样例 · 待采用' : '待确认' }}</span>
    </header>
    <div v-if="views.length" class="anchor-views"><figure v-for="view in views" :key="view.name"><img :src="view.url" :alt="character.name + '的' + view.name + '单人锚定'"><figcaption>{{ view.name }}</figcaption></figure></div>
    <figure v-else-if="sheet" class="anchor-figure">
      <img :src="sheet" :alt="character.name + '的全身四视图，依次为正面、左侧、背面、右侧'">
      <figcaption>正面 · 左侧 · 背面 · 右侧</figcaption>
    </figure>
    <p v-else class="anchor-empty">上传一张按正面、左侧、背面、右侧排列的全身设定图，再确认角色锚定。</p>
    <div class="anchor-footer">
      <p><strong>默认服装</strong>{{ character.costume || '待填写' }}</p>
      <button class="wb-button" @click="$emit('configure')">设置参考图与服装</button>
    </div>
    <p class="anchor-hint">{{ views.length ? '正面用头像与正面图，侧背镜头只用对应单人图，减少方向与设定板文字干扰。' : '四视图用于参考身形和各角度轮廓。' }}确认后可在每格单独填写穿搭。</p>
  </section>
</template>

<style scoped>
.anchor-card { margin: 0 0 16px; padding: 14px; background: #fcf9f6; border: 1px solid #e9dfd5; border-radius: 6px; }
.anchor-card header, .anchor-footer { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 14px; }
.anchor-kicker { color: #786a66; font-size: 11px; letter-spacing: .1em; }
.anchor-card h2 { margin: 2px 0; font-size: 17px; }
.anchor-status { color: #814b2d; background: #f4e8dd; padding: 4px 8px; border-radius: 3px; font-size: 12px; }
.anchor-figure { margin: 10px auto; max-width: 530px; }
.anchor-figure img { display: block; width: 100%; max-height: 340px; object-fit: contain; background: #f1ecf2; border: 1px solid #e8dfe8; border-radius: 4px; }
.anchor-figure figcaption { text-align: center; font-size: 12px; margin-top: 6px; }
.anchor-views { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:8px; margin:12px 0; }
.anchor-views figure { margin:0; text-align:center; }
.anchor-views img { width:100%; height:220px; object-fit:contain; background:#f1ecf2; border-radius:4px; }
.anchor-views figcaption { font-size:12px; margin-top:5px; }
@media(max-width:500px) { .anchor-views { grid-template-columns:repeat(2,minmax(0,1fr)); } }
.anchor-footer { margin-top: 10px; }
.anchor-footer p { flex: 1 1 220px; margin: 0; font-size: 13px; }
.anchor-footer strong { margin-right: 8px; }
.anchor-hint, .anchor-empty { margin: 8px 0 0; color: #665c59; font-size: 13px; line-height: 1.45; }
</style>
