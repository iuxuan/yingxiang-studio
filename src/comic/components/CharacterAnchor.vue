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
const views = computed(() => (auth.state.user && version.value?.frontImageId
  ? referenceViews.map(view => ({ name: view.name, url: characterReferenceURL(auth.state.user!.id, props.projectId, props.character.id, version.value![view.field]!) }))
  : []));
</script>

<template>
  <section class="anchor-card" aria-labelledby="character-anchor-title">
    <header class="anchor-head">
      <div>
        <h2 id="character-anchor-title">全身四视图参考</h2>
      </div>
      <div class="anchor-head-right">
        <span class="anchor-status">{{ views.length ? '已确认单人四视图' : confirmedSheet ? '已选角色锚定' : sheet ? '内置样例' : '待上传' }}</span>
        <button class="wb-button anchor-config-btn" @click="$emit('configure')">设置参考图与服装</button>
      </div>
    </header>

    <div v-if="views.length" class="anchor-views">
      <figure v-for="view in views" :key="view.name">
        <img :src="view.url" :alt="character.name + '的' + view.name + '单人锚定'">
        <figcaption>{{ view.name }}</figcaption>
      </figure>
    </div>
    <figure v-else-if="sheet" class="anchor-figure">
      <img :src="sheet" :alt="character.name + '的全身四视图，依次为正面、左侧、背面、右侧'">
      <figcaption>正面 · 左侧 · 背面 · 右侧</figcaption>
    </figure>
    <p v-else class="anchor-empty">上传包含正面、左侧、背面、右侧的全身参考图，即可在后续分镜中锁定人物外形。</p>

    <div class="anchor-footer">
      <p><strong>默认服装</strong><span>{{ character.costume || '待填写' }}</span></p>
    </div>
  </section>
</template>

<style scoped>
.anchor-card { margin: 0 0 20px; padding: 16px 18px; background: #f8fafc; border: 1px solid #e5e7eb; border-radius: 14px; }
.anchor-head { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px 14px; }
.anchor-card h2 { margin: 0; font-size: 15px; font-weight: 700; color: #0f172a; }
.anchor-head-right { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.anchor-status { color: #c2410c; background: #fff1e8; border: 1px solid #fed7aa; padding: 3px 9px; border-radius: 999px; font-size: 12px; font-weight: 600; }
.anchor-config-btn { min-height: 32px !important; padding: 5px 12px !important; font-size: 13px !important; }
.anchor-figure { margin: 14px 0 12px; }
.anchor-figure img { display: block; width: 100%; max-height: 320px; object-fit: contain; background: #ffffff; border: 1px solid #e5e7eb; border-radius: 10px; }
.anchor-figure figcaption { text-align: center; font-size: 12px; color: #64748b; margin-top: 8px; }
.anchor-views { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; margin: 14px 0 12px; }
.anchor-views figure { margin: 0; text-align: center; }
.anchor-views img { width: 100%; height: 210px; object-fit: contain; background: #ffffff; border: 1px solid #e5e7eb; border-radius: 10px; }
.anchor-views figcaption { font-size: 12px; color: #64748b; margin-top: 6px; }
@media (max-width: 520px) { .anchor-views { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
.anchor-footer p { margin: 0; font-size: 13px; color: #475569; line-height: 1.6; }
.anchor-footer strong { color: #0f172a; margin-right: 8px; font-weight: 600; }
.anchor-empty { margin: 12px 0; color: #64748b; font-size: 13.5px; line-height: 1.6; }
</style>
