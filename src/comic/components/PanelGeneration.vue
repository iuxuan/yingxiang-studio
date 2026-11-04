<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { activeCharacterVersion, isUUID, shotOptions, styleOptions, type ComicDraft, type GeneratedImage, type Panel } from '../draft.ts';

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
const anchoredCast = computed(() => cast.value.filter(({ version }) => !!version?.turnaroundImageId));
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
const references = computed(() => cast.value.flatMap(({ character, version }) => version
  ? [{ characterId: character.id, versionId: version.id }]
  : []));
const referenceKey = computed(() => JSON.stringify(references.value));
const versionLabel = computed(() => cast.value.flatMap(({ character, version }) => version
  ? [`${version.name} v${(character.versions?.indexOf(version) ?? -1) + 1}`]
  : []).join('、'));
const adoptedVersionLabel = computed(() => props.panel.generatedImage?.references?.flatMap(reference => {
  const character = props.draft.characters.find(ch => ch.id === reference.characterId);
  const index = character?.versions?.findIndex(version => version.id === reference.versionId) ?? -1;
  return index >= 0 ? [`${character!.versions![index]!.name} v${index + 1}`] : [];
}).join('、'));

const prompt = computed(() => {
  const { draft, panel } = props;
  const style = styleOptions.find(option => option.id === draft.stylePreset)?.name;
  const rendering = draft.stylePreset === 'KR_COLOR_WEBTOON'
    ? '，二维韩式彩色条漫，线条细而清晰，杏仁眼和有层次的睫毛，头发以整块色面加高光表现，肤色与衣料用清晰色块及柔边阴影。按角色设定保留成人的自然身形和穿搭轮廓，含蓄的情绪用视线、姿态、嘴角和人物距离表现。保持服装完整并统一发型与配饰'
    : '';
  const shot = shotOptions.find(option => option.id === panel.shot)?.name;
  let referenceIndex = 0;
  const castText = cast.value.map(({ character, version }) => {
    const look = version ?? character;
    if (version?.turnaroundImageId) {
      const face = ++referenceIndex;
      const body = ++referenceIndex;
      return `${look.name}：图${face}锁定脸、发型和辨识特征（${look.appearance}，${look.traits}），图${body}锁定身形与四向轮廓。只按这套分镜服装着装：${outfitFor(character.id).trim() || character.costume || '符合当前场景的日常服装'}。以本格服装为准，忽略参考图和身份描述里的衣着，也不复制四视图的排版或站姿`;
    }
    const description = [look.name, look.appearance, look.costume, look.traits].filter(Boolean).join('，');
    return version ? `参考图${++referenceIndex}对应${description}` : description;
  });
  return [
    `原创漫画单格，横向 4:3，${style}${rendering}，无边框、文字、对白气泡。`,
    `景别：${shot}。视角：${panel.angle}。场景：${panel.scene}。主要动作：${panel.action}。情绪：${panel.emotion}。`,
    `连续性：${panel.continuity}。出场角色：${castText.join('；')}。`,
  ].join('\n');
});
watch(() => [props.draft.id, props.panel.id, prompt.value, referenceKey.value], () => {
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
    }, account, {}, 130000);
    if (!isUUID(result?.id) || !['mock', 'ark'].includes(result.source)
        || JSON.stringify(result.references ?? []) !== submittedReferences) {
      throw new Error('生成服务返回了无法识别的结果。');
    }
    if (!active || auth.state.user?.id !== account) return;
    if (props.draft.id !== submittedDraft || props.panel.id !== submittedPanel || prompt.value !== submittedPrompt || referenceKey.value !== submittedReferences) {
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
    <label v-for="{ character } in anchoredCast" :key="character.id" class="panel-outfit">
      {{ character.name }}的本格服装
      <input :value="outfitFor(character.id)" :placeholder="character.costume || '留空则使用角色默认服装'"
        maxlength="300" @input="changeOutfit(character.id, $event)">
    </label>
    <p v-if="!auth.state.user">登录后可以生成候选图，并把采用的图片保存到项目。</p>
    <p v-else-if="mode === 'off'">本地生成服务未启用。</p>
    <template v-else>
      <p v-if="mode === 'mock'">演示模式使用内置样例图，不产生费用。</p>
      <p v-else>方舟模式预计 ¥0.12／张。点击生成会将分镜描述和已选参考图发送给火山方舟。</p>
      <p v-if="versionLabel">本格选择 {{ versionLabel }}。确认或切换版本后请先保存项目。</p>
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
  </section>
</template>

<style scoped>
.panel-outfit { display: grid; gap: 4px; margin-block: 8px; }
</style>
