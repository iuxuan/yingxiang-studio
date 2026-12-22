<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import {
  dialogueLabel,
  NO_SAMPLE_SKETCH,
  panelArtIndex,
  panelLetteringPlacement,
  type ComicDraft,
  type LetteringPlacement,
  type Panel,
} from '../draft.ts';
import ComicPage from './ComicPage.vue';
import AssetTile from './AssetTile.vue';
import '../reader.css';

const props = withDefaults(
  defineProps<{ draft: ComicDraft; panel: Panel; showFallbackNotice?: boolean }>(),
  { showFallbackNotice: false },
);

const artEl = ref<HTMLElement | null>(null);
const letteringEl = ref<HTMLElement | null>(null);
const loadedRatio = ref<number | null>(null);
const fellBack = ref(false);
const fallbackReason = ref('');

const lines = computed(() => props.panel.dialogues.filter(line => line.text.trim()));
const preferredPlacement = computed<LetteringPlacement>(() => panelLetteringPlacement(props.panel));
const isOverlayPreferred = computed(() => preferredPlacement.value === 'OVERLAY_TOP' || preferredPlacement.value === 'OVERLAY_BOTTOM');
const effectivePlacement = computed<LetteringPlacement>(() =>
  isOverlayPreferred.value && fellBack.value ? 'BELOW' : preferredPlacement.value,
);
const isOverlayEffective = computed(() =>
  effectivePlacement.value === 'OVERLAY_TOP' || effectivePlacement.value === 'OVERLAY_BOTTOM',
);

const artRatio = computed(() => {
  if (loadedRatio.value !== null) return loadedRatio.value;
  if (props.panel.generatedImage || props.panel.sketchIndex === NO_SAMPLE_SKETCH) return 4 / 3;
  return 1;
});
const artStyle = computed(() => ({ aspectRatio: `${artRatio.value}` }));

const linesSignature = computed(() =>
  JSON.stringify(lines.value.map(line => [line.id, line.kind, line.speakerId, line.text])),
);

let frameId = 0;
let observer: ResizeObserver | undefined;

function cancelScheduledMeasure() {
  if (frameId && typeof cancelAnimationFrame === 'function') {
    cancelAnimationFrame(frameId);
    frameId = 0;
  }
}

function measureOverlay() {
  if (!isOverlayPreferred.value || !lines.value.length) {
    fellBack.value = false;
    fallbackReason.value = '';
    return;
  }
  const art = artEl.value;
  const lettering = letteringEl.value;
  if (!art || !lettering) return;
  const artHeight = art.clientHeight;
  const artWidth = art.clientWidth;
  if (artHeight <= 0 || artWidth <= 0) return;

  const letteringHeight = Math.max(lettering.offsetHeight, lettering.scrollHeight);
  const maxAllowed = artHeight / 3;
  const deadband = fellBack.value ? 2 : 0;
  const exceedsThird = letteringHeight > maxAllowed - deadband + 0.5;
  const horizontalOverflow =
    lettering.scrollWidth > artWidth + 1 ||
    lettering.scrollWidth > lettering.clientWidth + 1 ||
    Array.from(lettering.children).some(child => child.scrollWidth > child.clientWidth + 1);
  const verticalOverflow = lettering.scrollHeight > lettering.clientHeight + 1;

  if (exceedsThird || horizontalOverflow || verticalOverflow) {
    fellBack.value = true;
    if (exceedsThird) {
      const percent = Math.round((letteringHeight / artHeight) * 100);
      fallbackReason.value = `画内文字高度约占画面的 ${percent}%（超过三分之一），已自动退到画外下方；保存时仍保留你的画内偏好。`;
    } else {
      fallbackReason.value = '画内文字超出画面范围，已自动退到画外下方；保存时仍保留你的画内偏好。';
    }
  } else {
    fellBack.value = false;
    fallbackReason.value = '';
  }
}

function scheduleMeasure() {
  if (typeof window === 'undefined') return;
  cancelScheduledMeasure();
  if (typeof requestAnimationFrame === 'function') {
    frameId = requestAnimationFrame(() => {
      frameId = 0;
      measureOverlay();
    });
  } else {
    measureOverlay();
  }
}

function handleArtLoad(size: { width: number; height: number }) {
  if (size.width > 0 && size.height > 0) {
    const clamped = Math.min(2.5, Math.max(0.5, size.width / size.height));
    loadedRatio.value = Math.round(clamped * 1000) / 1000;
  }
  scheduleMeasure();
}

function rebindObserver() {
  observer?.disconnect();
  if (typeof ResizeObserver === 'undefined') return;
  observer = new ResizeObserver(() => scheduleMeasure());
  if (artEl.value) observer.observe(artEl.value);
  if (letteringEl.value) observer.observe(letteringEl.value);
}

watch(() => props.panel.generatedImage?.id, () => {
  loadedRatio.value = null;
  scheduleMeasure();
});

watch(
  [preferredPlacement, linesSignature, () => props.draft.format, () => props.draft.direction],
  async () => {
    await nextTick();
    rebindObserver();
    measureOverlay();
    scheduleMeasure();
  },
  { flush: 'post' },
);

onMounted(() => {
  rebindObserver();
  measureOverlay();
  scheduleMeasure();
  if (typeof window !== 'undefined') {
    window.addEventListener('resize', scheduleMeasure);
  }
  if (typeof document !== 'undefined' && document.fonts?.ready) {
    void document.fonts.ready.then(() => scheduleMeasure());
  }
});

onBeforeUnmount(() => {
  cancelScheduledMeasure();
  observer?.disconnect();
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', scheduleMeasure);
  }
});

function kindClass(kind: string) {
  if (kind === 'NARRATION') return 'kind-narration';
  if (kind === 'SFX') return 'kind-sfx';
  return 'kind-speech';
}
</script>

<template>
  <figure
    class="comic-reading-panel"
    :class="[
      `placement-${effectivePlacement.toLowerCase()}`,
      { 'lettering-overlay': isOverlayEffective, 'lettering-fallback': fellBack, 'editor-live-panel': showFallbackNotice },
    ]"
    :data-lettering-preferred="preferredPlacement"
    :data-lettering-effective="effectivePlacement"
    :data-lettering-fallback="String(fellBack)"
    :aria-label="panel.narrative || '漫画分镜'"
  >
    <div v-if="preferredPlacement === 'BALLOON'" class="comic-stage">
      <ComicPage :draft="draft" :strip-panel="panel" />
    </div>
    <div v-else class="comic-stage">
      <div ref="artEl" class="comic-art" :style="artStyle">
        <AssetTile
          :preset="draft.samplePreset"
          :generated="panel.generatedImage"
          :index="panelArtIndex(panel)"
          :label="`${panel.narrative || '分镜'} · 内置样例`"
          fit
          @load="handleArtLoad"
        />
      </div>
      <figcaption v-if="lines.length" ref="letteringEl" class="comic-lettering">
        <div
          v-for="line in lines"
          :key="line.id"
          class="comic-balloon"
          :class="kindClass(line.kind)"
          :data-dialogue-id="line.id"
          :data-dialogue-kind="line.kind"
        >
          <span class="comic-speaker">{{ dialogueLabel(line, draft.characters) }}</span>
          <p>{{ line.text }}</p>
        </div>
      </figcaption>
    </div>
    <p v-if="showFallbackNotice && fallbackReason" class="lettering-fallback-notice" role="status">
      {{ fallbackReason }}
    </p>
  </figure>
</template>
