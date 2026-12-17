<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { useProjectActions } from '../../projects/context.ts';
import { activeCharacterVersion, characterReferenceURL, isUUID, referenceViews, type Character, type CharacterVersion, type ComicDraft, type ReferenceView } from '../draft.ts';
import { campusAssets, zhixiaViewCrops } from '../campusSample.ts';

const props = defineProps<{ character: Character; projectId: string; projectSaved: boolean; campusLead?: ComicDraft['samplePreset'] }>();
const auth = useAuth();
const projectActions = useProjectActions();
const upload = ref<File>();
const turnaroundUpload = ref<File>();
const turnaroundPreview = ref('');
const viewUploads = ref<Partial<Record<ReferenceView, File>>>({});
const viewPreviews = ref<Partial<Record<ReferenceView, string>>>({});
const hasViewUploads = computed(() => referenceViews.some(view => viewUploads.value[view.id]));
const busy = ref(false);
const message = ref('');
const currentVersion = computed(() => activeCharacterVersion(props.character));
const currentImage = computed(() => {
  const account = auth.state.user?.id;
  const version = currentVersion.value;
  return account && version
    ? characterReferenceURL(account, props.projectId, props.character.id, version.imageId) : '';
});
const look = computed(() => {
  const { name, appearance, costume, traits } = props.character;
  return { name, appearance, costume, traits };
});
const changed = computed(() => {
  const version = currentVersion.value;
  return version && Object.entries(look.value).some(([key, value]) =>
    (key !== 'costume' || (!version.turnaroundImageId && !version.frontImageId)) && version[key as keyof typeof look.value] !== value);
});
const versionsFull = computed(() => (props.character.versions?.length ?? 0) >= 12);
const canSave = computed(() => props.projectSaved && !!auth.state.user && !busy.value && !versionsFull.value &&
  !!look.value.name.trim() && !!look.value.appearance.trim());
const canConfirm = computed(() => canSave.value && (!!upload.value || !!currentVersion.value) &&
  (!!upload.value || !!turnaroundUpload.value || hasViewUploads.value || !!changed.value));
const preview = ref('');
const filename = ref('');
const error = ref('');
let sequence = 0;
const slotSequences: Partial<Record<'face' | 'turnaround' | ReferenceView, number>> = {};

function remove() {
  sequence++;
  for (const key of Object.keys(slotSequences)) {
    delete slotSequences[key as keyof typeof slotSequences];
  }
  if (preview.value) URL.revokeObjectURL(preview.value);
  preview.value = '';
  filename.value = '';
  upload.value = undefined;
  if (turnaroundPreview.value) URL.revokeObjectURL(turnaroundPreview.value);
  turnaroundPreview.value = '';
  turnaroundUpload.value = undefined;
  Object.values(viewPreviews.value).forEach(url => URL.revokeObjectURL(url));
  viewPreviews.value = {};
  viewUploads.value = {};
  error.value = '';
}

async function choose(event: Event, kind: 'face' | 'turnaround' | ReferenceView) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  const epoch = sequence;
  const slotRequest = (slotSequences[kind] ?? 0) + 1;
  slotSequences[kind] = slotRequest;
  error.value = '';
  if (!['image/png', 'image/jpeg'].includes(file.type) || file.size > 8 * 1024 * 1024) {
    error.value = '请选择不超过 8 MiB 的 PNG 或 JPEG 图片。';
    return;
  }
  const url = URL.createObjectURL(file);
  try {
    const image = new Image();
    image.src = url;
    await image.decode();
    if (epoch !== sequence || slotSequences[kind] !== slotRequest) { URL.revokeObjectURL(url); return; }
    if (kind === 'face') {
      if (preview.value) URL.revokeObjectURL(preview.value);
      preview.value = url;
      filename.value = file.name;
      upload.value = file;
    } else if (kind === 'turnaround') {
      if (turnaroundPreview.value) URL.revokeObjectURL(turnaroundPreview.value);
      turnaroundPreview.value = url;
      turnaroundUpload.value = file;
    } else {
      if (viewPreviews.value[kind]) URL.revokeObjectURL(viewPreviews.value[kind]!);
      viewPreviews.value[kind] = url;
      viewUploads.value[kind] = file;
    }
    message.value = '';
  } catch {
    URL.revokeObjectURL(url);
    if (epoch === sequence && slotSequences[kind] === slotRequest) error.value = '这张图片无法打开，原参考图未替换。';
  }
}

watch(() => [props.projectId, props.character.id], () => { remove(); message.value = ''; });
onBeforeUnmount(remove);

function readImage(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error('无法读取参考图。'));
    reader.readAsDataURL(file);
  });
}

async function confirmVersion(useSample = false) {
  const account = auth.state.user?.id;
  if (!(useSample ? canSave.value && props.campusLead : canConfirm.value) || !account) return;
  const projectId = props.projectId;
  const characterId = props.character.id;
  const request = ++sequence;
  const snapshot = { ...look.value };
  busy.value = true;
  error.value = '';
  message.value = '';
  try {
    if (!useSample && hasViewUploads.value && !referenceViews.every(view => viewUploads.value[view.id])) {
      throw new Error('请补齐四张单人视角参考，再确认角色版本。');
    }
    let imageId = currentVersion.value?.imageId;
    let turnaroundImageId = currentVersion.value?.turnaroundImageId;
    const viewIds: Partial<CharacterVersion> = {};
    if (!turnaroundUpload.value && !useSample) {
      for (const view of referenceViews) if (currentVersion.value?.[view.field]) viewIds[view.field] = currentVersion.value[view.field];
    }
    let face = upload.value;
    let turnaround = turnaroundUpload.value;
    if (useSample && props.campusLead) {
      const assets = campusAssets[props.campusLead];
      const response = await Promise.all([
        fetch(assets.face),
        fetch(assets.turnaround),
      ]);
      if (response.some(item => !item.ok || !item.headers.get('content-type')?.startsWith('image/'))) {
        throw new Error('样例锚定图暂时无法读取。');
      }
      const [faceBlob, turnaroundBlob] = await Promise.all(response.map(item => item.blob()));
      face = new File([faceBlob!], assets.face.split('/').at(-1)!, { type: faceBlob!.type });
      turnaround = new File([turnaroundBlob!], assets.turnaround.split('/').at(-1)!, { type: turnaroundBlob!.type });
    }
    async function saveImage(file: File, crop?: { x: number; y: number; width: number; height: number }) {
      const image = await readImage(file);
      if (request !== sequence || auth.state.user?.id !== account) throw new Error('当前项目已切换。');
      const result = await auth.api('/api/character-references', 'POST', { projectId, characterId, image, ...(crop ? { crop } : {}) }, account!);
      if (!isUUID(result?.id)) throw new Error('无法保存参考图。');
      return result.id;
    }
    if (face) imageId = await saveImage(face);
    if (turnaround) turnaroundImageId = await saveImage(turnaround);
    if (useSample && props.campusLead === 'campus-club-3d' && turnaround) {
      for (const view of referenceViews) viewIds[view.field] = await saveImage(turnaround, zhixiaViewCrops[view.id]);
    } else if (hasViewUploads.value) {
      for (const view of referenceViews) viewIds[view.field] = await saveImage(viewUploads.value[view.id]!);
    }
    if (request !== sequence || auth.state.user?.id !== account) return;
    if (!isUUID(imageId)) throw new Error('请先选择一张脸部参考图。');
    const id = crypto.randomUUID();
    props.character.versions = [...(props.character.versions ?? []), { id, imageId, turnaroundImageId, ...viewIds, ...snapshot }];
    props.character.activeVersionId = id;
    remove();
    message.value = '角色版本已确认，请保存项目。';
  } catch (cause) {
    if (request === sequence) error.value = cause instanceof Error ? cause.message : '角色版本确认失败。';
  } finally {
    busy.value = false;
  }
}

function selectVersion(event: Event) {
  const value = (event.target as HTMLSelectElement).value;
  if (value) props.character.activeVersionId = value;
  else delete props.character.activeVersionId;
  message.value = '已切换生成使用的角色版本，请保存项目。';
}

async function deleteAllReferences() {
  if (!auth.state.user || !props.projectSaved || !props.character.versions?.length || busy.value || !projectActions) return;
  if (!window.confirm(`确认删除「${props.character.name || '当前角色'}」的所有已上传参考照与版本历史？将同步从本机磁盘永久删除，已生成的漫画分镜保持不变。`)) return;
  busy.value = true;
  error.value = '';
  message.value = '';
  try {
    const report = await projectActions.deleteCharacterReferences(props.character.id);
    if (!report) {
      error.value = '参考照未能删除，请确认项目已保存后重试。';
      return;
    }
    remove();
    message.value = `${report.note}（清理 ${report.removedFiles} 个文件）`;
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '参考照删除失败，请重试。';
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section class="local-reference" aria-label="本地角色参考图">
    <h2>我的角色参考</h2>
    <p v-if="!auth.state.user">访客可临时预览。登录后可确认角色版本并保存到项目。</p>
    <p v-else-if="!projectSaved">先保存当前项目，再确认角色参考图。</p>
    <p v-else>脸部参考用于保持五官，全身四视图用于保持体型和各角度轮廓。分镜服装可单独改，生成后请核对人物。</p>
    <label v-if="character.versions?.length" class="reference-picker">
      生成使用的角色版本
      <select :value="character.activeVersionId ?? ''" :disabled="busy" @change="selectVersion">
        <option value="">仅使用当前文字设定</option>
        <option v-for="(version, index) in character.versions" :key="version.id" :value="version.id">
          v{{ index + 1 }} · {{ version.name }}
        </option>
      </select>
    </label>
    <figure v-if="currentImage">
      <img :src="currentImage" :alt="(currentVersion?.name ?? '') + '的已确认参考图'">
      <figcaption>{{ currentVersion?.appearance }} <span v-if="!currentVersion?.turnaroundImageId">{{ currentVersion?.costume }}</span></figcaption>
    </figure>
    <p v-if="changed">当前角色文字已有修改，生成仍使用所选版本。可沿用这张图确认新版。</p>
    <label class="reference-picker">
      <span>{{ preview || currentImage ? '更换脸部参考' : '选择脸部参考' }} · PNG 或 JPEG，最大 8 MiB</span>
      <input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="choose($event, 'face')">
    </label>
    <label class="reference-picker">
      <span>全身四视图 · 按正面、左侧、背面、右侧排列</span>
      <input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="choose($event, 'turnaround')">
    </label>
    <details class="single-view-references">
      <summary>单人视角参考{{ currentVersion?.frontImageId ? ' · 已确认四个方向' : '（可选）' }}</summary>
      <p>每张只放一个人物，去掉标题、标签和其他视角。正面用头像与正面图，侧背镜头只用对应单人图，设定板仍保留展示。四张需一起确认。</p>
      <div class="view-reference-grid">
        <label v-for="view in referenceViews" :key="view.id" class="reference-picker">{{ view.name }}参考
          <input type="file" accept="image/png,image/jpeg" :disabled="busy" @change="choose($event, view.id)">
          <img v-if="viewPreviews[view.id] || currentVersion?.[view.field] && auth.state.user" :src="viewPreviews[view.id] || characterReferenceURL(auth.state.user!.id, projectId, character.id, currentVersion![view.field]!)" :alt="view.name + '单人参考'">
        </label>
      </div>
    </details>
    <figure v-if="turnaroundPreview">
      <img :src="turnaroundPreview" alt="待确认的全身四视图">
      <figcaption>{{ turnaroundUpload?.name }}</figcaption>
    </figure>
    <p v-if="error" role="alert">{{ error }}</p>
    <figure v-if="preview">
      <img :src="preview" :alt="(character.name || '当前角色') + '的待确认参考图'">
      <figcaption>{{ filename }}</figcaption>
    </figure>
    <div class="reference-actions">
      <button v-if="preview || turnaroundPreview || hasViewUploads" type="button" class="wb-button" :disabled="busy" @click="remove">移除待确认图片</button>
      <button v-if="auth.state.user" type="button" class="wb-button primary" :disabled="!canConfirm" @click="confirmVersion()">{{ busy ? '正在确认…' : '确认角色版本' }}</button>
      <button v-if="campusLead && auth.state.user && (!currentVersion?.turnaroundImageId || campusLead === 'campus-club-3d' && !currentVersion?.frontImageId)" type="button" class="wb-button" :disabled="!canSave" @click="confirmVersion(true)">{{ campusLead === 'campus-club-3d' ? '采用沈知夏的分视角锚定' : '采用沈知夏的样例锚定' }}</button>
      <button v-if="auth.state.user && projectSaved && character.versions?.length && projectActions" type="button" class="wb-button reference-delete" :disabled="busy" @click="deleteAllReferences">删除角色参考照</button>
    </div>
    <p v-if="versionsFull">此角色已达到 12 个版本。</p>
    <p v-if="message" role="status">{{ message }}</p>
  </section>
</template>

<style scoped>
.local-reference { margin-block: 20px 8px; padding: 16px; border: 1px dashed #cbd3de; border-radius: 8px; background: #fcfcfd; }
.local-reference h2 { font-size: 17px; margin-bottom: 8px; }
.local-reference p { font-size: 14px; line-height: 1.6; margin-bottom: 12px; }
.local-reference p[role="alert"] { color: #a83221; margin-top: 8px; }
.reference-picker { display: grid; gap: 8px; margin-block: 8px; }
.reference-actions { display:flex; flex-wrap:wrap; gap:8px; margin-block:10px; }
.reference-delete { border-color: #e6c6c1; background: #fff7f6; color: #9d2a1d; }
.reference-delete:hover:not(:disabled) { background: #fbe9e6; border-color: #d89c92; }
.reference-picker input { max-width: 100%; min-width: 0; }
.local-reference figure { margin: 12px 0; }
.local-reference img { max-width: 100%; max-height: 200px; object-fit: contain; }
.local-reference figcaption { font-size: 13px; margin-top: 6px; overflow-wrap: anywhere; }
.single-view-references { margin:14px 0; padding:10px; background:#f4f1ed; border-radius:5px; }
.single-view-references summary { cursor:pointer; min-height:28px; font-size:14px; }
.view-reference-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px; }
.view-reference-grid img { height:150px; width:100%; }
@media(max-width:500px) { .view-reference-grid { grid-template-columns:1fr; } }
</style>
