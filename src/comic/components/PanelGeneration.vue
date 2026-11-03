<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { shotOptions, styleOptions, type ComicDraft, type GeneratedImage, type Panel } from '../draft.ts';
import AssetTile from './AssetTile.vue';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const auth = useAuth();
const busy = ref(false);
const error = ref('');
const candidate = ref<GeneratedImage | null>(null);
const imageReady = ref(false);
const mode = ref<'mock' | 'ark' | 'off'>('off');
let active = true;
onBeforeUnmount(() => { active = false; });

const prompt = computed(() => {
  const { draft, panel } = props;
  const style = styleOptions.find(option => option.id === draft.stylePreset)?.name;
  const shot = shotOptions.find(option => option.id === panel.shot)?.name;
  const cast = draft.characters.filter(character => panel.characterIds.includes(character.id))
    .map(character => [character.name, character.appearance, character.costume, character.traits].filter(Boolean).join('，'));
  return [
    `原创漫画单格，横向 4:3，${style}，无边框、文字、对白气泡。`,
    `景别：${shot}。视角：${panel.angle}。场景：${panel.scene}。主要动作：${panel.action}。情绪：${panel.emotion}。`,
    `连续性：${panel.continuity}。出场角色：${cast.join('；')}。`,
  ].join('\n');
});
watch(() => [props.draft.id, prompt.value], () => {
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
  const submittedPrompt = prompt.value;
  busy.value = true;
  error.value = '';
  try {
    const result = await auth.api('/api/panel-images', 'POST', { prompt: submittedPrompt, sketchIndex: props.panel.sketchIndex }, account, {}, 130000);
    if (typeof result?.id !== 'string' || !/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(result.id)
        || !['mock', 'ark'].includes(result.source)) throw new Error('生成服务返回了无法识别的结果。');
    if (!active || auth.state.user?.id !== account) return;
    if (props.draft.id !== submittedDraft || prompt.value !== submittedPrompt) {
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
    <p v-if="!auth.state.user">登录后可以生成候选图，并把采用的图片保存到项目。</p>
    <p v-else-if="mode === 'off'">本地生成服务未启用。</p>
    <template v-else>
      <p v-if="mode === 'mock'">演示模式使用内置样例图，不产生费用。</p>
      <p v-else>方舟模式预计 ¥0.12／张。使用当前分镜及角色文字设定。</p>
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
    <p v-if="panel.generatedImage" role="status">已采用{{ panel.generatedImage.source === 'mock' ? '演示图' : '生成图' }}。保存草稿后可恢复。</p>
  </section>
</template>
