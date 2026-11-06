<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { bodyReferenceImage, buildPanelPrompt, panelReferences, referenceViewFor } from '../panelPrompt.ts';
import { activeCharacterVersion, characterReferenceURL, isUUID, referenceViews, type ComicDraft, type GeneratedImage, type Panel } from '../draft.ts';
import { anchorSignature, panelAnchors } from '../anchors.ts';
import GenerationAnchors from './GenerationAnchors.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const auth = useAuth();
const busy = ref(false);
const error = ref('');
const candidate = ref<GeneratedImage | null>(null);
const imageReady = ref(false);
const mode = ref<'mock' | 'ark' | 'off'>('off');
let active = true;
onBeforeUnmount(() => { active = false; });

const cast = computed(() => props.draft.characters
  .filter(character => props.panel.characterIds.includes(character.id))
  .map(character => ({ character, version: activeCharacterVersion(character) })));
const anchoredCast = computed(() => cast.value.filter(({ version }) => !!version?.turnaroundImageId || !!version?.frontImageId));
const hasViewReferences = computed(() => cast.value.some(({ version }) => !!version?.frontImageId));
const selectedView = computed(() => referenceViewFor(props.panel));
function referenceURL(characterId: string, imageId?: string) {
  return auth.state.user && imageId ? characterReferenceURL(auth.state.user.id, props.draft.id, characterId, imageId) : '';
}
function outfitFor(id: string) {
  return props.panel.outfits?.find(outfit => outfit.characterId === id)?.costume ?? '';
}
function changeOutfit(id: string, event: Event) {
  const value = (event.target as HTMLInputElement).value;
  const outfits = props.panel.outfits ?? [];
  const existing = outfits.find(outfit => outfit.characterId === id);
  if (existing) existing.costume = value;
  else props.panel.outfits = [...outfits, { characterId: id, costume: value }];
}
const references = computed(() => panelReferences(props.draft, props.panel));
const referenceKey = computed(() => JSON.stringify(references.value));
const anchorKey = computed(() => anchorSignature(panelAnchors(props.draft, props.panel)));
const versionLabel = computed(() => cast.value.flatMap(({ character, version }) => version
  ? [`${version.name} v${(character.versions?.indexOf(version) ?? -1) + 1}`]
  : []).join('、'));
const adoptedVersionLabel = computed(() => props.panel.generatedImage?.references?.flatMap(reference => {
  const character = props.draft.characters.find(ch => ch.id === reference.characterId);
  const index = character?.versions?.findIndex(version => version.id === reference.versionId) ?? -1;
  return index >= 0 ? [`${character!.versions![index]!.name} v${index + 1}${reference.view ? ' · ' + referenceViews.find(view => view.id === reference.view)?.name : ''}`] : [];
}).join('、'));

const prompt = computed(() => buildPanelPrompt(props.draft, props.panel));
watch(() => [props.draft.id, props.panel.id, prompt.value, referenceKey.value, anchorKey.value], () => {
  candidate.value = null;
  imageReady.value = false;
});
watch(() => auth.state.user?.id, async account => {
  mode.value = 'off';
  candidate.value = null;
  imageReady.value = false;
  if (!account) return;
  try {
    const result = await auth.api('/api/panel-images', 'GET', undefined, account);
    if (active && auth.state.user?.id === account && ['mock', 'ark'].includes(result?.mode)) mode.value = result.mode;
  } catch { /* Mode is unavailable. */ }
}, { immediate: true });

async function generate() {
  const account = auth.state.user?.id;
  if (!account || mode.value === 'off' || busy.value || !props.panel.action.trim()) return;
  const submittedDraft = props.draft.id;
  const submittedPanel = props.panel.id;
  const submittedPrompt = prompt.value;
  const submittedReferences = referenceKey.value;
  const submittedAnchors = anchorKey.value;
  busy.value = true;
  error.value = '';
  try {
    const result = await auth.api('/api/panel-images', 'POST', {
      prompt: submittedPrompt,
      sketchIndex: props.panel.sketchIndex,
      samplePreset: props.draft.samplePreset,
      projectId: submittedDraft,
      panelId: submittedPanel,
      references: references.value,
      useSavedReferences: cast.value.some(({ character }) => !!character.versions?.length),
      anchors: props.panel.anchorReferences ?? [],
      useSavedAnchors: !!props.draft.anchors?.length,
    }, account, {}, 130000);
    if (!isUUID(result?.id) || !['mock', 'ark'].includes(result.source)
        || JSON.stringify(result.references ?? []) !== submittedReferences
        || !Array.isArray(result.anchors ?? []) || anchorSignature(result.anchors ?? []) !== submittedAnchors) {
      throw new Error('生成服务返回了无法识别的结果。');
    }
    if (!active || auth.state.user?.id !== account) return;
    if (props.draft.id !== submittedDraft || props.panel.id !== submittedPanel || prompt.value !== submittedPrompt || referenceKey.value !== submittedReferences || anchorKey.value !== submittedAnchors) {
      error.value = '生成期间分镜内容已变化，这张候选图未载入。';
      return;
    }
    imageReady.value = false;
    candidate.value = result;
  } catch (reason) {
    if (active) error.value = reason instanceof Error ? reason.message : '生成失败。';
  } finally {
    busy.value = false;
  }
}
function adopt() {
  if (!candidate.value || !imageReady.value) return;
  props.panel.generatedImage = candidate.value;
  candidate.value = null;
  imageReady.value = false;
}
</script>

<template>
  <section class="panel-generation" aria-label="单格生成">
    <div class="section-heading"><h2>单格生成</h2><span>仅处理当前分镜</span></div>
    <label v-if="hasViewReferences" class="panel-outfit">本格参考方向
      <select v-model="panel.referenceView">
        <option :value="undefined">跟随镜头 · {{ referenceViews.find(view => view.id === selectedView)?.name }}</option>
        <option v-for="view in referenceViews" :key="view.id" :value="view.id">{{ view.name }}</option>
      </select>
    </label>
    <div v-for="{ character, version } in cast.filter(item => item.version?.frontImageId)" :key="character.id" class="panel-reference-inputs">
      <figure v-if="selectedView === 'FRONT'"><img :src="referenceURL(character.id, version!.imageId)" :alt="character.name + '的脸部生成参考'"><figcaption>脸部锚定</figcaption></figure>
      <figure><img :src="referenceURL(character.id, bodyReferenceImage(version!, panel))" :alt="character.name + '的本格单人视角参考'"><figcaption>{{ referenceViews.find(view => view.id === selectedView)?.name }} · 单人轮廓</figcaption></figure>
    </div>
    <p v-if="hasViewReferences && selectedView !== 'FRONT'">本格只用对应方向的单人图，减少正脸参考干扰镜头方向。</p>
    <label v-for="{ character } in anchoredCast" :key="character.id" class="panel-outfit">
      {{ character.name }}的本格服装
      <input :value="outfitFor(character.id)" :placeholder="character.costume || '留空则使用角色默认服装'"
        maxlength="300" @input="changeOutfit(character.id, $event)">
    </label>
    <GenerationAnchors :draft="draft" :panel="panel" />
    <p v-if="!auth.state.user">登录后可以生成候选图，并把采用的图片保存到项目。</p>
    <p v-else-if="mode === 'off'">本地生成服务未启用。</p>
    <template v-else>
      <p v-if="mode === 'mock'">演示模式使用内置样例图，不产生费用。</p>
      <p v-else>方舟模式预计 ¥0.12／张。点击生成会将分镜描述和已选参考图发送给火山方舟。</p>
      <p v-if="versionLabel">本格选择 {{ versionLabel }}。确认或切换版本、参考方向后请先保存项目。</p>
      <button class="wb-button" :disabled="busy || !panel.action.trim()" @click="generate">
        {{ busy ? '正在生成…' : mode === 'ark' ? '生成 1 张（约 ¥0.12）' : '生成演示候选图' }}
      </button>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <div v-if="candidate && auth.state.user" class="panel-candidate">
      <p>{{ candidate.source === 'mock' ? '演示候选图' : '生成候选图' }} · 待确认</p>
      <img :src="`/api/panel-images/${auth.state.user.id}/${candidate.id}`" alt="当前分镜候选图"
        @load="imageReady = true" @error="imageReady = false; error = '候选图加载失败。'">
      <button class="wb-button primary" :disabled="!imageReady || busy" @click="adopt">确认采用</button>
      <button class="wb-button" @click="candidate = null">放弃候选</button>
    </div>
    <p v-if="panel.generatedImage" role="status">已采用{{ panel.generatedImage.source === 'mock' ? '演示图' : '生成图' }}。保存草稿后可恢复。<span v-if="adoptedVersionLabel"> 本图记录了 {{ adoptedVersionLabel }}。</span></p>
    <p v-if="panel.generatedImage?.anchors?.length">本图参考记录：{{ panel.generatedImage.anchors.map(anchor => anchor.name + (anchor.visibility === 'OCCLUDED' ? '（遮挡）' : '')).join('、') }}。</p>
  </section>
</template>

<style scoped>
.panel-outfit { display: grid; gap: 4px; margin-block: 8px; }
.panel-reference-inputs { display:flex; gap:12px; margin:12px 0; padding:10px; background:#f4f1ed; border-radius:5px; }
.panel-reference-inputs figure { margin:0; text-align:center; }
.panel-reference-inputs img { display:block; width:110px; height:130px; object-fit:contain; background:#fff; }
.panel-reference-inputs figcaption { font-size:12px; margin-top:5px; color:#71695f; }
</style>
