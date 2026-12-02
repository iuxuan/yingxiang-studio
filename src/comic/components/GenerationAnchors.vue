<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { useProjectActions } from '../../projects/context.ts';
import { generationAnchorURL, isUUID, type AnchorSelection, type ComicDraft, type GenerationAnchor, type Panel } from '../draft.ts';
import { referenceViewFor } from '../panelPrompt.ts';

const props = defineProps<{ draft: ComicDraft; panel: Panel }>();
const auth = useAuth();
const projectActions = useProjectActions();
const busy = ref(false), error = ref(''), message = ref('');
const kind = ref<'SCENE' | 'PROP'>('SCENE'), name = ref(''), description = ref('');
const file = ref<File>();
const preview = ref('');
let sequence = 0;
const full = computed(() => (props.draft.anchors?.length ?? 0) >= 12);
const sampleAvailable = computed(() => props.draft.samplePreset === 'campus-club-3d' && !props.draft.anchors?.some(anchor => anchor.name === '摄影社银杏道（样例）'));
function selected(id: string) { return props.panel.anchorReferences?.find(selection => selection.anchorId === id); }
function imageURL(anchor: GenerationAnchor) { return auth.state.user ? generationAnchorURL(auth.state.user.id, props.draft.id, anchor.imageId) : ''; }
function toggle(anchor: GenerationAnchor, checked: boolean) {
  let selections = (props.panel.anchorReferences ?? []).filter(selection => selection.anchorId !== anchor.id);
  if (checked) {
    if (anchor.kind === 'SCENE') selections = selections.filter(selection => props.draft.anchors?.find(item => item.id === selection.anchorId)?.kind !== 'SCENE');
    if (selections.length >= 3) { error.value = '每格最多使用三项场景或道具参考。'; return; }
    selections.push({ anchorId: anchor.id, visibility: 'VISIBLE' });
  }
  props.panel.anchorReferences = selections;
}
function setVisibility(id: string, event: Event) {
  const selection = selected(id);
  if (selection) selection.visibility = (event.target as HTMLSelectElement).value as AnchorSelection['visibility'];
}
function clearFile() { if (preview.value) URL.revokeObjectURL(preview.value); preview.value = ''; file.value = undefined; }
function choose(event: Event) {
  const input = event.target as HTMLInputElement;
  const chosen = input.files?.[0]; input.value = ''; error.value = '';
  if (!chosen) return;
  if (!['image/png', 'image/jpeg'].includes(chosen.type) || chosen.size > 8 * 1024 * 1024) { error.value = '请选择不超过 8 MiB 的 PNG 或 JPEG。'; return; }
  clearFile(); file.value = chosen; preview.value = URL.createObjectURL(chosen);
}
watch(() => [props.draft.id, props.panel.id], () => { sequence++; clearFile(); message.value = ''; error.value = ''; });
onBeforeUnmount(() => { sequence++; clearFile(); });
async function upload(picture: Blob, projectId: string, account: string) {
  const image = await new Promise<string>((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(String(reader.result)); reader.onerror = () => reject(new Error('无法读取参考图。')); reader.readAsDataURL(picture); });
  const result = await auth.api('/api/generation-anchors', 'POST', { projectId, image }, account);
  if (!isUUID(result?.id)) throw new Error('参考图保存失败。');
  return result.id as string;
}
async function confirm(useSample = false) {
  const account = auth.state.user?.id;
  if (!account || busy.value || full.value || !useSample && (!file.value || !name.value.trim())) return;
  const projectId = props.draft.id, request = ++sequence;
  const specs = useSample ? [
    { kind: 'SCENE' as const, name: '摄影社银杏道（样例）', description: '笔直灰色步道，两侧草坪和整齐银杏树；奶白色简单四腿桌位于道路右侧；同一午后金色暖光，保留道路与桌子的方位。', asset: '/assets/comic/ginkgo-empty-v1.png' },
    { kind: 'PROP' as const, name: '银黑复古相机（样例）', description: '银黑色复古机身，银色顶部中央凸起、黑色饰皮和单枚黑色圆镜头。棕色背带连接机身左右挂耳。', asset: '/assets/comic/camera-silver-v1.jpg' },
  ] : [{ kind: kind.value, name: name.value.trim(), description: description.value, asset: '' }];
  if ((props.draft.anchors?.length ?? 0) + specs.length > 12) { error.value = '当前作品最多确认十二项参考。'; return; }
  const selectedFile = file.value;
  busy.value = true; error.value = ''; message.value = '';
  try {
    const additions: GenerationAnchor[] = [];
    for (const spec of specs) {
      let picture: Blob;
      if (useSample) { const response = await fetch(spec.asset); if (!response.ok) throw new Error('样例参考暂时无法读取。'); picture = await response.blob(); }
      else picture = selectedFile!;
      const imageId = await upload(picture, projectId, account);
      if (request !== sequence || auth.state.user?.id !== account) return;
      additions.push({ id: crypto.randomUUID(), kind: spec.kind, name: spec.name, imageId, description: spec.description });
    }
    props.draft.anchors = [...(props.draft.anchors ?? []), ...additions];
    for (const anchor of additions) {
      toggle(anchor, true);
      const selection = selected(anchor.id);
      if (selection && useSample && anchor.kind === 'PROP' && referenceViewFor(props.panel) === 'BACK') selection.visibility = 'OCCLUDED';
    }
    clearFile(); name.value = ''; description.value = '';
    message.value = additions.every(anchor => selected(anchor.id)) ? '参考已确认，请保存作品后生成。' : '参考已加入作品。当前格参考已满，请取消部分选择后再采用。';
  } catch (cause) { if (request === sequence) error.value = cause instanceof Error ? cause.message : '参考确认失败。'; }
  finally { busy.value = false; }
}

async function removeAnchor(anchor: GenerationAnchor) {
  if (busy.value) return;
  if (!window.confirm(`确认删除参考「${anchor.name}」？已保存的参考图将从本机磁盘删除，各分镜的选用状态也会清除（已生成画面保留）。`)) return;
  error.value = '';
  message.value = '';
  if (auth.state.user && projectActions) {
    busy.value = true;
    try {
      const report = await projectActions.deleteAnchor(anchor.id);
      if (report) {
        message.value = report.note;
        return;
      }
    } finally {
      busy.value = false;
    }
  }
  props.draft.anchors = (props.draft.anchors ?? []).filter(item => item.id !== anchor.id);
  props.draft.panels.forEach(item => {
    if (item.anchorReferences?.length) {
      item.anchorReferences = item.anchorReferences.filter(sel => sel.anchorId !== anchor.id);
    }
  });
  message.value = '已从当前草稿移除该参考。';
}
</script>

<template>
  <section class="generation-anchors" aria-label="场景与道具锚定">
    <h3>场景与道具</h3>
    <p>同一场景和道具可以跨格复用。选择后保存作品，再生成当前格。</p>
    <div v-for="anchor in draft.anchors" :key="anchor.id" class="generation-anchor-card">
      <div class="anchor-choice-row">
        <label class="anchor-choice"><input type="checkbox" :checked="!!selected(anchor.id)" @change="toggle(anchor, ($event.target as HTMLInputElement).checked)"><strong>{{ anchor.name }}</strong><small>{{ anchor.kind === 'SCENE' ? '场景' : '道具' }}</small></label>
        <button type="button" class="anchor-delete-btn" :disabled="busy" :aria-label="`删除参考 ${anchor.name}`" @click="removeAnchor(anchor)">删除</button>
      </div>
      <div v-if="selected(anchor.id)" class="anchor-selection-details" :class="{ 'anchor-occluded': selected(anchor.id)?.visibility === 'OCCLUDED' }">
        <img v-if="auth.state.user && selected(anchor.id)?.visibility === 'VISIBLE'" :src="imageURL(anchor)" :alt="anchor.name + '的本格生成参考'">
        <p>{{ anchor.description }}</p>
        <label v-if="anchor.kind === 'PROP'">{{ anchor.name }}在本格的状态<select :value="selected(anchor.id)?.visibility" @change="setVisibility(anchor.id, $event)"><option value="VISIBLE">画面中可见</option><option value="OCCLUDED">被遮挡或在画外</option></select></label>
        <small v-if="selected(anchor.id)?.visibility === 'OCCLUDED'">本格不发送这件道具的图片或名称。请同步检查动作和服装文字，避免把不可见物体描述为画内内容。</small>
      </div>
    </div>
    <p v-if="!auth.state.user">登录并保存作品后，可确认新的场景和道具参考。</p>
    <details v-else class="anchor-create"><summary>确认新的参考</summary>
      <label>参考类型<select v-model="kind" :disabled="busy"><option value="SCENE">无人物场景</option><option value="PROP">单件道具</option></select></label>
      <label>参考名称<input v-model="name" maxlength="60" :disabled="busy"></label>
      <label>需要固定的特征<textarea v-model="description" rows="2" maxlength="600" :disabled="busy" placeholder="场景的方位和光线，或道具的外形、材质与连接关系" /></label>
      <label>参考图片<input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="choose"></label>
      <img v-if="preview" :src="preview" alt="待确认的场景或道具参考">
      <button class="wb-button" :disabled="busy || full || !file || !name.trim()" @click="confirm()">{{ busy ? '正在确认…' : '确认参考' }}</button>
      <button v-if="sampleAvailable" class="wb-button" :disabled="busy || (draft.anchors?.length ?? 0) > 10" @click="confirm(true)">采用摄影社场景与相机样例</button>
    </details>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="message" role="status">{{ message }}</p>
  </section>
</template>

<style scoped>
.generation-anchors { padding:14px; margin:16px 0; border:1px solid #e2d9cd; border-radius:6px; background:#faf7f2; }
.generation-anchors h3 { margin:0 0 8px; font-size:16px; }
.generation-anchors p { font-size:14px; line-height:1.65; margin:6px 0 10px; }
.generation-anchor-card { padding:10px 0; border-top:1px solid #e3dcd2; }
.anchor-choice-row { display:flex; align-items:center; gap:8px; }
.generation-anchors .anchor-choice { display:flex; flex:1; min-width:0; flex-direction:row; align-items:center; gap:8px; min-height:34px; font-size:14px; cursor:pointer; }
.anchor-delete-btn { padding:4px 9px; border:1px solid #e6c6c1; border-radius:4px; background:#fff7f6; color:#9d2a1d; font-size:12px; font-weight:600; flex-shrink:0; }
.anchor-delete-btn:hover:not(:disabled) { background:#fbe9e6; border-color:#d89c92; }
.anchor-choice input { width:17px; height:17px; margin:0; flex-shrink:0; accent-color:#e97430; }
.anchor-choice strong { flex:1; min-width:0; overflow-wrap:anywhere; }
.anchor-choice small { color:#837666; font-size:12px; white-space:nowrap; }
.anchor-selection-details { display:grid; grid-template-columns:96px minmax(0,1fr); gap:8px 12px; padding:6px 0 0 25px; }
.anchor-selection-details img { width:96px; height:76px; object-fit:contain; background:white; border:1px solid #e4ded4; }
.anchor-selection-details p { margin:0; font-size:13px; }
.anchor-selection-details.anchor-occluded p { grid-column:1/-1; }
.generation-anchors .anchor-selection-details label,.generation-anchors .anchor-create label { display:grid; gap:5px; margin:4px 0; font-size:13px; }
.anchor-selection-details label,.anchor-selection-details small { grid-column:1/-1; }
.anchor-selection-details small { display:block; color:#836d54; font-size:12px; line-height:1.6; }
.anchor-create { margin-top:12px; }
.anchor-create summary { cursor:pointer; padding:8px 0; font-size:14px; }
.anchor-create img { max-width:100%; max-height:180px; display:block; margin:10px 0; }
.anchor-create .wb-button { margin:5px 8px 5px 0; }
[role=alert] { color:#a83221; }
@media(max-width:600px) {
  .generation-anchors { padding:12px; }
  .anchor-selection-details { grid-template-columns:minmax(0,1fr); padding-left:25px; }
  .anchor-selection-details img { width:116px; height:86px; }
  .anchor-selection-details p { font-size:14px; }
}
</style>
