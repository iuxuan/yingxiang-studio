<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';

const props = defineProps<{ name: string }>();
const preview = ref('');
const filename = ref('');
const error = ref('');
let sequence = 0;

function remove() {
  sequence++;
  if (preview.value) URL.revokeObjectURL(preview.value);
  preview.value = '';
  filename.value = '';
  error.value = '';
}

async function choose(event: Event) {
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
    if (preview.value) URL.revokeObjectURL(preview.value);
    preview.value = url;
    filename.value = file.name;
  } catch {
    URL.revokeObjectURL(url);
    if (request === sequence) error.value = '这张图片无法打开，原参考图未替换。';
  }
}

onBeforeUnmount(remove);
</script>

<template>
  <section class="local-reference" aria-label="本地角色参考图">
    <h2>我的角色参考</h2>
    <p>可临时预览一张 PNG 或 JPEG（最多 8 MiB）。图片不会上传或随作品保存，切换角色、离开角色页或刷新会清除预览。</p>
    <label class="reference-picker">
      <span>{{ preview ? '替换参考图' : '选择参考图' }}</span>
      <input type="file" accept="image/png,image/jpeg" @change="choose">
    </label>
    <p v-if="error" role="alert">{{ error }}</p>
    <figure v-if="preview">
      <img :src="preview" :alt="(props.name || '当前角色') + '的本地参考图'">
      <figcaption>{{ filename }}</figcaption>
    </figure>
    <button v-if="preview" class="wb-button" @click="remove">移除参考图</button>
  </section>
</template>

<style scoped>
.local-reference { margin-block: 20px 8px; padding: 16px; border: 1px dashed #cbd3de; border-radius: 8px; background: #fcfcfd; }
.local-reference h2 { font-size: 17px; margin-bottom: 8px; }
.local-reference p { font-size: 14px; line-height: 1.6; margin-bottom: 12px; }
.local-reference p[role="alert"] { color: #a83221; margin-top: 8px; }
.reference-picker { display: grid; gap: 8px; }
.reference-picker input { max-width: 100%; min-width: 0; }
.local-reference figure { margin: 12px 0; }
.local-reference img { max-width: 100%; max-height: 200px; object-fit: contain; }
.local-reference figcaption { font-size: 13px; margin-top: 6px; overflow-wrap: anywhere; }
</style>
