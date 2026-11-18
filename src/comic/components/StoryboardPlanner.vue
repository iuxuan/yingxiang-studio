<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { isDraft, NO_SAMPLE_SKETCH, shotOptions, type ComicDraft, type Panel } from '../draft.ts';

const props = defineProps<{ draft: ComicDraft }>();
const emit = defineEmits<{ planned: [panelId: string] }>();
const auth = useAuth();
const candidate = ref<Panel[]>([]);
const busy = ref(false);
const error = ref('');
let context = 0;

const input = computed(() => ({
  storyBrief: props.draft.storyBrief.trim(),
  characters: props.draft.characters.map(({ id, name, appearance, costume, traits }) =>
    ({ id, name, appearance, costume, traits })),
}));
const canGenerate = computed(() => !!auth.state.user && !busy.value && !auth.state.busy &&
  !!input.value.storyBrief && input.value.characters.every(character => !!character.name.trim()));
const hasImages = computed(() => props.draft.panels.some(panel => panel.generatedImage));
const snapshot = computed(() => JSON.stringify([
  auth.state.user?.id, props.draft.id, input.value, props.draft.panels,
]));

function invalidate() {
  context++;
  candidate.value = [];
  error.value = '';
}
watch(snapshot, invalidate, { flush: 'sync' });
onBeforeUnmount(invalidate);
onDeactivated(invalidate);

async function generate() {
  const account = auth.state.user;
  if (!canGenerate.value || !account) return;
  const current = context;
  busy.value = true;
  error.value = '';
  try {
    const result: unknown = await auth.api('/api/storyboard-plans', 'POST', input.value, account.id, {}, 50000);
    if (current !== context) return;
    const panels = (result as { panels?: Panel[] } | null)?.panels;
    if (!Array.isArray(panels) || !isDraft({ ...props.draft, panels }) ||
      panels.some(panel => panel.sketchIndex !== NO_SAMPLE_SKETCH || panel.generatedImage || panel.previousImage)) {
      throw new Error('生成结果无法用于当前分镜，请重试。');
    }
    candidate.value = panels;
  } catch (reason) {
    if (current === context) error.value = reason instanceof Error ? reason.message : '分镜生成失败，请重试。';
  } finally {
    busy.value = false;
  }
}

function adopt() {
  const panels = candidate.value;
  if (!panels[0] || busy.value || auth.state.busy) return;
  props.draft.panels = panels;
  emit('planned', panels[0].id);
}

function speakerName(id: string | null, kind: string) {
  return props.draft.characters.find(character => character.id === id)?.name ??
    (kind === 'SFX' ? '音效' : '旁白');
}
</script>

<template>
  <section class="plan-tool" aria-labelledby="plan-heading">
    <div class="plan-header">
      <div>
        <h3 id="plan-heading">生成八格分镜</h3>
        <p v-if="!auth.state.user">登录后可根据梗概和角色设定生成分镜。</p>
        <p v-else>将梗概和角色设定发送给方舟，生成可预览的草稿。</p>
        <small v-if="auth.state.user">出场角色 {{ input.characters.map(character => character.name || '待命名').join('、') }}</small>
      </div>
      <button type="button" class="wb-button primary" :disabled="!canGenerate" @click="generate">
        {{ busy ? '正在生成…' : candidate.length ? '重新生成' : '生成分镜' }}
      </button>
    </div>
    <p v-if="busy" role="status">正在规划情节、镜头和对白。</p>
    <p v-if="error" class="plan-error" role="alert">{{ error }}</p>
    <template v-if="candidate.length">
      <p role="status">八格分镜草稿已生成。</p>
      <ol class="plan-panels" aria-label="生成的八格分镜">
        <li v-for="panel in candidate" :key="panel.id">
          <strong>{{ panel.narrative }}</strong>
          <small>{{ panel.scene }} · {{ shotOptions.find(shot => shot.id === panel.shot)?.name }}</small>
          <p>{{ panel.action }}</p>
          <p v-for="line in panel.dialogues" :key="line.id">{{ speakerName(line.speakerId, line.kind) }}：{{ line.text }}</p>
        </li>
      </ol>
      <p>采用会替换当前八格分镜{{ hasImages ? '及其已采用的配图' : '' }}。采用后可继续编辑并保存。</p>
      <div class="plan-actions">
        <button type="button" class="wb-button" :disabled="busy" @click="invalidate">放弃草稿</button>
        <button type="button" class="wb-button primary" :disabled="busy || auth.state.busy" @click="adopt">采用并编辑</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.plan-tool { margin-block: 1rem; padding: 1rem; border: 1px solid #ded7cb; border-radius: .65rem; background: #faf7f1; color: #34302b; }
.plan-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .75rem; }
.plan-tool h3 { margin: 0 0 .25rem; font-size: 1rem; }
.plan-tool p { margin: .35rem 0 0; line-height: 1.55; }
.plan-tool small { display: block; margin-top: .2rem; color: #645c52; }
.plan-panels { margin: .75rem 0; padding-inline-start: 1.75rem; }
.plan-panels li { padding-block: .65rem; padding-inline-start: .25rem; border-top: 1px solid #e6ded2; overflow-wrap: anywhere; }
.plan-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: .5rem; margin-top: .75rem; }
.plan-error { color: #8a2421; }
</style>
