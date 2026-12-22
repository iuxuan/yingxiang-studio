<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { Swiper, SwiperSlide } from 'swiper/vue';
import { A11y, Keyboard, Zoom } from 'swiper/modules';
import type { Swiper as SwiperInstance } from 'swiper';
import type { ComicDraft } from '../draft.ts';
import { pagedReadingPages, composeReadingPages, currentReadingPreset, groupReadingSpreads, stripSpacing } from '../reading.ts';
import ComicPage from './ComicPage.vue';
import ComicReadingPanel from './ComicReadingPanel.vue';
import Icon from './WorkbenchIcon.vue';
import 'swiper/css';
import 'swiper/css/zoom';
import 'swiper/css/a11y';

const props = defineProps<{ draft: ComicDraft; startPanelId?: string; blocked?: boolean }>();
const emit = defineEmits<{ progress: [panelId: string] }>();
const host = ref<HTMLElement | null>(null);
const slider = shallowRef<SwiperInstance>();
const pages = computed(() => strip.value ? composeReadingPages(props.draft.panels) : pagedReadingPages(props.draft));
const rtl = computed(() => props.draft.direction === 'RIGHT_TO_LEFT');
const strip = computed(() => props.draft.format === 'VERTICAL_STRIP');
const spread = ref(false);
const width = ref(0);
const columns = computed(() => spread.value && width.value >= 960 ? 2 : 1);
const units = computed(() => groupReadingSpreads(pages.value, columns.value === 2));
function resumeIndex() {
  const index = units.value.findIndex(unit => unit.some(page => page.panels.some(panel => panel.id === props.startPanelId)));
  return Math.max(0, index);
}
const unitIndex = ref(resumeIndex());
const fit = ref<'width' | 'page'>('width');
const scale = ref(1);
const reducedMotion = ref(false);
let resize: ResizeObserver | undefined;
let intersection: IntersectionObserver | undefined;
let motion: MediaQueryList | undefined;
function motionChange() { reducedMotion.value = motion?.matches ?? false; }
function pageRange(index: number) {
  const start = index * columns.value + 1;
  const end = Math.min(start + columns.value - 1, pages.value.length);
  return start === end ? `${start}` : `${start}–${end}`;
}
function updateProgress(instance: SwiperInstance) {
  unitIndex.value = instance.activeIndex;
  emit('progress', units.value[instance.activeIndex]?.[0]?.panels[0]?.id || '');
  instance.slides[instance.activeIndex]?.querySelector('.swiper-zoom-container')?.scrollTo(0, 0);
}
function updateKeyboard() {
  const keyboard = slider.value?.destroyed ? undefined : slider.value?.keyboard;
  if (!keyboard) return;
  const target = document.activeElement;
  const formControl = target instanceof Element && target.closest('select, input, textarea, [contenteditable="true"], details[open], dialog[open]');
  const menuOrDialog = document.querySelector('dialog[open], .reader-menu[open]');
  if (!props.blocked && !formControl && !menuOrDialog) keyboard.enable();
  else keyboard.disable();
}
function bindSlider(instance: SwiperInstance) { slider.value = instance; updateProgress(instance); updateKeyboard(); }
function zoom() { slider.value?.zoom.toggle(); }
function seek(event: Event) { slider.value?.zoom.out(); slider.value?.slideTo(Number((event.target as HTMLSelectElement).value)); }
function turn(offset: number) {
  slider.value?.zoom.out();
  if (offset > 0) slider.value?.slideNext(); else slider.value?.slidePrev();
}
function jumpToPanel(panelId: string) {
  if (strip.value) {
    host.value?.querySelector<HTMLElement>(`[data-panel-id="${panelId}"]`)?.scrollIntoView({
      behavior: reducedMotion.value ? 'auto' : 'smooth',
      block: 'start',
    });
    emit('progress', panelId);
    return;
  }
  const idx = units.value.findIndex(unit => unit.some(page => page.panels.some(panel => panel.id === panelId)));
  if (idx >= 0) {
    slider.value?.zoom.out();
    slider.value?.slideTo(idx);
    unitIndex.value = idx;
    emit('progress', panelId);
  }
}
defineExpose({ jumpToPanel });
watch(() => props.blocked, updateKeyboard);
watch([() => props.draft.id, () => props.draft.format, () => props.draft.direction, columns], () => { unitIndex.value = resumeIndex(); scale.value = 1; });
watch(fit, async () => { slider.value?.zoom.out(); await nextTick(); slider.value?.update(); });
onMounted(() => {
  motion = window.matchMedia('(prefers-reduced-motion: reduce)');
  motionChange(); motion.addEventListener('change', motionChange);
  resize = new ResizeObserver(entries => { width.value = entries[0]?.contentRect.width || 0; });
  if (host.value) resize.observe(host.value);
  document.addEventListener('focusin', updateKeyboard);
  document.addEventListener('toggle', updateKeyboard, true);
  document.addEventListener('keydown', updateKeyboard, true);
  intersection = new IntersectionObserver(entries => {
    const entry = entries.find(item => item.isIntersecting);
    if (entry) emit('progress', (entry.target as HTMLElement).dataset.panelId || '');
  }, { root: host.value, rootMargin: '-10% 0px -65% 0px', threshold: 0 });
  observeStrip();
});
function observeStrip() {
  intersection?.disconnect();
  host.value?.querySelectorAll<HTMLElement>('[data-panel-id]').forEach(element => intersection?.observe(element));
  if (strip.value && props.startPanelId && props.startPanelId !== props.draft.panels[0]?.id) host.value?.querySelector<HTMLElement>(`[data-panel-id="${props.startPanelId}"]`)?.scrollIntoView({ block: 'start' });
}
watch([strip, () => props.draft.id], observeStrip, { flush: 'post' });
onBeforeUnmount(() => {
  resize?.disconnect(); intersection?.disconnect(); motion?.removeEventListener('change', motionChange);
  document.removeEventListener('focusin', updateKeyboard); document.removeEventListener('toggle', updateKeyboard, true);
  document.removeEventListener('keydown', updateKeyboard, true);
});
</script>

<template>
  <div ref="host" class="immersive-reader" :class="{ 'strip-reader': strip, 'paged-reader': !strip, 'fit-width': fit === 'width', 'fit-page': fit === 'page' }"
    :style="{ '--page-columns': columns }" tabindex="0" aria-label="沉浸漫画阅读区">
    <template v-if="strip">
      <div class="webtoon-chapter">
        <header class="chapter-heading"><span>第 01 话</span><h1>{{ draft.title || '未命名漫画' }}</h1><p>{{ draft.characters.map(person => person.name).join(' · ') }}</p></header>
        <div v-for="(panel, index) in draft.panels" :key="panel.id" class="webtoon-beat"
          :class="[`space-${stripSpacing(panel, draft.panels[index + 1])}`, { 'detail-beat': panel.shot === 'EXTREME_CLOSE_UP' }]"
          :data-panel-id="panel.id">
          <ComicReadingPanel :draft="draft" :panel="panel" />
        </div>
        <p class="chapter-end">本话完 <span>每一次相遇，都有下一帧。</span></p>
      </div>
    </template>
    <template v-else>
      <div class="comic-page-stage">
        <Swiper :key="`${draft.id}-${currentReadingPreset(draft)}-${columns}`" class="comic-page-swiper"
          :dir="rtl ? 'rtl' : 'ltr'" :modules="[A11y, Keyboard, Zoom]" :slides-per-view="1"
          :space-between="32" :initial-slide="unitIndex"
          :long-swipes-ratio="0.2" :long-swipes-ms="500"
          :speed="reducedMotion ? 0 : 280" :keyboard="{ enabled: false, onlyInViewport: true, pageUpDown: false }"
          :zoom="{ maxRatio: 3, minRatio: 1 }" :a11y="{ slideLabelMessage: '第 {{index}} 组，共 {{slidesLength}} 组', containerMessage: '漫画，可滑动翻页，双击放大' }"
          @swiper="bindSlider" @slide-change="updateProgress" @zoom-change="(_swiper, nextScale) => scale = nextScale">
          <SwiperSlide v-for="unit in units" :key="unit[0]!.id">
            <div class="swiper-zoom-container">
              <div class="comic-spread swiper-zoom-target" :dir="rtl ? 'rtl' : 'ltr'">
                <template v-for="page in unit" :key="page.id">
                <section v-if="draft.pageTemplates" class="comic-sheet template-page" dir="ltr" :aria-label="`第 ${pages.indexOf(page) + 1} 页`">
                  <ComicPage :draft="draft" :page-index="pages.indexOf(page)" :page-panels="page.panels" />
                </section>
                <section v-else class="comic-sheet" :class="{ 'manga-sheet': rtl }" :aria-label="`第 ${pages.indexOf(page) + 1} 页`" dir="ltr">
                  <header class="comic-sheet-heading"><strong>{{ draft.title || '未命名漫画' }}</strong><span>第 01 话</span></header>
                  <div class="comic-page-grid" :class="[`layout-${page.layout}`, { 'page-order-rtl': rtl }]">
                    <ComicReadingPanel v-for="panel in page.panels" :key="panel.id" :draft="draft" :panel="panel" />
                  </div>
                  <footer class="comic-folio">{{ String(pages.indexOf(page) + 1).padStart(2, '0') }}</footer>
                </section>
                </template>
              </div>
            </div>
          </SwiperSlide>
        </Swiper>
        <button class="reader-edge-turn edge-left" :aria-label="rtl ? '下一页' : '上一页'" :disabled="rtl ? unitIndex >= units.length - 1 : unitIndex === 0" @click="turn(rtl ? 1 : -1)"><Icon name="chevron" :size="27" /></button>
        <button class="reader-edge-turn edge-right" :aria-label="rtl ? '上一页' : '下一页'" :disabled="rtl ? unitIndex === 0 : unitIndex >= units.length - 1" @click="turn(rtl ? -1 : 1)"><Icon name="chevron" :size="27" /></button>
      </div>
      <footer class="reader-bottom-bar">
        <span class="reader-direction-label">{{ rtl ? '右 → 左' : '左 → 右' }}</span>
        <nav class="comic-page-navigation" aria-label="漫画翻页" :class="{ 'navigation-rtl': rtl }">
          <button type="button" :disabled="unitIndex === 0" @click="turn(-1)" aria-label="上一组漫画页"><Icon name="chevron" class="previous-icon" /></button>
          <select :value="unitIndex" aria-label="跳转漫画页" @change="seek"><option v-for="(unit, index) in units" :key="unit[0]!.id" :value="index">{{ pageRange(index) }} / {{ pages.length }} 页</option></select>
          <button type="button" :disabled="unitIndex >= units.length - 1" @click="turn(1)" aria-label="下一组漫画页"><Icon name="chevron" /></button>
        </nav>
        <div class="reader-display-controls"><button :aria-pressed="fit === 'width'" @click="fit = fit === 'width' ? 'page' : 'width'">{{ fit === 'width' ? '适宽' : '整页' }}</button><button v-if="width >= 960" :aria-pressed="spread" @click="spread = !spread">{{ spread ? '双页' : '单页' }}</button><button :aria-pressed="scale > 1" :aria-label="scale > 1 ? '还原漫画页' : '放大漫画页'" @click="zoom"><Icon :name="scale > 1 ? 'close' : 'plus'" :size="16" /><span>{{ scale > 1 ? '还原' : '放大' }}</span></button></div>
      </footer>
    </template>
  </div>
</template>
