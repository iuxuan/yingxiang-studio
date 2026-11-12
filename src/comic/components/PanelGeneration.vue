<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { bodyReferenceImage, buildPanelPrompt, panelReferences, referenceViewFor } from '../panelPrompt.ts';
import { activeCharacterVersion, characterReferenceURL, isUUID, referenceViews, type ComicDraft, type GeneratedImage, type Panel } from '../draft.ts';
import { anchorSignature, panelAnchors } from '../anchors.ts';
import GenerationAnchors from './GenerationAnchors.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const auth = useAuth();
const pending = ref<'generate' | 'upload' | null>(null);
const busy = computed(() => pending.value !== null);
const error = ref('');
const notice = ref('');
const candidate = ref<GeneratedImage | null>(null);
const imageReady = ref(false);
const mode = ref<'mock' | 'ark' | 'off'>('off');
let active = true;
let contextVersion = 0;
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
function discardCandidate() {
  candidate.value = null;
  imageReady.value = false;
  error.value = '';
}

watch([
  () => auth.state.user?.id,
  () => props.draft.id,
  () => props.draft.samplePreset,
  () => props.panel.id,
  () => props.panel.sketchIndex,
  () => props.panel.generatedImage?.id,
  prompt, referenceKey, anchorKey,
], () => {
  contextVersion++;
  const hadCandidate = candidate.value !== null;
  discardCandidate();
  notice.value = hadCandidate ? '分镜已更新，请重新取得候选图。' : '';
}, { flush: 'sync' });

watch(() => auth.state.user?.id, async account => {
  mode.value = 'off';
  if (!account) return;
  try {
    const result = await auth.api('/api/panel-images', 'GET', undefined, account);
    if (active && auth.state.user?.id === account && ['mock', 'ark'].includes(result?.mode)) mode.value = result.mode;
  } catch { /* Mode is unavailable. */ }
}, { immediate: true });

async function requestCandidate(kind: 'generate' | 'upload', request: () => Promise<GeneratedImage>) {
  const version = contextVersion;
  pending.value = kind;
  error.value = '';
  notice.value = '';
  try {
    const result = await request();
    if (!active || version !== contextVersion) return;
    imageReady.value = false;
    candidate.value = result;
  } catch (reason) {
    if (active && version === contextVersion) {
      error.value = reason instanceof Error ? reason.message : '候选图未能取得，请重试。';
    }
  } finally {
    pending.value = null;
  }
}

async function generate() {
  const account = auth.state.user?.id;
  if (!account || mode.value === 'off' || busy.value || !props.panel.action.trim()) return;
  const submittedReferences = referenceKey.value;
  const submittedAnchors = anchorKey.value;
  await requestCandidate('generate', async () => {
    const result = await auth.api('/api/panel-images', 'POST', {
      prompt: prompt.value,
      sketchIndex: props.panel.sketchIndex,
      samplePreset: props.draft.samplePreset,
      projectId: props.draft.id,
      panelId: props.panel.id,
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
    return result;
  });
}

async function upload(event: Event) {
  const input = event.currentTarget as HTMLInputElement;
  const image = input.files?.[0];
  input.value = '';
  const account = auth.state.user?.id;
  if (!account || !image || busy.value) return;
  if (!['image/png', 'image/jpeg'].includes(image.type) || image.size > 12 * 1024 * 1024) {
    error.value = '请选择不超过 12 MiB 的 PNG 或 JPEG。';
    return;
  }
  const form = new FormData();
  form.set('projectId', props.draft.id);
  form.set('panelId', props.panel.id);
  form.set('image', image);
  await requestCandidate('upload', async () => {
    const result = await auth.api('/api/panel-images/upload', 'POST', form, account, {}, 30000);
    if (!isUUID(result?.id) || result.source !== 'upload') throw new Error('上传服务返回了无法识别的结果。');
    return { id: result.id, source: 'upload' };
  });
}

function adopt() {
  const selected = candidate.value;
  if (!selected || !imageReady.value || busy.value) return;
  discardCandidate();
  props.panel.previousImage = props.panel.generatedImage;
  props.panel.generatedImage = selected;
  notice.value = '已采用候选图，请保存漫画项目。';
}

function restorePrevious() {
  const previous = props.panel.previousImage;
  const current = props.panel.generatedImage;
  if (!previous || !current || busy.value || candidate.value) return;
  props.panel.previousImage = current;
  props.panel.generatedImage = previous;
  notice.value = '已恢复上一张，请保存漫画项目。';
}

function panelImageURL(id: string) {
  return `/api/panel-images/${auth.state.user?.id}/${id}`;
}
</script>

<template>
  <section class="panel-generation" aria-label="单格生成">
    <div class="section-heading"><h2>单格生成</h2></div>
    <p v-if="!auth.state.user">登录后可生成或上传候选图。</p>
    <template v-else>
      <div class="panel-image-actions">
        <button v-if="mode !== 'off'" class="wb-button" :disabled="busy || !panel.action.trim()" @click="generate">
          {{ pending === 'generate' ? '正在生成…' : mode === 'ark' ? '生成 1 张（约 ¥0.12）' : '生成演示候选图' }}
        </button>
        <button v-if="panel.previousImage" class="wb-button" :disabled="busy || !!candidate" @click="restorePrevious">恢复上一张</button>
      </div>
      <label class="panel-image-upload">上传候选图
        <input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="upload">
      </label>
      <p v-if="pending === 'upload'" role="status">正在上传候选图…</p>
      <p v-if="mode === 'ark'">生成会将分镜描述和参考图发送给火山方舟。</p>
      <p v-else-if="mode === 'mock'">演示模式使用本地样例图。</p>
      <p v-if="versionLabel && mode !== 'off'">本格选择 {{ versionLabel }}。修改角色或参考后，请先保存项目。</p>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <div v-if="candidate && auth.state.user" class="panel-candidate" aria-label="候选图对照">
      <div class="panel-image-comparison" :class="{ paired: !!panel.generatedImage }">
        <figure v-if="panel.generatedImage">
          <img :src="panelImageURL(panel.generatedImage.id)" alt="当前采用图">
          <figcaption>当前采用图</figcaption>
        </figure>
        <figure class="panel-candidate-image">
          <img :key="candidate.id" :src="panelImageURL(candidate.id)" alt="当前分镜候选图"
            @load="imageReady = true" @error="imageReady = false; error = '候选图加载失败。'">
          <figcaption>{{ candidate.source === 'mock' ? '演示候选图' : '候选图' }} · 待确认</figcaption>
        </figure>
      </div>
      <div class="panel-image-actions">
        <button class="wb-button primary" :disabled="!imageReady || busy" @click="adopt">确认采用</button>
        <button class="wb-button" :disabled="busy" @click="discardCandidate">放弃候选</button>
      </div>
    </div>
    <p v-if="panel.generatedImage && adoptedVersionLabel">当前采用图使用 {{ adoptedVersionLabel }}。</p>
    <p v-if="panel.generatedImage?.anchors?.length">本图参考记录：{{ panel.generatedImage.anchors.map(anchor => anchor.name + (anchor.visibility === 'OCCLUDED' ? '（遮挡）' : '')).join('、') }}。</p>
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
  </section>
</template>

<style scoped>
.panel-image-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.panel-image-upload { display: grid; gap: 6px; margin: 12px 0; }
.panel-image-upload input { width: 100%; min-width: 0; font: inherit; }
.panel-candidate { margin: 14px 0; }
.panel-image-comparison { display: grid; gap: 8px; margin-bottom: 10px; }
.panel-image-comparison.paired { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.panel-image-comparison figure { margin: 0; overflow: hidden; border: 1px solid #d7cfc4; border-radius: 5px; background: #fffefa; }
.panel-image-comparison .panel-candidate-image { border-color: #cb874f; }
.panel-image-comparison img { display: block; width: 100%; aspect-ratio: 4 / 3; object-fit: contain; background: #211e1b; }
.panel-image-comparison figcaption { padding: 6px 8px; color: #514239; font-size: 13px; }
.panel-outfit { display: grid; gap: 4px; margin-block: 8px; }
.panel-reference-inputs { display:flex; gap:12px; margin:12px 0; padding:10px; background:#f4f1ed; border-radius:5px; }
.panel-reference-inputs figure { margin:0; text-align:center; }
.panel-reference-inputs img { display:block; width:110px; height:130px; object-fit:contain; background:#fff; }
.panel-reference-inputs figcaption { font-size:12px; margin-top:5px; color:#71695f; }
</style>
