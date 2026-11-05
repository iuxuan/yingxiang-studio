<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { Swiper, SwiperSlide } from 'swiper/vue';
import { A11y, Keyboard, Zoom } from 'swiper/modules';
import type { Swiper as SwiperInstance } from 'swiper';
import type { ComicDraft } from '../draft.ts';
import { composeReadingPages, currentReadingPreset, stripSpacing } from '../reading.ts';
import ComicReadingPanel from './ComicReadingPanel.vue';
import 'swiper/css';
import 'swiper/css/zoom';
import 'swiper/css/a11y';

const props = defineProps<{ draft: ComicDraft; blocked?: boolean }>();
const emit = defineEmits<{ progress: [panelId: string] }>();
const host = ref<HTMLElement | null>(null);
const slider = shallowRef<SwiperInstance>();
const pages = computed(() => composeReadingPages(props.draft.panels));
const rtl = computed(() => props.draft.direction === 'RIGHT_TO_LEFT');
const strip = computed(() => props.draft.format === 'VERTICAL_STRIP');
const pageIndex = ref(0);
const spread = ref(false);
const width = ref(0);
const columns = computed(() => spread.value && width.value >= 800 ? 2 : 1);
const scale = ref(1);
const reducedMotion = ref(false);
const focused = ref(false);
let resize: ResizeObserver | undefined;
let intersection: IntersectionObserver | undefined;
let motion: MediaQueryList | undefined;
function motionChange() { reducedMotion.value = motion?.matches ?? false; }
function updateProgress(instance: SwiperInstance) {
  pageIndex.value = instance.activeIndex;
  emit('progress', pages.value[instance.activeIndex]?.panels[0]?.id || '');
}
function bindSlider(instance: SwiperInstance) { slider.value = instance; updateProgress(instance); }
function acceptsReadingKeys(target: EventTarget | null) {
  return target instanceof Element && !!host.value?.contains(target) && !target.closest('select, input, textarea, [contenteditable="true"]');
}
function focusEntered(event: FocusEvent) { focused.value = acceptsReadingKeys(event.target); }
function focusChanged(event: FocusEvent) { focused.value = acceptsReadingKeys(event.relatedTarget); }
function zoom() { slider.value?.zoom.toggle(); }
function seek(event: Event) { slider.value?.slideTo(Number((event.target as HTMLSelectElement).value)); }
watch([focused, slider, () => props.blocked], () => {
  if (focused.value && !props.blocked) slider.value?.keyboard.enable();
  else slider.value?.keyboard.disable();
});
watch(() => props.draft.id, () => { pageIndex.value = 0; });
watch([() => props.draft.format, () => props.draft.direction], () => { pageIndex.value = 0; scale.value = 1; });
watch(columns, () => { scale.value = 1; });
onMounted(() => {
  motion = window.matchMedia('(prefers-reduced-motion: reduce)');
  motionChange(); motion.addEventListener('change', motionChange);
  resize = new ResizeObserver(entries => { width.value = entries[0]?.contentRect.width || 0; });
  if (host.value) resize.observe(host.value);
  intersection = new IntersectionObserver(entries => {
    const entry = entries.find(item => item.isIntersecting);
    if (entry) emit('progress', (entry.target as HTMLElement).dataset.panelId || '');
  }, { root: host.value, rootMargin: '-15% 0px -60% 0px', threshold: 0 });
  observeStrip();
});
function observeStrip() {
  intersection?.disconnect();
  host.value?.querySelectorAll<HTMLElement>('[data-panel-id]').forEach(element => intersection?.observe(element));
}
watch([strip, () => props.draft.id], observeStrip, { flush: 'post' });
onBeforeUnmount(() => { resize?.disconnect(); intersection?.disconnect(); motion?.removeEventListener('change', motionChange); });
</script>

<template>
  <div ref="host" class="immersive-reader" :class="{ 'strip-reader': strip, 'paged-reader': !strip }"
    tabindex="0" aria-label="沉浸漫画阅读区" @focusin="focusEntered" @focusout="focusChanged">
    <template v-if="strip">
      <div class="webtoon-chapter">
        <header class="chapter-heading"><span>第 01 话</span><h1>{{ draft.title || '未命名漫画' }}</h1><p>{{ draft.characters.map(person => person.name).join(' · ') }}</p><small>向下滚动，走进故事</small></header>
        <div v-for="(panel, index) in draft.panels" :key="panel.id" class="webtoon-beat"
          :class="[`space-${stripSpacing(panel, draft.panels[index + 1])}`, { 'detail-beat': panel.shot === 'EXTREME_CLOSE_UP' }]"
          :data-panel-id="panel.id">
          <ComicReadingPanel :draft="draft" :panel="panel" />
        </div>
        <p class="chapter-end">本话完 <span>每一次相遇，都有下一帧。</span></p>
      </div>
    </template>
    <template v-else>
      <div class="paged-reader-tools">
        <span>{{ rtl ? '右 → 左' : '左 → 右' }}<small>按页面阅读顺序浏览</small></span>
        <div><button type="button" :aria-pressed="spread" @click="spread = !spread">{{ spread ? '双页' : '单页' }}</button><button type="button" :aria-pressed="scale > 1" @click="zoom">{{ scale > 1 ? '还原' : '放大' }}</button></div>
      </div>
      <Swiper :key="`${draft.id}-${currentReadingPreset(draft)}-${columns}`" class="comic-page-swiper"
        :dir="rtl ? 'rtl' : 'ltr'" :modules="[A11y, Keyboard, Zoom]" :slides-per-view="columns"
        :slides-per-group="columns" :space-between="columns === 2 ? 8 : 24" :initial-slide="pageIndex"
        :speed="reducedMotion ? 0 : 220" :keyboard="{ enabled: false, onlyInViewport: true, pageUpDown: false }"
        :zoom="{ maxRatio: 3, minRatio: 1 }" :a11y="{ slideLabelMessage: '第 {{index}} 页，共 {{slidesLength}} 页', containerMessage: '漫画页，可滑动翻页，双击放大' }"
        @swiper="bindSlider" @slide-change="updateProgress" @zoom-change="(_swiper, nextScale) => scale = nextScale">
        <SwiperSlide v-for="(page, index) in pages" :key="page.id">
          <div class="swiper-zoom-container">
            <section class="comic-sheet swiper-zoom-target" :class="{ 'manga-sheet': rtl }" :aria-label="`第 ${index + 1} 页`" dir="ltr">
              <header class="comic-sheet-heading"><strong>{{ draft.title || '未命名漫画' }}</strong><span>第 01 话</span></header>
              <div class="comic-page-grid" :class="[`layout-${page.layout}`, { 'page-order-rtl': rtl }]">
                <ComicReadingPanel v-for="panel in page.panels" :key="panel.id" :draft="draft" :panel="panel" />
              </div>
              <footer class="comic-folio">{{ String(index + 1).padStart(2, '0') }}</footer>
            </section>
          </div>
        </SwiperSlide>
      </Swiper>
      <nav class="comic-page-navigation" aria-label="漫画翻页" :class="{ 'navigation-rtl': rtl }">
        <button type="button" :disabled="pageIndex === 0" @click="slider?.slidePrev()">{{ rtl ? '上一页 →' : '← 上一页' }}</button>
        <label><span class="sr-only">跳转漫画页</span><select :value="pageIndex" aria-label="跳转漫画页" @change="seek"><option v-for="(page, index) in pages" :key="page.id" :value="index">第 {{ index + 1 }} / {{ pages.length }} 页</option></select></label>
        <button type="button" :disabled="pageIndex + columns >= pages.length" @click="slider?.slideNext()">{{ rtl ? '← 下一页' : '下一页 →' }}</button>
      </nav>
      <p class="comic-gesture-hint">{{ columns === 2 ? '宽屏双页' : spread ? '窄屏自动单页' : '单页阅读' }} · 滑动或方向键翻页 · 双击 / 双指缩放</p>
    </template>
  </div>
</template>
