<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useAuth } from '../../auth/context.ts';
import { activeCharacterVersion, characterReferenceURL, isUUID, type Character, type ComicDraft } from '../draft.ts';
import { campusAssets } from '../campusSample.ts';

const props = defineProps<{ character: Character; projectId: string; projectSaved: boolean; campusLead?: ComicDraft['samplePreset'] }>();
const auth = useAuth();
const upload = ref<File>();
const turnaroundUpload = ref<File>();
const turnaroundPreview = ref('');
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
    (key !== 'costume' || !version.turnaroundImageId) && version[key as keyof typeof look.value] !== value);
});
const versionsFull = computed(() => (props.character.versions?.length ?? 0) >= 12);
const canSave = computed(() => props.projectSaved && !!auth.state.user && !busy.value && !versionsFull.value &&
  !!look.value.name.trim() && !!look.value.appearance.trim());
const canConfirm = computed(() => canSave.value && (!!upload.value || !!currentVersion.value) &&
  (!!upload.value || !!turnaroundUpload.value || !!changed.value));
const preview = ref('');
const filename = ref('');
const error = ref('');
let sequence = 0;

function remove() {
  sequence++;
  if (preview.value) URL.revokeObjectURL(preview.value);
  preview.value = '';
  filename.value = '';
  upload.value = undefined;
  if (turnaroundPreview.value) URL.revokeObjectURL(turnaroundPreview.value);
  turnaroundPreview.value = '';
  turnaroundUpload.value = undefined;
  error.value = '';
}

async function choose(event: Event, kind: 'face' | 'turnaround') {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  const request = ++sequence;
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
    if (request !== sequence) { URL.revokeObjectURL(url); return; }
    if (kind === 'face') {
      if (preview.value) URL.revokeObjectURL(preview.value);
      preview.value = url;
      filename.value = file.name;
      upload.value = file;
    } else {
      if (turnaroundPreview.value) URL.revokeObjectURL(turnaroundPreview.value);
      turnaroundPreview.value = url;
      turnaroundUpload.value = file;
    }
    message.value = '';
  } catch {
    URL.revokeObjectURL(url);
    if (request === sequence) error.value = '这张图片无法打开，原参考图未替换。';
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
    let imageId = currentVersion.value?.imageId;
    let turnaroundImageId = currentVersion.value?.turnaroundImageId;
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
    async function saveImage(file: File) {
      const image = await readImage(file);
      if (request !== sequence || auth.state.user?.id !== account) throw new Error('当前项目已切换。');
      const result = await auth.api('/api/character-references', 'POST', { projectId, characterId, image }, account!);
      if (!isUUID(result?.id)) throw new Error('无法保存参考图。');
      return result.id;
    }
    if (face) imageId = await saveImage(face);
    if (turnaround) turnaroundImageId = await saveImage(turnaround);
    if (request !== sequence || auth.state.user?.id !== account) return;
    if (!isUUID(imageId)) throw new Error('请先选择一张脸部参考图。');
    const id = crypto.randomUUID();
    props.character.versions = [...(props.character.versions ?? []), { id, imageId, turnaroundImageId, ...snapshot }];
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
      <button v-if="preview || turnaroundPreview" class="wb-button" :disabled="busy" @click="remove">移除待确认图片</button>
      <button v-if="auth.state.user" class="wb-button primary" :disabled="!canConfirm" @click="confirmVersion()">{{ busy ? '正在确认…' : '确认角色版本' }}</button>
      <button v-if="campusLead && auth.state.user && !currentVersion?.turnaroundImageId" class="wb-button" :disabled="!canSave" @click="confirmVersion(true)">采用沈知夏的样例锚定</button>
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
.reference-picker input { max-width: 100%; min-width: 0; }
.local-reference figure { margin: 12px 0; }
.local-reference img { max-width: 100%; max-height: 200px; object-fit: contain; }
.local-reference figcaption { font-size: 13px; margin-top: 6px; overflow-wrap: anywhere; }
</style>
